#!/bin/sh
set -eu

: "${MINER_ENABLED:=false}"
: "${MINER_POOL:=stratum+tcp://public-pool.io:21496}"
: "${MINER_ADDRESS:=}"
: "${MINER_WORKER:=nodi}"
: "${MINER_THREADS:=1}"
: "${MINER_MAX_TEMP_C:=75}"
: "${MINER_LOG_MAX_BYTES:=5242880}"
: "${MINER_PAUSE_DURING_SYNC:=true}"
: "${NODI_API_URL:=http://api:8787/api/status}"
: "${MINER_SETTINGS_PATH:=/data/settings/settings.json}"
: "${HOST_THERMAL_PATH:=/host-thermal/thermal_zone0/temp}"

state_dir=/data/miner
state_file="$state_dir/state.json"
log_file="$state_dir/miner.log"
last_state_payload=""
last_state_epoch=0
control_available=false
requested=false

if [ "$(id -u)" -eq 0 ]; then
  mkdir -p "$state_dir"
  chown -R miner:miner "$state_dir"
  exec gosu miner "$0" "$@"
fi

mkdir -p "$state_dir"

# Atomic, throttled state writes. The previous version truncated and rewrote
# the file every 10 s (~8640 writes/day on the eMMC) and could leave invalid
# JSON if the container was killed mid-write.
write_state() {
  state_status=$1
  state_message=$2
  state_temp=${3:-null}
  force=${4:-0}
  now_epoch=$(date +%s)
  now=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  # The fingerprint excludes updatedAt and the temperature so a stable miner
  # writes a heartbeat once a minute, not on every 10 s loop iteration.
  fingerprint="$state_status|$state_message|$control_available|$requested"
  if [ "$force" != 1 ] && [ "$fingerprint" = "$last_state_payload" ] && [ $((now_epoch - last_state_epoch)) -lt 60 ]; then
    return 0
  fi
  payload=$(jq -nc --arg status "$state_status" --argjson enabled "$requested" \
    --argjson available "$control_available" --arg pool "$MINER_POOL" --arg worker "$MINER_WORKER" \
    --arg threads "$MINER_THREADS" --arg temp "$state_temp" --arg updated "$now" --arg message "$state_message" \
    '{status:$status,enabled:$enabled,controlAvailable:$available,pool:$pool,worker:$worker,
      threads:($threads|tonumber? // 0),temperatureC:($temp|tonumber? // null),updatedAt:$updated,message:$message}')
  printf '%s\n' "$payload" > "$state_file.$$.tmp"
  mv -f "$state_file.$$.tmp" "$state_file"
  last_state_payload=$fingerprint
  last_state_epoch=$now_epoch
}

rotate_log() {
  [ -f "$log_file" ] || return 0
  size=$(stat -c %s "$log_file" 2>/dev/null || echo 0)
  if [ "$size" -gt "$MINER_LOG_MAX_BYTES" ]; then
    mv -f "$log_file" "$log_file.1"
  fi
}

case "$MINER_ENABLED" in true|false) ;; *) MINER_ENABLED=false; write_state blocked "MINER_ENABLED must be true or false" "" 1; exit 64 ;; esac
case "$MINER_THREADS" in *[!0-9]*|'') write_state blocked "MINER_THREADS must be a positive integer" "" 1; exit 64 ;; esac
[ "$MINER_THREADS" -gt 0 ] || { write_state blocked "MINER_THREADS must be greater than zero" "" 1; exit 64; }
case "$MINER_MAX_TEMP_C" in *[!0-9]*|'') write_state blocked "MINER_MAX_TEMP_C must be numeric" "" 1; exit 64 ;; esac
case "$MINER_LOG_MAX_BYTES" in *[!0-9]*|'') write_state blocked "MINER_LOG_MAX_BYTES must be numeric" "" 1; exit 64 ;; esac
case "$MINER_PAUSE_DURING_SYNC" in true|false) ;; *) write_state blocked "MINER_PAUSE_DURING_SYNC must be true or false" "" 1; exit 64 ;; esac
case "$MINER_WORKER" in *[!A-Za-z0-9._-]*|'') write_state blocked "MINER_WORKER contains unsupported characters" "" 1; exit 64 ;; esac

if [ "$MINER_ENABLED" != "true" ]; then
  write_state disabled "Mining is opt-in; set MINER_ENABLED=true after reading the runbook" "" 1
  exec tail -f /dev/null
fi

if [ -z "$MINER_ADDRESS" ]; then
  write_state blocked "MINER_ADDRESS is required when mining is enabled" "" 1
  exit 64
fi

case "$MINER_ADDRESS" in *[!A-Za-z0-9]*) write_state blocked "MINER_ADDRESS contains unsupported characters" "" 1; exit 64 ;; esac
case "$MINER_POOL" in stratum+tcp://*) ;; *) write_state blocked "MINER_POOL must start with stratum+tcp://" "" 1; exit 64 ;; esac
case "$MINER_POOL" in *[!A-Za-z0-9+.:/_-]*) write_state blocked "MINER_POOL contains unsupported characters" "" 1; exit 64 ;; esac

control_available=true
touch "$log_file"
miner_pid=

