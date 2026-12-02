#!/usr/bin/env bash
# Build the NOD-I images away from the box, then ship them over SSH.
#
# The box boots from a 16 GB eMMC. Building cpuminer and running `npm ci` on it
# wrote several GB per update; this script builds on the workstation (multi-arch
# with buildx) and only transfers or pulls the resulting images.
#
# Usage:
#   cp .env.deploy.example .env.deploy && $EDITOR .env.deploy
#   ./deploy.sh                 # arm64 build + transfer over SSH (no registry)
#   ./deploy.sh --push          # multi-arch buildx build + push to NODI_REGISTRY
#   ./deploy.sh --no-build      # sync compose/files and restart only
#   ./deploy.sh --with-screen   # also install the Python screen agent
#   ./deploy.sh --dry-run
set -euo pipefail

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
cd "$ROOT"

if [ -f .env.deploy ]; then
  set -a
  # shellcheck disable=SC1091
  . ./.env.deploy
  set +a
fi

DEPLOY_HOST="${DEPLOY_HOST:-}"
DEPLOY_PORT="${DEPLOY_PORT:-1222}"
DEPLOY_USER="${DEPLOY_USER:-srvc}"
DEPLOY_KEY="${DEPLOY_KEY:-$HOME/.ssh/id_rsa}"
DEPLOY_DIR="${DEPLOY_DIR:-/opt/nodi-revival}"
NODI_HTTP_PORT="${NODI_HTTP_PORT:-8080}"
NODI_REGISTRY="${NODI_REGISTRY:-}"
NODI_IMAGE_TAG="${NODI_IMAGE_TAG:-$(git rev-parse --short HEAD 2>/dev/null || date +%Y%m%d%H%M%S)}"
PLATFORMS="${PLATFORMS:-linux/arm64,linux/amd64}"
TRANSFER_PLATFORM="${TRANSFER_PLATFORM:-linux/arm64}"

MODE="transfer"
NO_BUILD=0
WITH_SCREEN=0
DRY_RUN=0

log()  { printf '▶  %s\n' "$*"; }
ok()   { printf '✅  %s\n' "$*"; }
warn() { printf '⚠️   %s\n' "$*" >&2; }
die()  { printf '❌  %s\n' "$*" >&2; exit 1; }
run()  {
  if [ "$DRY_RUN" = 1 ]; then
    printf '[dry-run] %s\n' "$*"
  else
    "$@"
  fi
}

for arg in "$@"; do
  case "$arg" in
    --push) MODE="push" ;;
    --local) MODE="transfer" ;;
    --no-build) NO_BUILD=1 ;;
    --with-screen) WITH_SCREEN=1 ;;
    --dry-run) DRY_RUN=1 ;;
    -h|--help)
      sed -n '2,20p' "$0" | sed 's/^# \{0,1\}//'
      exit 0
      ;;
    *) die "Unknown option: $arg" ;;
  esac
done

[ -n "$DEPLOY_HOST" ] || die "DEPLOY_HOST is required (copy .env.deploy.example to .env.deploy)."
[ -r "$DEPLOY_KEY" ] || die "SSH key not readable: $DEPLOY_KEY"

if [ -n "$NODI_REGISTRY" ]; then
  IMAGE_PREFIX="$NODI_REGISTRY"
else
  IMAGE_PREFIX="nodi"
fi
if [ "$MODE" = "push" ] && [ -z "$NODI_REGISTRY" ]; then
  die "--push needs NODI_REGISTRY (for example ghcr.io/your-org/nodi)."
fi

SSH_OPTS=(-p "$DEPLOY_PORT" -i "$DEPLOY_KEY" -o StrictHostKeyChecking=accept-new)
RSYNC_SSH="ssh -p $DEPLOY_PORT -i $DEPLOY_KEY -o StrictHostKeyChecking=accept-new"
REMOTE="${DEPLOY_USER}@${DEPLOY_HOST}"
REMOTE_ENV="NODI_IMAGE_PREFIX='$IMAGE_PREFIX' NODI_IMAGE_TAG='$NODI_IMAGE_TAG' NODI_HTTP_PORT='$NODI_HTTP_PORT'"

services=(bitcoin api control-ui lottery-miner)
dockerfile_for() {
  # A case statement instead of an associative array: macOS ships bash 3.2,
  # which has no `declare -A` and would fail under `set -u`.
  case "$1" in
    bitcoin) echo infrastructure/bitcoin/Dockerfile ;;
    api) echo services/api/Dockerfile ;;
    control-ui) echo apps/control-ui/Dockerfile ;;
    lottery-miner) echo infrastructure/lottery-miner/Dockerfile ;;
    *) die "Unknown service: $1" ;;
  esac
}

# ── 1. Build ────────────────────────────────────────────────────────────────
if [ "$NO_BUILD" = 0 ]; then
  log "Checking Docker buildx…"
  docker buildx version >/dev/null 2>&1 || die "docker buildx is required."
  if [ "$MODE" = "push" ]; then
    log "Building multi-arch images ($PLATFORMS) → $IMAGE_PREFIX"
  else
    log "Building $TRANSFER_PLATFORM images → $IMAGE_PREFIX"
  fi
  for service in "${services[@]}"; do
    image="$IMAGE_PREFIX/$service:$NODI_IMAGE_TAG"
    if [ "$MODE" = "push" ]; then
      run docker buildx build --platform "$PLATFORMS" --push \
        -t "$image" -f "$(dockerfile_for "$service")" .
    else
      run docker buildx build --platform "$TRANSFER_PLATFORM" --load \
        -t "$image" -f "$(dockerfile_for "$service")" .
    fi
    ok "$image"
  done
