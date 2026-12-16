# Architecture

## Purpose

NOD-I Revival is a local-first appliance stack. Bitcoin and the miner remain
useful without a cloud account. The store and SDK are open contracts, not a
privileged remote execution channel.

## Component map

```text
browser :8080
    |
    v
control-ui (nginx) ---- /api ----> core-api :8787
                                      |  |  |
                     Bitcoin JSON-RPC |  |  +--> JSON store + audit log
                                      |  +-----> miner state/log (read-only)
                                      +--------> host metrics (read-only)

screen-agent (host, Go) ---- HTTP ----> status via control-ui
                   \---- host loopback :8788 ----> settings via control-ui

bitcoin-core <---- private Docker network ---- core-api
lottery-miner ---- state volume (read-only) --> core-api

core-api ---- HTTPS, signed index ----> avatar catalogue (public GitHub releases)
core-api ---- writes packs ----> /var/lib/nodi/avatars <---- reads ---- screen-agent (host)
```

## Status aggregation

`core-api` is the only component that talks to Bitcoin RPC, the miner files and
the host metrics. Every browser tab and the screen agent poll it, so the work is
shared:

- A single in-memory snapshot is reused for `STATUS_CACHE_MS` (3 s by default)
  and concurrent requests join the same in-flight build.
- `miner.log` is read as a bounded 128 KB tail, not the whole file. On the
  reference box the previous full read cost ~18 MB of I/O every 10 s.
  The reported hashrate sums the latest sample from each mining thread.
  Share acceptance lines contribute to the share count.
- A failed Bitcoin RPC returns the last good snapshot for up to
  `BITCOIN_STALE_MS` (5 min) with `stale: true` instead of flipping the cockpit
  and the panel to `offline`.
- Memory pressure uses `/proc/meminfo` `MemAvailable`, not `os.freemem()`, which
  reports cache-excluded free memory and makes the box look full.

## Trust boundaries

- Only Bitcoin P2P (`8333`) and the web UI (`8080` by default) bind to the host.
- Bitcoin RPC is private to the Docker network.
- The API never mounts `/var/run/docker.sock`.
- The screen agent reads status and writes pixels. With an opt-in touchscreen
  and a scoped token it also reads and updates the three device settings.
- The Go screen agent opens no listening socket by default. The opt-in avatar
  link (`avatarLink`, `docs/AVATAR_LINK.md`) binds one explicit LAN address,
  requires a signed request and accepts only avatar state, mood and mouth pose.
- The miner is a separate, opt-in process with CPU/thread and thermal limits.
- Community manifests are data. Approval permits packaging review, not direct
  execution from an arbitrary URL.

## Avatar catalogue

The LCD face is an [Avatar Pack](AVATAR_STANDARD.md). The control API lists,
installs and updates packs from the signed [catalogue](AVATAR_CATALOG.md), which
owns the publication and verification rules; this section owns only the NOD-I
data flow.

1. `core-api` (`services/api/src/avatar-*.ts`) is the only component that
   contacts the catalogue. A user action in the Avatars screen asks it to fetch
   `index.json` and `index.json.sig` over HTTPS, verify the Ed25519 signature
   with the public keys stamped into `hardware/screen-agent-go/avatar/standard/
   trusted-keys.json` and refuse a lower `sequence` than the highest it has seen.
2. An install downloads one archive, checks its size and SHA-256 against the
   verified index, reads it with a minimal ZIP reader, validates the manifest
   against the stamped schema and moves the pack atomically into
   `NODI_AVATAR_DIR` (`/var/lib/nodi/avatars`).
3. That directory is a **host bind mount**, not a Docker volume: the screen agent
   runs on the host as `nodi-screen` and reads it (`avatarDir`). The API writes
   (UID 1000, modes 0755/0644); the agent only reads.
4. The choice of the avatar is the `avatar` device setting (validated against
   installed and bundled ids). The agent already polls settings for the touch
   pages; at each poll it re-reads the choice and the manifest stamp of the
   chosen pack and switches without a restart. A pack the agent cannot load
   leaves the current face on screen.

