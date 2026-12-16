<!-- GENERATED COPY. Canonical file: docs-project/ui/AVATAR_STANDARD.md in the AICompanion repository. Do not edit here; run tools/sync_avatar_standard.py. -->

# Avatar Pack standard (v1)

Owner of the format of an **avatar**: the thing that represents the companion on
screen. One pack = one avatar + the colour palette of the theme that carries it.
AICompanion's desktop/mobile avatar (36 px to 2000 px) and the NOD-I's 320×240 LCD
read the same packs.

Last verified against source: 2026-12-16.

> **This file is the canonical copy.** `nodi-revival` embeds a stamped copy
> (`docs/AVATAR_STANDARD.md`) written by `tools/sync_avatar_standard.py`; never edit
> that copy. Machine-readable parts live next to the packs in
> `the_ai_team/assets/avatars/`: `avatar-pack.schema.json` (shape) and
> `conformance.json` (behaviour vectors every renderer must reproduce).

## 1. Layout of a pack

```
<id>/
  avatar.json          manifest (required)
  parts/*.json         vector parts            (kind "vector")
  sounds/*.wav|ogg     named sound slots       (optional, any kind)
  preview.png          preview, any size       (optional)
```

`<id>` = `^[a-z][a-z0-9_]{1,31}$`, equal to the directory name, unique across a host.
All paths inside a manifest are relative to the pack, use `/`, never start with `/`
and never contain `..`. Limits: a manifest ≤ 16 KiB, a part file ≤ 64 KiB, a polygon
3 to 64 vertices, a pack without sounds ≤ 1 MiB.

## 2. Manifest (`avatar.json`)

| Field | Req. | Meaning |
|---|---|---|
| `schemaVersion` | yes | `1`. A host refuses a larger value and falls back to its default pack. |
| `id`, `name`, `description` | yes / yes / no | Identity. `name` is what the theme picker shows (≤ 40 chars). |
| `license` | yes | Free text: who may use the artwork and how. |
| `kind` | yes | `vector` or `procedural` (§3). `sprites` is reserved, not defined. |
| `theme` | yes | UI palette of the theme (§6). Every kind has one. |
| `vector` | kind `vector` | Geometry, colours, expressions, parts (§4). |
| `procedural` | kind `procedural` | `{ "painter": "<id>" }`: a painter built into the host. |
| `reactions` | no, `vector` only | State and mood → expression (§5). |
| `sounds` | no | Slot → file (§7). |
| `preview` | no | Path of a PNG. |

Unknown fields are refused by the schema; hosts ignore them when loading (forward
compatibility inside one `schemaVersion`) but never act on them.

## 3. Kinds

- **`vector`** — the avatar is data: polygons on a logical canvas, rendered by the
  host's vector renderer. Works everywhere, including the NOD-I.
- **`procedural`** — the avatar is code already shipped in the host (AICompanion's
  orbs, scanner, particle fields). The pack only carries identity, palette and the
  painter id. **A host that does not know the painter id falls back to its default
  avatar (AICompanion: the `aether` painter); a host that cannot run painters at all (the
  NOD-I) falls back to its default pack.** Procedural packs are therefore never
  copied to the NOD-I.

## 4. Vector avatars

### Canvas and fitting

`vector.canvas` is the logical size (e.g. 320×240). Coordinates are integers in canvas
units, origin top-left; every source vertex lies inside `[0,W]×[0,H]` (the mouth curve may
bend a viseme outside it afterwards). A host draws the canvas **aspect-fit, centred, inside its box**
(a square 140 px box shows a 4:3 canvas as 140×105). The canvas rectangle is filled with
`colors.background`; the host picks the corner radius (the NOD-I uses none). Nothing is
drawn outside the box. The NOD-I box is exactly the canvas (scale 1).

### Parts

`vector.parts` is drawn in order, first at the back. Each part is a file mapping a
**variant** to a polygon (`[[x,y], …]`, closed automatically):

- an ordinary part: `{ "default": polygon, "<expressionId>": polygon, … }`. For the
  current expression the host uses its variant, else `default`, else draws nothing;
- `mirror: true` also draws the polygon mirrored about the vertical axis, `x' = W − x`;
- `color`: `foreground` (default) or `accent` (needs `colors.accent`);
- `role: "mouth"` (at most one): the file is `{ "rest": { "<expressionId>": polygon },
  "visemes": { "closed|wide|round|open": polygon } }`.

### Expressions and the mouth

`vector.expressions` lists the expression ids (`^[a-z][a-z0-9_]{0,31}$`) in the order a
touch screen cycles them; `defaultExpression` is the one shown when nothing resolves
(§5) and when a host has no live state (the NOD-I face page opens on it). `mouthCurve`
(default 0) bends the viseme mouth for that expression: every vertex of a **viseme**
polygon is moved to `y' = y + mouthCurve · (x − W/2)² / 3600` (integer arithmetic,
quotient truncated toward zero, `x` after any mirroring). The rest mouth is never bent.

