#!/bin/sh
set -eu

: "${BITCOIN_RPC_USER:=nodi}"
: "${BITCOIN_RPC_PASSWORD:?BITCOIN_RPC_PASSWORD is required}"
: "${BITCOIN_PRUNE_MIB:=100000}"
: "${BITCOIN_DBCACHE_MIB:=450}"
: "${BITCOIN_TXINDEX:=0}"
: "${BITCOIN_MAX_CONNECTIONS:=64}"
: "${BITCOIN_ALLOW_EMMC:=0}"

case "$BITCOIN_PRUNE_MIB" in *[!0-9]*|'') echo "BITCOIN_PRUNE_MIB must be numeric" >&2; exit 64 ;; esac
case "$BITCOIN_DBCACHE_MIB" in *[!0-9]*|'') echo "BITCOIN_DBCACHE_MIB must be numeric" >&2; exit 64 ;; esac
case "$BITCOIN_TXINDEX" in 0|1) ;; *) echo "BITCOIN_TXINDEX must be 0 or 1" >&2; exit 64 ;; esac
case "$BITCOIN_MAX_CONNECTIONS" in *[!0-9]*|'') echo "BITCOIN_MAX_CONNECTIONS must be numeric" >&2; exit 64 ;; esac
[ "$BITCOIN_MAX_CONNECTIONS" -le 1000 ] || { echo "BITCOIN_MAX_CONNECTIONS must be at most 1000" >&2; exit 64; }
case "$BITCOIN_ALLOW_EMMC" in 0|1) ;; *) echo "BITCOIN_ALLOW_EMMC must be 0 or 1" >&2; exit 64 ;; esac
if [ "$BITCOIN_TXINDEX" = 1 ] && [ "$BITCOIN_PRUNE_MIB" != 0 ]; then
  echo "BITCOIN_TXINDEX=1 needs BITCOIN_PRUNE_MIB=0 (a pruned node cannot keep a full index)" >&2
  exit 64
fi
case "$BITCOIN_RPC_USER" in *[!A-Za-z0-9._-]*|'') echo "BITCOIN_RPC_USER contains unsupported characters" >&2; exit 64 ;; esac
case "$BITCOIN_RPC_PASSWORD" in *[!A-Za-z0-9]*|'') echo "BITCOIN_RPC_PASSWORD must be a non-empty alphanumeric secret" >&2; exit 64 ;; esac

# ── Fail closed before touching the datadir ─────────────────────────────────
# The reference box boots from a 16 GB eMMC. A named Docker volume for
# BITCOIN_DATA_PATH silently puts the chain on that eMMC; this guard turns the
# mistake into an explicit startup error instead of a full disk months later.
mounts_file=${BITCOIN_MOUNTS_FILE:-/proc/mounts}
mount_source=$(awk '$2 == "/data" { print $1; exit }' "$mounts_file" 2>/dev/null || true)
case "$mount_source" in
  /dev/mmcblk*)
    if [ "$BITCOIN_ALLOW_EMMC" != 1 ]; then
      cat >&2 <<'EOF'
Refusing to use the eMMC/SD card for the Bitcoin datadir.

Mount a real data disk (for example the NVMe partition labelled
"bitcoin-data") and point BITCOIN_DATA_PATH at it:

  BITCOIN_DATA_PATH=/mnt/bitcoin

If you really want the chain on the boot device (not supported for a full
node), set BITCOIN_ALLOW_EMMC=1.
EOF
      exit 78
    fi
    echo "WARNING: Bitcoin datadir is on $mount_source (eMMC/SD). This will wear the boot device." >&2
    ;;
esac

avail_kib=$(df -Pk /data 2>/dev/null | awk 'NR == 2 { print $4 }')
case "$avail_kib" in ''|*[!0-9]*) avail_kib=0 ;; esac
if [ -d /data/blocks ] && [ -d /data/chainstate ]; then
  # Existing datadir: only an operating margin is needed, Core prunes in place.
  need_kib=$((20 * 1024 * 1024))
elif [ "$BITCOIN_PRUNE_MIB" = 0 ]; then
  need_kib=$((800 * 1024 * 1024))
else
  need_kib=$((BITCOIN_PRUNE_MIB * 1024 + 15 * 1024 * 1024))
fi
if [ "$avail_kib" -gt 0 ] && [ "$avail_kib" -lt "$need_kib" ]; then
  echo "Refusing to start: only $((avail_kib / 1024)) MiB free on /data, need at least $((need_kib / 1024)) MiB for prune=${BITCOIN_PRUNE_MIB}." >&2
  exit 78
fi

owner_marker=/data/.nodi-owner-10001
if [ "$(id -u)" -eq 0 ]; then
  mkdir -p /data
  if [ ! -e "$owner_marker" ]; then
    echo "Preparing Bitcoin data ownership; this one-time step can take a while."
    chown -R bitcoin:bitcoin /data
  fi
  exec gosu bitcoin "$0" "$@"
fi

touch "$owner_marker"
cat > /data/bitcoin.conf <<EOF
server=1
listen=1
rpcbind=0.0.0.0
rpcallowip=172.16.0.0/12
rpcuser=$BITCOIN_RPC_USER
rpcpassword=$BITCOIN_RPC_PASSWORD
prune=$BITCOIN_PRUNE_MIB
txindex=$BITCOIN_TXINDEX
dbcache=$BITCOIN_DBCACHE_MIB
maxconnections=$BITCOIN_MAX_CONNECTIONS
disablewallet=1
EOF
chmod 0600 /data/bitcoin.conf

# stdout is capped by the compose logging driver (10 MB x 3). The full log
# still lives in /data/debug.log on the data disk.
exec bitcoind \
  -datadir=/data \
  -printtoconsole=1