The API image carries the stamped schema, keys and bundled packs at the same
relative paths as the repository, so development and the image read the same
files. A bundled and an installed pack of one id: the higher version wins, the
bundled one on a tie.

## Packages

| Path | Responsibility |
| --- | --- |
| `apps/control-ui` | cockpit, catalog, voting and SDK help |
| `services/api` | status aggregation, catalog, governance and audit API, avatar catalogue client and installer |
| `packages/sdk` | app types, JSON Schema, validation and CLI |
| `catalog` | reviewed manifests shipped with this repository |
| `examples/hello-nodi` | minimal third-party app example |
| `infrastructure/bitcoin` | reproducible Bitcoin Core image |
| `infrastructure/lottery-miner` | reproducible cpuminer image and safety wrapper |
| `hardware/screen-agent` | ST7789 320×240 rendering and preview mode (Python, legacy) |
| `hardware/screen-agent-go` | same panel and payload in Go: static ARM64 binary, no numpy; `avatar/` renders Avatar Packs, `avatarlink/` is the opt-in signed LAN endpoint driving the face |

## Persistence

- Bitcoin chain data: Docker volume `bitcoin-data` by default, or an explicit
  absolute host datadir through `BITCOIN_DATA_PATH`.
- Store proposals, votes and audit events: volume `store-data`, read/write for the API.
- Miner state and logs: volume `miner-data`, read-only for the API.
- Installed avatar packs, the highest catalogue sequence seen and the last
  verified index: the host directory `NODI_AVATAR_PATH`
  (`/var/lib/nodi/avatars` by default), bind-mounted into the API.
- Device settings: volume `settings-data`, written atomically by the API and
  mounted read-only by the miner. The API validates updates from both clients.
  The miner supervisor polls this volume for the desired state and publishes
  its actual state through `miner-data`.
- No wallet or seed is created by the MVP.

JSON persistence is deliberate for the first community prototype: it is easy to
inspect, back up and migrate. Writes are atomic, compact (no indentation, which
halved every rewrite on the eMMC) and serialized by the single API process. A
later multi-node control plane should replace it with a transactional database
without changing the SDK contract; the audit log is the first candidate once it
outgrows a few MB.

## Runtime profiles

- Default profile: Bitcoin, API and control UI.
- `miner` profile: adds the lottery miner only after explicit configuration.
- Hardware display: host systemd service, not part of the Docker failure domain.
- Local UI demo: `./start_ui.sh` starts the API with simulated status, Vite
  and the Go screen agent. The emulator replaces the display and touch
  transports while reusing the agent's render and gesture logic.

## Settings access

The cockpit uses an HTTPS origin, a password and a 12-hour session held in
API memory. Browser writes must come from the configured origin. The LCD uses
a separate token through the loopback listener. The public web proxy strips
the screen authorization headers. Neither settings path runs Docker commands.

## Optional Meshtastic radio

The host service `vx-lora` owns the USB serial port. The optional
`compose.lora.yaml` override mounts its Unix socket into the Node API.
Set `NODI_LORA_TOKEN` to the host service token. Native development can use
`NODI_LORA_PORT` to reach a service listening on host loopback.

The settings operator session protects the web journal and sends. The
LCD home screen reads the phase, node count and message count from the
existing status payload. A radio outage leaves Bitcoin and miner controls
available.

## Process supervision

`services.bitcoin` runs with `init: true`, so `docker-init` (tini) is PID 1 and
reaps orphaned processes. Without it the entrypoint's `exec bitcoind` makes
`bitcoind` PID 1, and every healthcheck run (`sh -c bitcoin-cli`, every 30 s) is
re-parented to a process that never calls `wait()`, accumulating zombies for the
life of the container (448 after two days on the reference box). The other
services do not need the flag: their PID 1 (`node`, `nginx`) already reaps its
orphans, and the miner healthcheck only uses shell builtins.

## Version policy

- Application manifests use `nodi.community/v1`.
- Container source versions and checksums are pinned.
- SDK breaking changes require a new manifest API version.
- Catalog entries use immutable semantic versions and source references.