mining_requested() {
  # With no saved override, retain the explicit operator opt-in above.
  if [ ! -e "$MINER_SETTINGS_PATH" ]; then
    requested=true
    return 0
  fi
  preference=$(jq -sr '
    if length != 1 or (.[0] | type) != "object" then error("invalid settings")
    elif (.[0].minerEnabled | type) == "boolean" or .[0].minerEnabled == null
    then .[0].minerEnabled | tostring
    else error("invalid miner preference")
    end
  ' "$MINER_SETTINGS_PATH" 2>/dev/null) || preference=invalid
  case "$preference" in
    null|true) requested=true ;;
    *) requested=false ;;
  esac
  [ "$requested" = true ]
}

wait_before_retry() {
  remaining=$1
  while [ "$remaining" -gt 0 ]; do
    interval=10
    [ "$remaining" -ge "$interval" ] || interval=$remaining
    sleep "$interval"
    mining_requested || return 0
    remaining=$((remaining - interval))
  done
}

read_temperature() {
  temperature=null
  if [ -r "$HOST_THERMAL_PATH" ]; then
    raw=$(tr -cd '0-9' < "$HOST_THERMAL_PATH")
    if [ -n "$raw" ]; then
      [ "$raw" -gt 1000 ] && raw=$((raw / 1000))
      temperature=$raw
    fi
  fi
}

# Returns the Bitcoin sync percentage, or an empty string when the API is
# unreachable. Empty means "fail open": keep mining rather than block forever.
sync_progress() {
  progress=""
  if [ "$MINER_PAUSE_DURING_SYNC" = "true" ]; then
    body=$(curl -fsS --max-time 3 "$NODI_API_URL" 2>/dev/null || true)
    progress=$(printf '%s' "$body" | sed -n 's/.*"progress":\([0-9][0-9.]*\).*/\1/p' | head -n 1)
  fi
  printf '%s' "$progress"
}

stop_miner() {
  if [ -n "$miner_pid" ] && kill -0 "$miner_pid" 2>/dev/null; then
    kill "$miner_pid"
    wait "$miner_pid" 2>/dev/null || true
  fi
  control_available=false
  requested=false
  read_temperature
  write_state stopped "Miner stopped by signal" "${temperature:-null}" 1
  exit 0
}
trap stop_miner INT TERM

while :; do
  read_temperature
  if ! mining_requested; then
    write_state disabled "Mining disabled in settings" "$temperature"
    sleep 5
    continue
  fi
  if [ "$temperature" != null ] && [ "$temperature" -ge "$MINER_MAX_TEMP_C" ]; then
    write_state thermal-stop "Thermal limit reached; miner is paused" "$temperature"
    wait_before_retry 30
    continue
  fi

  progress=$(sync_progress)
  if [ -n "$progress" ] && awk -v p="$progress" 'BEGIN { exit !(p < 99.99) }'; then
    write_state paused-sync "Waiting for Bitcoin sync (${progress}%)" "$temperature"
    wait_before_retry 60
    continue
  fi

  rotate_log
  write_state running "Lottery miner is running" "$temperature" 1
  if command -v ionice >/dev/null 2>&1; then
    nice -n 19 ionice -c3 minerd --algo=sha256d --url="$MINER_POOL" \
      --userpass="${MINER_ADDRESS}.${MINER_WORKER}:x" --threads="$MINER_THREADS" \
      >> "$log_file" 2>&1 &
  else
    nice -n 19 minerd --algo=sha256d --url="$MINER_POOL" \
      --userpass="${MINER_ADDRESS}.${MINER_WORKER}:x" --threads="$MINER_THREADS" \
      >> "$log_file" 2>&1 &
  fi
  miner_pid=$!
  thermal_stop=false
  sync_stop=false
  ticks=0

  while kill -0 "$miner_pid" 2>/dev/null; do
    sleep 10
    ticks=$((ticks + 1))
    read_temperature
    if ! mining_requested; then
      kill "$miner_pid" 2>/dev/null || true
      write_state disabled "Mining disabled in settings" "$temperature"
      break
    fi
    if [ "$temperature" != null ] && [ "$temperature" -ge "$MINER_MAX_TEMP_C" ]; then
      write_state thermal-stop "Thermal limit reached; stopping miner" "$temperature" 1
      kill "$miner_pid" 2>/dev/null || true
      thermal_stop=true
      break
    fi
    # Re-check sync every minute so a node restart pauses the miner too.
    if [ $((ticks % 6)) -eq 0 ]; then
      rotate_log
      progress=$(sync_progress)
      if [ -n "$progress" ] && awk -v p="$progress" 'BEGIN { exit !(p < 99.99) }'; then
        write_state paused-sync "Waiting for Bitcoin sync (${progress}%)" "$temperature" 1
        kill "$miner_pid" 2>/dev/null || true
        sync_stop=true
        break
      fi
    fi
    write_state running "Lottery miner is running" "$temperature"
  done

  wait "$miner_pid" 2>/dev/null || true
  miner_pid=
  if [ "$requested" = false ]; then
    continue
  elif [ "$thermal_stop" = true ]; then
    wait_before_retry 30
  elif [ "$sync_stop" = true ]; then
    wait_before_retry 60
  else
    write_state offline "Miner exited; retrying in 15 seconds" "$temperature" 1
    wait_before_retry 15
  fi
done