Visemes are the five mouth poses `rest` (the expression's own mouth), `closed`, `wide`,
`round`, `open`, in increasing opening. A pack provides the four non-rest ones.
`speech.mouthTop` (optional) is the canvas `y` above which nothing may move while the
avatar speaks — the NOD-I uses it as the touch zone of its mouth.

### Rendering style

`render.pixelGrid` = *g* (default 1 = no style, plain smooth drawing; the style starts at 2)
is a style: the canvas is rasterised at
`W/g × H/g` with no anti-aliasing (a cell is lit when at least half covered) and each
cell is shown as a solid *g × g* block, so edges form steps and only the pack's colours
appear. **The NOD-I honours it exactly** (byte-reproducible, golden-tested). Other
hosts reproduce the look but not the bytes, and **ignore the grid when a cell would
fall under 2 physical pixels** (a 36 px avatar is drawn smooth).

## 5. What a host feeds an avatar

Host vocabulary, fixed by the standard:

- **states** `idle`, `listening`, `thinking`, `speaking`, `error`. AICompanion maps its
  `CompanionState`: `awaitingFollowUp → listening`, `awaitingTts → thinking`, the others
  by name;
- **moods** `neutral`, `serene`, `focused`, `happy`, `annoyed`, `sad`, `angry`, `unhappy`;
- **amplitude** 0.0–1.0, the live level of the voice being played (0 = nothing).

### Resolving an expression

First match wins; any named expression absent from `vector.expressions` is ignored:

1. state `error` and `reactions.states.error`;
2. mood ≠ `neutral` and `reactions.moods.<mood>`;
3. `reactions.states.<state>`;
4. `defaultExpression`.

### Mouth from amplitude

When the state is `speaking`, the viseme follows the amplitude (a host with timed
phoneme cues may use those instead): ≤ 0.04 `rest`, ≤ 0.18 `closed`, ≤ 0.38 `wide`,
≤ 0.62 `round`, above `open`; negative values count as 0. In any other state the mouth
is `rest`. `conformance.json` pins these cut-offs and sample resolutions.

## 6. Theme palette

`theme` colours the whole host UI while the pack is selected (Material colour scheme in
AICompanion; the NOD-I ignores it): `background`, `surface`, `primary`, `secondary`,
`onBackground`, `onSurface`, optional `onPrimary` / `onSecondary` (default `background`),
`brightness` = `dark`. Contrast rules are the host's (AICompanion: WCAG AA, enforced by
`test/widgets/accessibility_audit_test.dart` for every pack).

## 7. Sounds

Slots `wake`, `ack`, `thinking`, `speakStart`, `speakEnd`, `error` map to a mono 16-bit
WAV or Ogg Vorbis file ≤ 200 KB and ≤ 2 s. **Reserved**: loaders validate the paths and
sizes; no host plays them yet. An absent slot means silence, never a fallback sound.

## 8. Who implements what, where

| Host | Discovery | Renderer | Procedural |
|---|---|---|---|
| AICompanion | bundled `the_ai_team/assets/avatars/<id>/avatar.json` (listed through the asset manifest) | `lib/avatar/` (registry, loader, vector painter, `AvatarView`) | painters in `lib/presentation/chat/widgets/` |
| NOD-I | embedded packs, plus a directory given by the agent configuration | `hardware/screen-agent-go/avatar/` | not supported (falls back) |

`AppSettings.activeTheme` holds a pack id. Unknown id → the host's default pack.

## 9. Adding an avatar

1. Create `the_ai_team/assets/avatars/<id>/avatar.json` (+ parts, sounds).
2. List the pack's folders in `the_ai_team/pubspec.yaml` (`assets:` is not recursive).
3. Run the loader tests (`test/avatar/`): schema shape, cross-references, contrast,
   conformance.
4. If `kind` is `vector`: `tools/sync_avatar_standard.py <path-to-nodi-revival>` copies
   it to the NOD-I; `--check` fails when the copy is stale.

## 10. Licensing

A pack carries its own `license`. Artwork derived from a third-party work (a cartoon, a
brand, a character) is the author's responsibility; the project tracks the open
question for packs shipped in a public build in `docs-project/avant-ouverture-public.md`.

## 11. Not covered (on purpose)

Sprite sheets and bitmap parts (`kind: "sprites"`), per-viseme timing files, user-installed
packs on AICompanion (the loader takes a bundle today; the format already allows a
directory), blink/idle micro-animation, sound playback.
