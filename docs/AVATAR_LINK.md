<!-- GENERATED COPY. Canonical file: docs/AVATAR_LINK.md in the avatar-packs repository. Do not edit here; run tools/sync_apps.py there. -->

# Avatar link: AICompanion drives the NOD-I face

Owner of the wire protocol by which a companion app tells a NOD-I screen agent what the
avatar should show right now (state, mood, mouth). The face page of the LCD then follows the
companion instead of being a standalone toy. Format of the avatars themselves:
`docs-project/ui/AVATAR_STANDARD.md`.

Last verified against source: 2026-12-16 (implemented in AICompanion `lib/services/avatar_link/` and the NOD-I agent).

> **Canonical copy** (repository `avatar-packs`). AICompanion (`docs-project/ui/`) and `nodi-revival`
> (`docs/`) embed stamped copies written by `tools/sync_apps.py`; never edit a copy.

## 1. Principles

- **Off by default.** The agent opens no socket unless `avatarLink` is configured.
- **LAN only, never public.** The agent binds one explicit address (an IP literal of a private network — RFC 1918, unique-local IPv6, link-local, loopback or the
  100.64.0.0/10 range used by VPNs such as Tailscale; a wildcard, a public address, an empty host or a host name
  is refused). The box is not to be port-forwarded.
- **State, not content.** Only `state`, `mood` and `viseme` cross the link: never text, audio,
  names or history.
- **The shared secret never travels.** Requests are signed (§3); the secret lives in
  `avatarLink.secretPath` (0600) on the box and in the app's secure store.
- **The app pushes on change only**, plus a heartbeat; the box returns to its own behaviour
  when the link goes quiet.

## 2. Messages

Agent configuration (`/etc/nodi/screen.json`): `"avatarLink": { "listen": "192.168.1.20:8790",
"secretPath": "/etc/nodi/avatar-link.secret" }`. The secret is 32 random bytes in hex
(`openssl rand -hex 32`), file mode 0600; a missing, unreadable or shorter-than-32-byte secret
disables the link with a log line.

| Request | Body | Answer |
|---|---|---|
| `POST /avatar/state` | JSON ≤ 512 bytes: `{"v":1,"state":"speaking","mood":"happy","viseme":"open"}`. `v` required (= 1); `state` ∈ `idle listening thinking speaking error`; `mood` ∈ the standard moods; `viseme` ∈ `rest closed wide round open`; every field but `v` optional, an absent field keeps its last value (initially `idle`, `neutral`, `rest`). Unknown fields are refused. | `204` accepted · `400` invalid · `401` bad or stale signature (empty body, whatever the cause) · `413` too large (answered before authentication: the body must be read to verify it) · `429` over 30 messages/s (authenticated requests only) or box busy |
| `GET /avatar/info` | none | `200` `{"v":1,"avatar":"<pack id>","expressions":[…],"live":true|false}` — a pairing test; same signature rule |

## 3. Signature

Headers `X-Avatar-Time` (Unix **milliseconds**) and `X-Avatar-Signature` =
`hex(HMAC-SHA256(secret, time + "\n" + METHOD + "\n" + path + "\n" + body))`, compared in
constant time. **The HMAC key is the UTF-8 bytes of the secret as text** (pinned by `linkSignature` in `avatars/conformance.json`) (the 64 hex characters of the file,
trimmed of surrounding whitespace), not the 32 bytes they encode; `time` is the decimal Unix milliseconds exactly
as sent in `X-Avatar-Time`, `path` the request path without query. A request more than 30 s (30 000 ms) away from the box's clock is refused (`401`); within
that window a replay can only repeat a face state, which is accepted, **but the box refuses an already seen
(`time`, signature) pair inside the window**; a client therefore makes its `time` strictly increasing (it adds 1 ms when
the clock has not moved), so two identical messages are never byte-identical (`401`) so a captured message cannot drain the rate limit. The box answers `401`
with no detail on any failure, and never logs the secret or a signature.

## 4. What the box does with it

- The agent resolves the expression with the standard's rules (`ResolveExpression`,
  `AVATAR_STANDARD.md` §5); `viseme` is honoured only while `state` is `speaking`, else `rest`.
- **Live** = a valid message arrived in the last 10 s. While live, a message counts as
  touch activity (wakes the screen). **The first message of a live period** brings up the Face
  page; if the user then swipes elsewhere, later heartbeats do not pull them back. When the link
  goes quiet for 10 s the display returns to the page it left if it is still on the Face page,
  and normal sleep applies. A local touch on the Face page during live keeps working but is
  overridden by the next message.
- Accents (`AVATAR_STANDARD.md` §5a) run while live and `idle`/`listening`.

## 5. App side (AICompanion)

Settings, a "NOD-I display" section: switch, address (`host:port`), secret (secure store, never in
the settings box, never synced or exported), a Test button (`GET /avatar/info`). The service
subscribes to the companion state, mood and amplitude (`visemeForAmplitude`), sends a message
when one of the three changes (viseme at most 20 per second, coalesced) and a heartbeat every
4 s while enabled, backs off on errors, and never blocks or slows the conversation. Traces
`[avatar-link]`: connect, refusal reason, state changes at low rate; never the secret, a
signature or the address's credentials.

## 6. Not covered

TLS (the signature protects the secret and authenticity, not confidentiality of three small
enums on the LAN), automatic discovery (mDNS), several apps driving one box, audio.

**Platform note — cleartext.** The link is plain HTTP to a private IP. Android 9+ and Flutter's own `HttpClient`
policy refuse cleartext, and a network security config cannot allow an IP range. A client therefore must **not**
use a platform HTTP stack for this link: it speaks a minimal HTTP/1.1 (`Connection: close`, `Content-Length` or
chunked answers, no redirects) over a raw TCP socket owned by the app, which no platform cleartext policy
inspects. This keeps the app-wide cleartext policy untouched. iOS and macOS additionally need the local-network
permission (`NSLocalNetworkUsageDescription`).
