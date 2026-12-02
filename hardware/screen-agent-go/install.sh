#!/bin/sh
# Install the Go screen agent on the NOD-I box.
#
# The binary is cross-compiled elsewhere (deploy.sh does it) and copied here as
# ./nodi-screen. Building on the box is possible with `go build` but it pulls a
# toolchain and module cache onto the eMMC, which the deploy script avoids.
set -eu

if [ "$(id -u)" -ne 0 ]; then
  echo "Run with sudo on the NOD-I device" >&2
  exit 1
fi

source_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
install_dir=/opt/nodi-screen-go
config_dir=/etc/nodi
binary=${NODI_SCREEN_BINARY:-$source_dir/nodi-screen}

if [ ! -x "$binary" ]; then
  echo "Missing $binary. Build it with: make screen-build (or GOOS=linux GOARCH=arm64 go build -o hardware/screen-agent-go/nodi-screen .)" >&2
  exit 1
fi

getent group nodi-screen >/dev/null 2>&1 || groupadd --system nodi-screen
id nodi-screen >/dev/null 2>&1 || useradd --system --gid nodi-screen --home-dir "$install_dir" --shell /usr/sbin/nologin nodi-screen
for device_group in spi gpio; do
  if getent group "$device_group" >/dev/null 2>&1; then
    usermod -a -G "$device_group" nodi-screen
  fi
done

install -d -m 0755 "$install_dir" "$config_dir"
install -m 0755 "$binary" "$install_dir/nodi-screen"
if [ ! -e "$config_dir/screen.json" ]; then
  install -m 0644 "$source_dir/config.example.json" "$config_dir/screen.json"
fi
systemctl stop nodi-screen.service 2>/dev/null || true
install -m 0644 "$source_dir/nodi-screen-go.service" /etc/systemd/system/nodi-screen.service
chown -R nodi-screen:nodi-screen "$install_dir"
systemctl daemon-reload
systemctl enable --now nodi-screen.service
echo "Go screen agent installed. Existing /etc/nodi/screen.json was preserved."
