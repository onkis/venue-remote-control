# 26: Web Server and Protocol

**Phase:** Walk. **Package:** `internal/web`. Command: `venue serve`.

## Goal

`venue serve` serves the embedded UI and a WebSocket that carries state to browsers and commands back.

## Behavior

- Flags: `--addr` (default `:8080`), `--demo`.
- Static files come from `internal/web/static` through `embed`. No build step.
- **WebSocket library:** pick one small, pure-Go library and record the choice here. The standard library has none.
- **`/ws`:** JSON messages, each with a `type`.
  - Server to client: `hello` (protocol version, console version, demo flag), `state` (full shadow state, sent on connect and after a reconnect), `change` (one or more control changes), `status` (connected, page, stale).
  - Client to server: `set` (control id, value, client sequence number), answered by `ack` or `error` with the same sequence number.
- **Control ids** are strings such as `in.6.fader`, `in.6.mute`, `fx.2.solo`, `main.fader`. The full list is in this spec and grows with later specs.
- **Echo rule:** after a client sends `set` for a control, the server does not send that client a console-sourced `change` for the same control for a short hold (spec 20 sets the time), so read-back does not fight a finger on a fader.
- A slow client is dropped rather than allowed to block the hub.
- **Access:** no login. The server is reachable by anyone on the LAN or tailnet; this follows Mike's decision that remote writes are always allowed. The startup log prints the listen address and says so.

## Acceptance

- `httptest` tests: static index is served; `/ws` sends `hello` then `state`; a `set` reaches the hub and returns `ack`; a hub error returns `error`.
- Test: two clients; one sets a fader; the other receives the `change`.
- Test: a client that stops reading is disconnected and the hub keeps running.
