# 22: Pointer and Key Primitives

**Phase:** Walk. **Package:** `internal/vnc`, `internal/screen`.

## Goal

The driver can press, move and release the pointer separately, and hold modifier keys. Today it has only `Click`, `Type` and `Key`.

## Status (2026-12-09): done

## As built

`internal/vnc` (`Client`):

- `PointerDown(p)`, `PointerMove(p)`, `PointerUp(p)`. `PointerMove` keeps the button as it was last sent.
- `Drag(from, to, steps, hold)`: arrive at `from` with the button up, press, move in `steps` equal steps, release at `to`, waiting `hold` after each event. The last held move lands exactly on `to`.
- `ClickWith(p, hold)`: the four-state click with a chosen hold. `Click(p)` uses `ClickHold`, which stays at 150 ms.
- `HoldFast` (20 ms) for the channel band and the selected-channel panel, where spike 20 registered 50 of 50. `HoldSlow` (150 ms) for page tabs and Filing, where spike 00 measured it.
- `KeyDown(k)`, `KeyUp(k)`, and key constants `KeyCtrl`, `KeyAlt`, `KeyShift`, `KeyLeft`, `KeyRight`, `KeyUp`, `KeyDown`.
- **Button safety:** if an event cannot be sent while the button is down, `Drag` and `ClickWith` make one more attempt to send a button-up at the pointer's last position, even though the connection is already marked broken.

`internal/screen`:

- The `Session` interface has the same methods, so `DryRun` and `*vnc.Client` both satisfy it.
- `Screen.Drag(name, from, to, steps, hold)` writes **one** action-log line per drag, with `x`, `y`, `to_x`, `to_y` and `steps`.
- `Screen.ClickAtWith(name, p, hold)` is `ClickAt` with a chosen hold.
- `Screen.WithKey(k, fn)` holds a key around `fn` and releases it even if `fn` fails.
- `DryRun` records every action (`Actions()`), sends nothing, and moves to its next screenshot after a click, a drag or a pointer release.

## Acceptance (met)

- Fake-server tests assert the exact pointer events, in order, for `Drag`, and the key and pointer order for a Ctrl-held click.
- A test fails the connection's fourth write in the middle of a drag and asserts a fifth write was attempted: a button-up at the last position reached.
- `DryRun` replays a recorded drag and advances to the next screen.
- The action log holds one line for a drag, and click lines carry no drag fields.

**Not run on the console:** these exact functions. Spike 20 sent the same event sequences by hand (drags on both faders, 20 ms clicks) and they worked.
