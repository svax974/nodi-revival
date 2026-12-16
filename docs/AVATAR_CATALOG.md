<!-- GENERATED COPY. Canonical file: docs/AVATAR_CATALOG.md in the avatar-packs repository. Do not edit here; run tools/sync_apps.py there. -->

# Avatar catalogue (v1)

Owner of how packs are **published, listed, installed and updated**. The format of a pack is
`docs/AVATAR_STANDARD.md`; the live link to a NOD-I is `docs/AVATAR_LINK.md`.

Last verified against source: 2026-12-16 (publish and verify tools; clients pending).

> **Canonical copy.** This repository (`avatar-packs`, private) is the only place the standard,
> the packs and these tools are edited. AICompanion and nodi-revival hold stamped one-way copies
> written by `tools/sync_apps.py` (`--check` verifies them). Never edit a copy.

## 1. Moving parts

| Piece | Where | Role |
|---|---|---|
| Source of truth | `svax974/avatar-packs` (**private**) | packs, standard, docs, tools, public key |
| Public artefacts | `svax974/avatar-packs-releases` (**public**) | one GitHub release per publication: `index.json`, `index.json.sig`, `<id>-<version>.zip`, `<id>-<version>.png` |
| Signing key | outside any repository (`~/.config/avatar-packs/signing-key-1.pem`, mode 0600) | Ed25519; **losing it means shipping a new public key in the apps** |
| Public key(s) | `avatars/trusted-keys.json` (base64 of the 32 raw bytes per `keyId`), copied into both apps | verifies the index |

A private repository cannot serve release assets without credentials (GitHub documents them as
reachable only through the authenticated API), hence the split. `publish.json` lists the only
packs that are ever published (`public`); a pack not in it never leaves this repository.

## 2. Publishing

`.venv/bin/python tools/publish.py` builds `dist/` and verifies it; `--release` then creates the
release `catalog-<sequence>` on the releases repository with `gh`. Every release carries **all**
public packs, so `https://github.com/svax974/avatar-packs-releases/releases/latest/download/<file>`
is always self-contained (no GitHub API call, so no unauthenticated rate limit). A pack changes
only when its `version` (semantic, required for a published pack) is bumped.

Archives are deterministic (sorted entries, fixed timestamps, the pack's files at the archive
root, no directory entries). Limits: ≤ 64 entries, ≤ 2 MiB archive, ≤ 4 MiB unpacked.

## 3. The index

`index.json` (UTF-8, keys sorted, signed byte for byte):

```json
{ "schemaVersion": 1, "sequence": 12, "keyId": "key-1", "generatedAt": "2026-12-16T08:28:29Z",
  "packs": [ { "id": "aether", "name": "Aether", "version": "1.0.0", "kind": "procedural",
               "painter": "aether", "description": "…", "file": "aether-1.0.0.zip",
               "size": 455, "sha256": "…", "previewFile": "pole-1.0.0.png",
               "previewSize": 1203, "previewSha256": "…" } ] }
```

`index.json.sig` = base64 Ed25519 signature of the exact bytes of `index.json`. `painter` only for
`procedural`; `previewFile`, `previewSize` and `previewSha256` come together, only when the pack has a
preview (a PNG of at most 256 KB and 2048×2048 px, checked by the publisher). `file` and `previewFile`
are names relative to the index's own location.

## 4. What a client does

1. Fetch `index.json` and `index.json.sig` from the releases `latest/download` URL over HTTPS.
   Accept the key matching `keyId` among the keys embedded in the app (`avatars/trusted-keys.json`,
   a list, so a key can rotate with an app update). **Any failure — unknown key, bad signature, unknown
   `schemaVersion` — refuses the whole catalogue; nothing is listed from it.**
2. Refuse a `sequence` lower than the highest already seen (downgrade protection); remember the
   highest. A cached copy of the index is trusted only after the same signature **and** sequence
   checks.
2b. A preview is fetched only with its `previewSize`/`previewSha256` from the signed index: check both
   (size while streaming) **before** decoding, read the PNG dimensions and refuse above 2048 px on a
   side, and decode at display size. An unsigned preview is never displayed.
3. List the packs the app can render: `vector` packs whose manifest `schemaVersion` it supports;
   `procedural` packs whose `painter` it knows. Others show "needs a newer app" or are hidden.
4. **Install** = download `file`; check `size` and `sha256` against the index; open the archive
   under the install rules (§5); extract into a temporary directory; run the app's own pack
   validator on it, and require manifest `id` and `version` to equal the index entry; only then
   move it atomically to `<installed>/<id>/`. Any failure leaves the previous install untouched.
5. **Update check** = same index, an entry whose `version` is greater (semantic order) than the
   installed one. Installing an older or equal version over a newer one is refused. Removing an
   installed pack returns to the bundled one of the same id, if any.
6. One install at a time per application; leftover temporary directories are swept only when older
   than 10 minutes.
7. Never auto-install: listing and update checks run on a user action or at most daily; an
   install or update is always a user action.

## 5. Install rules for an archive

Entries are regular files named `[A-Za-z0-9_][A-Za-z0-9_./-]*`, no `..` component, no directory
entry, no symlink, no duplicate; at most 64 entries and 4 MiB unpacked; `avatar.json` at the root.
Extraction writes only inside the temporary directory, and re-checks the resolved path of each
file (zip-slip). `tools/avcatalog.py` (`inspect_zip`) is the reference; `tools/verify_catalog.py`
runs the client checks against a directory.

## 6. Installed location and precedence

AICompanion: `<application support>/avatars/<id>/`. NOD-I: the directory the agent reads
(`avatarDir`), filled by the control API. When an id exists both bundled and installed, the
**higher version wins**; equal versions use the bundled one.

## 7. Not covered

Paid or licensed packs, per-user private catalogues, delta updates, signatures by several
publishers, revocation lists (a bad pack is fixed by publishing a higher version).
