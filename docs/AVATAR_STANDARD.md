<!-- GENERATED COPY. Canonical file: docs/AVATAR_STANDARD.md in the avatar-packs repository. Do not edit here; run tools/sync_apps.py there. -->

# Avatar Pack standard (v1)

Owner of the format of an **avatar**: the thing that represents the companion on
screen. One pack = one avatar + the colour palette of the theme that carries it.
AICompanion's desktop/mobile avatar (36 px to 2000 px) and the NOD-I's 320×240 LCD
read the same packs.

Last verified against source: 2026-12-16.

> **This file is the canonical copy** (repository `avatar-packs`). AICompanion and
> `nodi-revival` embed stamped copies written by `tools/sync_apps.py`; never edit a copy.
> Machine-readable parts live next to the packs in `avatars/`: `avatar-pack.schema.json`
> (shape) and `conformance.json` (behaviour vectors every renderer must reproduce).
> Publishing, listing, installing and updating packs: `docs/AVATAR_CATALOG.md`.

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
| `version` | no (yes to be published) | Semantic version of the pack (`1.0.0`); update checks compare it. |
| `id`, `name`, `description` | yes / yes / no | Identity. `name` is what the theme picker shows (≤ 40 chars). |
| `license` | yes | Free text: who may use the artwork and how. |
| `kind` | yes | `vector` or `procedural` (§3). `sprites` is reserved, not defined. |
| `theme` | yes | UI palette of the theme (§6). Every kind has one. |
| `vector` | kind `vector` | Geometry, colours, expressions, parts (§4). |
| `procedural` | kind `procedural` | `{ "painter": "<id>" }`: a painter built into the host. |
| `reactions` | no, `vector` only | State and mood → expression (§5). |
| `sounds` | no | Slot → file (§7). |
| `accent` | no | A brief animation played now and then while the avatar rests (§5a). |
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

## 5a. Accents (a brief animation at rest)

An accent is the small sign of life an idle avatar makes now and then: a blink, a ripple,
a glint. **Optional** — a pack without `accent` stays perfectly still. `accent.everyMs`
= `[min, max]` (1500–60000 ms, min ≤ max): the pause before the next accent is drawn
at random in that range, restarted after each one.

- **`vector`**: `frames` (1–8) = `{ "ms": 30–500, "variants": { "<partId>": "<variant>" } }`.
  Each frame replaces, for its duration, the named parts' variant with another one (an
  expression id of the pack, or `default`) while everything else stays as is; then the
  avatar returns to normal. Total ≤ 1000 ms. A blink = `eyes → serene` (closed lids) for
  ~120 ms. A frame whose variant equals the current one changes nothing.
- **`procedural`**: `effect` is one of three host-drawn overlays, the same for every
  painter: `ripple` (one ring that expands and fades), `flare` (a brief rise of the glow),
  `sweep` (a bright band crossing the avatar left to right); `durationMs` 100–1000
  (default 700). The pack does not draw anything itself.

Rules every host follows: accents run **only while the state is `idle` or `listening`**
and the avatar is visible; never when reduced motion is requested; one at a time; and
the cost stays bounded — frames are drawn only while an accent runs, a timer (not a
permanent ticker) schedules the next one, so a resting avatar costs no frames between
accents. The speaking mouth, an expression change or any other state cancels the
running accent at once.

## 6. Theme palette

`theme` colours the whole host UI while the pack is selected (Material colour scheme in
AICompanion; the NOD-I ignores it): `background`, `surface`, `primary`, `secondary`,
`onBackground`, `onSurface`, optional `onPrimary` / `onSecondary` (default `background`),
`brightness` = `dark`. Contrast rules are the host's (AICompanion: WCAG AA, enforced by
`test/widgets/accessibility_audit_test.dart` for every pack).

## 7. Sounds

Slots map to a mono 16-bit PCM WAV file ≤ 200 KB and ≤ 2 s (Ogg Vorbis is reserved: no host decodes it yet), one per host event:

| Slot | Event |
|---|---|
| `wake` | the companion starts listening (wake word, button) |
| `ack` | the user's request was understood and accepted |
| `thinking` | the reply starts being prepared (played once, never looped) |
| `speakStart` / `speakEnd` | the companion's voice starts / ends |
| `error` | the companion enters the `error` state |

A present slot **replaces** the host's own sound for that event; an absent slot leaves the
host's behaviour for that event exactly as it is (its own sound, or none). Sounds play
through the host's existing sound engine (never a second one), one at a time, and a sound
never delays or blocks speech nor the microphone path. A host without audio (the NOD-I)
ignores the slots.

## 8. Who implements what, where

| Host | Discovery | Renderer | Procedural |
|---|---|---|---|
| AICompanion | bundled `the_ai_team/assets/avatars/<id>/avatar.json` (listed through the asset manifest) plus installed packs (`docs/AVATAR_CATALOG.md` §6) | `lib/avatar/` (registry, loader, vector painter, `AvatarView`) | painters in `lib/presentation/chat/widgets/` |
| NOD-I | embedded packs, plus the directory given by the agent configuration (filled by the catalogue install) | `hardware/screen-agent-go/avatar/` | not supported (falls back) |

`AppSettings.activeTheme` holds a pack id. Unknown id → the host's default pack.

## 9. Adding an avatar

1. In the `avatar-packs` repository create `avatars/<id>/avatar.json` (+ parts, sounds) with a
   `version`; `python3 tools/publish.py` validates it against the schema.
2. Run the host tests (AICompanion `test/avatar/`, nodi-revival `go test ./...`) after syncing:
   `python3 tools/sync_apps.py --aicompanion <checkout> --nodi <checkout>`.
3. AICompanion lists the pack folders in `the_ai_team/pubspec.yaml` (`assets:` is not recursive)
   for every bundled pack.
4. To distribute it through the catalogue add its id to `publish.json` `public`; otherwise it
   stays private to the repository and the apps that bundle it.

## 10. Licensing

A pack carries its own `license`. Artwork derived from a third-party work (a cartoon, a
brand, a character) is the author's responsibility; the project tracks the open
question for packs shipped in a public build in `docs-project/avant-ouverture-public.md`.

## 11. Not covered (on purpose)

Sprite sheets and bitmap parts (`kind: "sprites"`), per-viseme timing files, accents
that react to something other than the clock.
