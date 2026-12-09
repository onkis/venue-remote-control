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

## Acceptance

- Test with the demo simulator: `/api/meters` returns all strips; the SSE stream delivers frames in sequence order; `/ws/meters` sends the header first.
- Test with a fake session replaying spec 20 frames: published levels match the parser's.
- Test: switching the fake console to another page produces `stale`, and returning resumes frames.
