#!/usr/bin/env python3
"""Provision the cockpit password and optional LCD token on a NOD-I host."""

import argparse
import getpass
import grp
import hashlib
import os
from pathlib import Path
import re
import secrets
import sys
import tempfile
from urllib.parse import urlsplit


def atomic_write(path, text, owner, mode):
    with tempfile.NamedTemporaryFile(mode="w", dir=path.parent, delete=False) as output:
        temporary = Path(output.name)
        try:
            os.fchmod(output.fileno(), mode)
            if os.geteuid() == 0:
                os.fchown(output.fileno(), *owner)
            output.write(text)
            output.flush()
            os.fsync(output.fileno())
            temporary.replace(path)
        finally:
            temporary.unlink(missing_ok=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("origin", help="HTTPS cockpit origin, e.g. https://nodi.example.net")
    parser.add_argument("--screen", action="store_true", help="also configure the installed Go LCD agent")
    args = parser.parse_args()
    try:
        origin = urlsplit(args.origin)
        port = origin.port
    except ValueError:
        parser.error("invalid HTTPS origin")
    if (origin.scheme != "https" or not origin.hostname or origin.username is not None
            or args.origin != f"https://{origin.netloc}"
            or not re.fullmatch(r"[a-z0-9.\[\]:-]+", origin.netloc) or port in (0, 443)):
        parser.error("use the browser's HTTPS origin, with no path or default port")

    env_path = Path(__file__).resolve().parents[1] / ".env"
    if not env_path.is_file():
        parser.error("initialize .env with scripts/bootstrap.sh first")
    if not sys.stdin.isatty() or not sys.stderr.isatty():
        parser.error("run from an interactive terminal")
    if args.screen:
        if os.geteuid() != 0:
            parser.error("--screen requires sudo to write /etc/nodi/screen-settings.token")
        try:
            screen_group = grp.getgrnam("nodi-screen").gr_gid
        except KeyError:
            parser.error("install the Go screen agent before using --screen")

    password = getpass.getpass("Mot de passe des réglages (12 caractères minimum) : ")
    if not 12 <= len(password) <= 512 or password != getpass.getpass("Confirmation : "):
        parser.error("mot de passe trop court, trop long ou confirmation différente")
    salt = secrets.token_bytes(16)
    digest = hashlib.scrypt(password.encode(), salt=salt, n=16384, r=8, p=1, dklen=64)
    new_values = {
        "NODI_SETTINGS_ORIGIN": args.origin,
        "NODI_SETTINGS_PASSWORD_HASH": f"{salt.hex()}:{digest.hex()}",
    }

    existing = env_path.read_text()
    if args.screen:
        # Preserve a valid installed token when rotating only the web password.
        tokens = re.findall(r"^NODI_SCREEN_TOKEN=([0-9a-f]{64})$", existing, re.MULTILINE)
        token = tokens[-1] if tokens else secrets.token_hex(32)
        new_values["NODI_SCREEN_TOKEN"] = token
        atomic_write(Path("/etc/nodi/screen-settings.token"), f"{token}\n", (0, screen_group), 0o640)

    keys = re.compile(r"^(?:export\s+)?(" + "|".join(new_values) + r")\s*=")
    lines = [line for line in existing.splitlines() if not keys.match(line)]
    lines.extend(f"{key}={value}" for key, value in new_values.items())
    owner = env_path.stat()
    atomic_write(env_path, "\n".join(lines) + "\n", (owner.st_uid, owner.st_gid), 0o600)
    print("Réglages configurés. Recréez le service api avec Docker Compose.")


if __name__ == "__main__":
    main()