fi

# ── 2. Sync the compose project ─────────────────────────────────────────────
log "Syncing compose files to ${REMOTE}:${DEPLOY_DIR}…"
run ssh "${SSH_OPTS[@]}" "$REMOTE" "mkdir -p '$DEPLOY_DIR' '$DEPLOY_DIR/hardware/screen-agent' '$DEPLOY_DIR/hardware/screen-agent-go'"
# No --delete on compose.yaml: rsync would remove the remote .env and volumes.
run rsync -az -e "$RSYNC_SSH" compose.yaml "$REMOTE:$DEPLOY_DIR/"
for dir in catalog examples scripts; do
  run rsync -az --delete -e "$RSYNC_SSH" "$dir/" "$REMOTE:$DEPLOY_DIR/$dir/"
done
if [ "$WITH_SCREEN" = 1 ]; then
  # The Go agent shares /etc/nodi/screen.json with the Python one but needs no
  # Python files on the box.
  run rsync -az -e "$RSYNC_SSH" \
    hardware/screen-agent/fixture.json \
    hardware/screen-agent/config.example.json \
    "$REMOTE:$DEPLOY_DIR/hardware/screen-agent/"
fi
ok "Files synced"

# ── 3. Ship images ──────────────────────────────────────────────────────────
if [ "$NO_BUILD" = 0 ] && [ "$MODE" = "transfer" ]; then
  log "Transferring images over SSH (docker save | docker load)…"
  images=()
  for service in "${services[@]}"; do
    images+=("$IMAGE_PREFIX/$service:$NODI_IMAGE_TAG")
  done
  if [ "$DRY_RUN" = 1 ]; then
    printf '[dry-run] docker save %s | gzip -1 | ssh … docker load\n' "${images[*]}"
  else
    docker save "${images[@]}" | gzip -1 | ssh "${SSH_OPTS[@]}" "$REMOTE" 'gunzip | docker load'
  fi
  ok "Images loaded on the box"
fi

# ── 4. Restart on the box ───────────────────────────────────────────────────
log "Restarting the stack…"
if [ "$DRY_RUN" = 1 ]; then
  printf '[dry-run] remote: cd %s && %s docker compose … up -d --remove-orphans\n' "$DEPLOY_DIR" "$REMOTE_ENV"
else
  ssh "${SSH_OPTS[@]}" "$REMOTE" "
    set -eu
    cd '$DEPLOY_DIR'
    $REMOTE_ENV docker compose config --quiet
    if [ '$MODE' = 'push' ]; then
      $REMOTE_ENV docker compose pull
    fi
    if grep -q '^MINER_ENABLED=true' .env 2>/dev/null; then
      $REMOTE_ENV docker compose --profile miner up -d --remove-orphans
    else
      $REMOTE_ENV docker compose --profile miner rm -sf lottery-miner >/dev/null 2>&1 || true
      $REMOTE_ENV docker compose up -d --remove-orphans
    fi
    # Reclaim eMMC: old image layers and build cache are the largest avoidable
    # consumers on a 16 GB boot device.
    docker image prune -f >/dev/null
    docker builder prune -f >/dev/null
    docker compose ps
  "
fi
ok "Stack restarted"

# ── 5. Optional screen agent ────────────────────────────────────────────────
if [ "$WITH_SCREEN" = 1 ]; then
  log "Building the Go screen agent ($TRANSFER_PLATFORM)…"
  run sh -c 'cd hardware/screen-agent-go && GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o nodi-screen .'
  run ssh "${SSH_OPTS[@]}" "$REMOTE" "mkdir -p '$DEPLOY_DIR/hardware/screen-agent-go'"
  run rsync -az -e "$RSYNC_SSH" \
    hardware/screen-agent-go/nodi-screen \
    hardware/screen-agent-go/install.sh \
    hardware/screen-agent-go/nodi-screen-go.service \
    hardware/screen-agent-go/config.example.json \
    "$REMOTE:$DEPLOY_DIR/hardware/screen-agent-go/"
  log "Installing the screen agent on the box…"
  run ssh "${SSH_OPTS[@]}" "$REMOTE" "cd '$DEPLOY_DIR' && sudo hardware/screen-agent-go/install.sh"
  ok "Screen agent installed"
fi

# ── 6. Health check ─────────────────────────────────────────────────────────
if [ "$DRY_RUN" = 0 ]; then
  log "Waiting for the cockpit…"
  for _ in $(seq 1 30); do
    # curl lives in the API image, not necessarily on the host.
    if ssh "${SSH_OPTS[@]}" "$REMOTE" "cd '$DEPLOY_DIR' && $REMOTE_ENV docker compose exec -T api curl -fsS http://127.0.0.1:8787/api/health >/dev/null 2>&1"; then
      ok "Cockpit healthy on http://$DEPLOY_HOST:$NODI_HTTP_PORT"
      exit 0
    fi
    sleep 2
  done
  die "The cockpit did not answer in 60 s: docker compose logs --tail=100 api control-ui"
fi

ok "Deployment plan complete (dry run)."
