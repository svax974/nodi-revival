#!/bin/sh
set -eu

if ! command -v node >/dev/null 2>&1; then
  echo "Node.js 22.12 ou plus récent est requis." >&2
  exit 1
fi

root=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
exec node "$root/scripts/start-ui.mjs" "$@"
