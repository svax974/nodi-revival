# UX contract

This document is the UX source of truth produced with Stark. It defines product
behavior before visual styling.

## UX decision brief

- **Job:** understand device health in seconds, then safely configure or inspect
  Bitcoin, mining and community apps.
- **User mode:** returning device operator; occasional app creator or community
  voter.
- **Frequency/risk:** daily monitoring, occasional configuration, high security
  and thermal risk.
- **Pattern:** monitoring cockpit for the home screen; master/detail catalog for
  the store; review-before-submit for creators.
- **Primary action:** resolve the highest-priority blocked or degraded service.
- **Secondary actions:** inspect, configure, vote, propose and request install.
- **Core path:** status → attention item → detail → explicit action → progress →
  confirmed result.
- **Recovery path:** preserve the previous safe state, explain the failure, keep
  logs available and offer retry without duplicating the operation.
- **Required states:** empty, loading, partial, stale, offline, permission
  blocked, long-running, success and error.
- **Handoff constraints:** the 320×240 display offers device preferences and
  the switch for a provisioned miner. Installation requires approval and
  local review.

## Operator journey

1. The operator sees Bitcoin sync, miner state and device temperature without
   opening a menu.
2. A single attention rail ranks offline, overheated, unsynced or pending-vote
   states.
3. Selecting an item opens its detail without losing dashboard context.
4. Starting mining requires an address, pool, thread count and explicit thermal
   limit confirmation.
5. Installation requests show permissions, source, license, resource limits and
   community decision before confirmation.
6. Long-running actions display queued/running/succeeded/failed states and an
   audit entry.

## Creator journey

1. Copy the SDK example.
2. Complete `app.nodi.json` and declare every permission/resource.
3. Run `nodi-app validate app.nodi.json` locally.
4. Open a proposal containing the source repository and immutable version.
5. Automated validation records errors next to the exact manifest path.
6. A valid proposal becomes `candidate`; community voting can begin.
7. Approval makes the app eligible for maintainer packaging and device-side
   review. It does not execute remote code automatically.

## Voter journey

1. Browse candidates with source, license, permissions and validation status.
2. Inspect the manifest and repository before choosing.
3. Vote approve or reject once per voter identifier in the MVP.
4. See quorum, approval ratio and remaining votes immediately.
5. Changing a vote replaces the previous vote and creates an audit event.

The MVP voter identifier is not Sybil-resistant. Production governance must
connect votes to verified GitHub or Discord membership before decisions become
binding.

## UI decision brief

- **Surface type:** operational dashboard plus app marketplace.
- **Platform:** local web UI and dedicated 320×240 hardware display.
- **Product thesis:** a node appliance should reveal health and risk before it
  offers features.
- **Composition:** industrial instrument panel with a priority rail and stable
  detail pane.
- **Typography:** JetBrains Mono for the web UI; an embedded Go Mono face (Go
  agent) or DejaVu Sans Mono (Python agent) on the device framebuffer for
  offline availability.
- **Direction:** industrial monospace, dry solid colors, thin rules, no crypto
  gradients or casino imagery.
- **Density:** operational on desktop; reduced to three scan zones on 320×240.
- **Primary visual:** Bitcoin synchronization progress and current blocker.
- **Color:** warm black, stone text, terminal green for healthy, amber for
  pending/stale and red only for actionable failure.
- **Motion budget:** subtle; short CSS state transitions and one status pulse.
- **Reduced motion:** all pulsing and transitions stop under
  `prefers-reduced-motion`.
- **Implementation:** Vite + React because polling, tabs, voting and detail state
  are reusable and interactive; CSS handles motion.
- **Responsive containment:** lists own their overflow, the detail pane stacks
  below 760px, and the dedicated screen layout never horizontally scrolls.
- **Assets:** no decorative bitmaps; status glyphs, rules and real operational
  data are the visual system.

## Screen inventory

| Surface | Primary content | Primary action |
| --- | --- | --- |
| Cockpit | sync, peers, miner, temperature, alerts | inspect blocker |
| Bitcoin | chain, blocks, headers, disk mode, RPC state | open diagnostics |
| Miner | opt-in state, pool, hashrate, shares, thermal stop, sync pause | configure/start |
| Store | core, approved and candidate apps | inspect app |
| App detail | source, license, permissions, votes, install state | vote or request install |
| SDK | manifest steps and validation command | copy example |
| Hardware display | Bitcoin, miner, settings and [face](FACE_SCREEN.md) pages | swipe, wake, adjust sleep, choose home page, toggle the configured miner, change expression and preview speech |
| Settings | protected web page and LCD controls | adjust sleep, choose home page, toggle the configured miner |
| Avatars | bundled and installed avatar packs, the signed [catalogue](AVATAR_CATALOG.md) with a preview, version and status per pack | choose the avatar the LCD shows; install, update or remove one |

## Avatar flow

1. The list is readable without signing in: bundled packs, installed packs and,
   once a check has succeeded, the catalogue's packs, each with a preview,
   version and one status (`fourni`, `installé`, `mise à jour`, `disponible`,
   `non supporté`).
2. Changing anything needs the settings session. The screen asks for the same
   password as the Settings screen, inline, and keeps the list visible; without
   HTTPS or without a configured password it says so and stays read-only.
3. « Vérifier les mises à jour » is the only thing that contacts the catalogue.
   It never runs by itself, and neither does an install: each is an explicit
   click. The last successful check time is always shown.
4. A refused catalogue (signature, older sequence, unknown key, newer format)
   shows the reason, lists nothing from that catalogue and leaves installed packs
   alone. An unreachable catalogue keeps the last verified list and says offline.
5. « Utiliser » sets the avatar the LCD shows; the LCD follows within one
   settings poll (15 s by default), without a restart. Removing the pack in use
   returns the LCD to `pole_position`. A pack the LCD cannot draw (procedural)
   is listed as « non supporté » with the reason, never installable.
6. Remove asks for a second click. Bundled packs cannot be removed.

## Freshness and polling

- The cockpit polls every 10 seconds and stops entirely while the tab is
  hidden; it refreshes once on return. Five seconds multiplied the API load for
  no visible benefit on a 320×240 appliance.
- A Bitcoin RPC timeout shows the last known state with an explicit
  “RPC lent” line for up to `BITCOIN_STALE_MS`. Stale data is never presented
  as live: the line and the attention rail both say so.
- Miner `paused-sync` is a normal, non-error state: amber, with the reason in
  the attention rail. Red is reserved for `thermal-stop`, `blocked` and
  `offline`.
- The hardware display redraws only when the displayed data, page, settings
  or face pose changes. The node status ignores `generatedAt`.
- Touch enables display sleep after five minutes of inactivity by default.
  The delay can be set from 1 to 60 minutes or to « Jamais ». The wake tap is
  consumed and the current page is retained. The home page applies at agent
  startup.
- The miner switch displays the requested state. The live state can still be
  paused for sync or temperature. Enabling requires an already provisioned,
  active miner profile.
