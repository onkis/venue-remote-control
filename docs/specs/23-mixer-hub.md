# 23: Mixer Hub

**Phase:** Walk. **Package:** `internal/mixer`.

## Goal

One goroutine owns the VNC session for the life of `venue serve`. Everything else (meter polling, browser commands, CLI-style jobs) goes through it, so nothing fights over the pointer. `vnc.Client` is not safe for concurrent use.

## Behavior

- **Hub:** `mixer.New(session)` starts the owner goroutine. `Do(ctx, cmd)` queues a command and waits for its result. `Subscribe()` returns a channel of state changes.
- **Queue priorities:** writes first, then on-demand reads, then the background poll. A long sweep (spec 31) yields between steps so a write waits for at most one step.
- **Coalescing:** a newer fader command for the same channel replaces an older one still in the queue.
- **Shadow state:** the last known value of every control the hub has read or written, with a timestamp and a source (`console` or `client`). `State()` returns a copy.
- **Selection care:** a command that must select a channel or change page records what was selected before, and restores it when the queue goes idle. The operator's own change of selection or page cancels the restore.
- **Page awareness:** the hub knows which page is showing (templates in `assets/templates/<version>/`). If the FOH screen is not on Inputs, band polling pauses and state is marked stale; the hub does not switch the page back by itself.
- **Reconnect:** on a `Reconnected` event (spec 21) the hub re-reads everything and marks the gap in the state.
- **Action log:** every write goes through `screen.ActionLog`.

## Acceptance

- Tests with a fake session: priority order holds; fader commands coalesce; a sweep yields to a write.
- Test: selection is restored after a command, and not restored if the fake operator changed it.
- Test: run with the race detector and 20 concurrent callers.
