# 27: Meter Feed

**Phase:** Walk. **Package:** `internal/web`, `internal/mixer`.

## Goal

Live meter levels for every strip are available to the UI and to outside tools (dashboards, OBS overlays, loggers).

## Behavior

- **Poll loop:** the hub's lowest-priority job calls `Poll` (spec 21) on the bottom band, runs the strip parser (spec 24), and publishes a meter frame. It also diffs faders, mutes and solos into the shadow state.
- **Frame:** a timestamp, a sequence number, and for each strip a level (0–1) and a clip flag. Strip order is fixed and given once in a header message.
- **`/ws/meters`:** a WebSocket that sends the header, then one frame per poll. Read-only.
- **`/api/meters`:** the latest frame as JSON. With `?stream=sse`, a Server-Sent Events stream of frames.
- **Rate:** whatever the poll achieves. The target comes from the spec 20 report; this spec states no number of its own.
- **Stale:** when the band is not visible (another page is showing) or the connection is down, frames stop and a `stale` message is sent with the reason.

## Status (2026-12-09): done, checked on the console

## As built

- **`mixer.Live`** is the real console's `mixer.Mixer`. It runs the hub and, for each new screen image on the Inputs page, parses the band, publishes a meter frame and writes each present strip's fader, mute and solo into the shadow state, marked as read from the console. `Set` is refused until spec 30.
- **`venue serve` without `--demo`** now connects to the console read-only and serves the same page and endpoints. It prints each change in the console connection. It needs `VENUE_VNC_BIND` set on a machine where another route claims the console's subnet.
- **Strips:** the real console's frame has 56 entries, `in.1`–`in.48` and `fx.1`–`fx.8`. A channel the show does not use reads 0 and has no controls. The demo's frame has 72 (it also has aux, group and main meters). Clients must use the header, not a fixed list.
- **Frame:** `seq`, `at` (Unix ms), and per strip `levels`, `peaks` (peak-hold line) and `clip`. The spec asked for level and clip; peaks were added because the parser has them.
- **A frame is published only when the screen changed.** With signal present that is every poll; on a silent, still console it can pause. A pause without a `stale` message means nothing changed.
- **Outputs page:** not read. On any page but Inputs the feed is stale. Aux, group and main meters on the real console wait for spec 36.

### Endpoints

All three are read-only and open to any origin, so overlays and dashboards served from elsewhere can use them.

| Endpoint | Gives |
|----------|-------|
| `/ws/meters` | `meters` (strip ids), then `frame` messages; `stale` with a `reason` when frames stop |
| `/api/meters?stream=sse` | the same three messages as Server-Sent Events; the event name is the message type |
| `/api/meters` | one JSON object: `strips`, `stale`, `stale_reason`, and `frame` (left out while stale) |

A `stale` reason is sent once, not repeated. Frames resume by themselves; there is no "fresh" message. A stream opened in the first moment after start-up can get `stale: console page not recognised` before the first screen is read.

A meter client that is slow misses frames. One that takes more than 5 s to accept a message is dropped.

### Hub fix

A screen change first seen during a command (for example while waiting for a page to switch) was not passed to the parser unless the screen changed again. The hub now remembers it and passes it on at the next poll.

## Acceptance (met)

- Demo: `/api/meters` returns all 72 strips; the SSE stream sends the header then frames in sequence order; `/ws/meters` sends the header first, to a client from another origin too.
- Recorded console screens through the hub, parser and `/ws/meters`: levels equal the parser's; switching to Outputs sends `stale`; returning resumes frames.
- Stale: reason sent once, a new reason sent, snapshot omits the frame, stream opens with `stale` when the console is down.
- **Live (2026-12-09):** `venue serve` on the console: 56 strips, about 22 frames a second over SSE. No audio was playing, so no meter showed signal in this run.
