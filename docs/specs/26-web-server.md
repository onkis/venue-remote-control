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

## Status (2026-12-09): done, with the demo only

## As built

- **WebSocket library:** `github.com/coder/websocket` v1.8.16 (Mike's choice, 2026-12-09). Pure Go, no dependencies of its own.
- **`venue serve --demo --addr :8080`** serves the page and `/ws`, prints the address and the no-login warning, and shuts down cleanly on Ctrl-C. Without `--demo` it serves the real console read-only (spec 27); every `set` gets an `error` until spec 30.
- **Static files** are in `internal/web/static`. For now that is one plain test page that lists every strip with its name, fader value and a working mute button. The mixer UI replaces it in spec 28.
- **Control ids and values** are defined in spec 25 (`internal/mixer/controls.go`).

### Messages

Server to client:

| Type | Fields | When |
|------|--------|------|
| `hello` | `protocol` (1), `version`, `demo`, `read_only` (spec 29), `writable` (spec 30), `echo_hold_ms` | first message |
| `state` | `status`, `controls` (object keyed by id; each has `id`, `value`, `at`, `from`, and `approx` when the value was read from a coarse source) | after `hello`, and again each time the console connection comes back |
| `change` | `changes` (list of controls) | a control changed |
| `status` | `status`: `connected`, `connects`, `connected_at`, `page`, `error`, `stale`, `stale_reason` | connection or page changed |
| `ack` | `seq`, `id`, `value` (as stored, for example rounded to tenths) or `superseded: true` | a `set` was written, or replaced by a newer `set` for the same control |
| `error` | `seq`, `id`, `message` | a `set` was refused or failed, or a message was not understood (`seq` 0 if it could not be read) |

Client to server: `set` with `seq`, `id`, `value`.

A superseded `set` gets an `ack`, not an `error`: during a fader drag most sets are superseded, and that is normal.

### Echo rule

After a client sends `set` for a control, the server keeps **every** other value for that control away from that client for the hold, not only console-sourced ones as first written. The confirmed value of an older `set` from the same drag would fight the finger just as a console read-back would. When the hold ends the server sends the newest value it kept back, so the client always ends on the true value. Each new `set` restarts the hold. Other clients are not affected.

The hold is 1 s by default (`web.DefaultEchoHold`). Spike 20 gave no direct number; it saw the console take about 0.5 s to settle after a remote move fought a held fader, and the hold is twice that. It is a setting, to be tuned with the real UI.

### Slow and hostile clients

- A client is dropped when one message takes more than 5 s to send, when it falls 256 events behind, or when 64 replies are waiting for it. The mixer is never blocked.
- A client message may be at most 4096 bytes.
- A browser page from another origin is refused (HTTP 403), so a web page elsewhere cannot drive the console through a visitor's browser. Non-browser clients on the network are not restricted: there is no login.

## Acceptance (met)

- `httptest` tests: static index is served; `/ws` sends `hello` then `state`; a `set` reaches the mixer and returns `ack`; a mixer error returns `error`; bad messages return `error` and the connection stays.
- Test: two clients; one sets a fader; the other receives the `change`.
- Test: a client that stops reading is disconnected and the mixer keeps running.
- Tests: echo hold; superseded ack; `state` resent after a reconnect; clean close on shutdown; cross-origin refused.
- `venue serve --demo` ran locally: the page was served and a WebSocket upgrade succeeded. **The test page has not been opened in a browser.**

## Added by spec 31

- Client `set` with id `names.sweep`, value `true`: starts a sweep of strip names on the page showing. Acked at once.
- Heartbeat: `/ws` sends `{"type":"ping"}` every 2 s, and `/ws/meters` sends one whenever 2 s pass with nothing else sent (frames stop while the console is on a page with no strips). Clients ignore the message itself; the browser reconnects any socket silent for 7 s. Added 13 Dec 2026 after an iPad stayed on "Meters paused" although the server had seen the console return to Inputs.
- Aux send controls (spec 32) have five-part ids: `in.<ch>.send.<aux>.level` (dB, like a fader), `.on` and `.pre` (bools). They are set like any other control. The names sweep reads them too.
- `status` gains `names_done` and `names_total` while a sweep runs.
- A control's `from` can be `cache`: a value kept from an earlier run and not yet read from the console.
