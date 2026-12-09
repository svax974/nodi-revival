#!/bin/sh
set -eu

mkdir -p /data/store /data/settings
chown -R node:node /data/store
chown node:node /data/settings
# Bound the heap: a single large miner.log used to be read into memory in full.
# 256 MB is ample for this API and keeps the 4 GB box out of swap.
exec gosu node node --max-old-space-size=256 services/api/dist/server.js
