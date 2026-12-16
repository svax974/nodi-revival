#!/bin/sh
set -eu

mkdir -p /data/store /data/settings
chown -R node:node /data/store
chown node:node /data/settings
# Installed avatar packs: bind mount of a host directory the screen agent reads. The
# directory only needs to be writable by `node`; its mode (0755) is set by scripts/init.sh
# because root without CAP_FOWNER cannot chmod a directory another user owns.
avatar_dir=${NODI_AVATAR_DIR:-/var/lib/nodi/avatars}
mkdir -p "$avatar_dir"
chown node:node "$avatar_dir" || echo "warning: cannot chown $avatar_dir; avatar installs may fail" >&2
# Bound the heap: a single large miner.log used to be read into memory in full.
# 256 MB is ample for this API and keeps the 4 GB box out of swap.
exec gosu node node --max-old-space-size=256 services/api/dist/server.js
