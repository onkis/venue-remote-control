# 22: Pointer and Key Primitives

**Phase:** Walk. **Package:** `internal/vnc`, `internal/screen`.

## Goal

The driver can press, move and release the pointer separately, and hold modifier keys. Today it has only `Click`, `Type` and `Key`.

## Behavior

- `PointerDown(p)`, `PointerMove(p)`, `PointerUp(p)`.
- `Drag(from, to, steps, hold)`: move to `from`, press, move in `steps` equal steps, release at `to`, waiting `hold` between events.
- `KeyDown(k)`, `KeyUp(k)`, with key constants for Ctrl, Alt and Shift, plus the arrow keys.
- `Click` keeps its four-state shape. Its hold time comes from the spec 20 report (150 ms until then).
- Add the same methods to the `screen.Session` interface. `DryRun` records them without sending. `ActionLog` writes one line per `Drag` (from, to, steps), not one per move.
- Each drag releases the button on any error path, so the console is never left with the button held.

## Acceptance

- Fake-server tests assert the exact pointer and key events, in order, for `Drag` and for a Ctrl-held click.
- A test forces a write error mid-drag and asserts a button-up event was attempted.
- `DryRun` replays a recorded drag.
