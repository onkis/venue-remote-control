# 23: Mixer Hub

**Phase:** Walk. **Package:** `internal/mixer`.

## Goal

One goroutine owns the VNC session for the life of `venue serve`. Everything else (meter polling, browser commands, CLI-style jobs) goes through it, so nothing fights over the pointer. `vnc.Client` is not safe for concurrent use.

## Status (2026-12-09): done; ran on the console in spec 24

## As built

- **Hub:** `mixer.New(source, console, options)` starts the owner goroutine. `Do(ctx, cmd)` queues a `Command` and waits for its result. The command's `Run` gets a `Turn`: its only access to the session.
- **Source:** the hub gets its session from a `Source`. `LinkSource` adapts a `vnc.Link` (spec 21). The profile check goes in the link's `OnConnect`.
- **Console:** the hub reads and changes the page and selection through a `Console` interface (`Page`, `Selected`, `Select`, `ShowPage`). Hub tests use a fake. The real one is `mixer.ScreenConsole`, built in spec 24 and checked on the console there.
- **Unreadable selection:** when the console cannot tell which strip is selected (`Selected` returns 0), the hub treats that as no information: it neither cancels the planned restore nor replaces it, and it retries the restore on a later poll.
- **Priorities:** `Write`, then `Read`, then `Background`. A long command calls `Turn.Yield()` between steps: waiting commands of a higher priority run, and for a background command one poll runs too, so meters keep moving during a sweep.
- **Coalescing:** a command with a `Key` replaces a queued command with the same key and takes its place in the queue. The replaced caller gets `ErrSuperseded`.
- **Shadow state:** `Turn.Set(id, value, origin)` stores a value (number, bool or text) with a timestamp and origin (`console` or `client`). `State()` returns a copy. `Subscribe()` returns a channel of changes; an event is sent only when a value or the status changes.
- **Slow subscribers:** one that falls 256 events behind is dropped (its channel is closed) and must subscribe again.
- **Selection care:** `Turn.Select(n)` and `Turn.ShowPage(page)` remember where the console was before the hub moved it. After the queue has been quiet for `RestoreAfter` (default 2 s) the hub puts the page and selection back.
  - The quiet time stops the selection flapping between the values of a fader being dragged.
  - If the console is not where the hub last put it, the operator moved it: the hub leaves it alone. If that happens between two hub commands, the operator's new place becomes the one to restore.
  - Selecting the strip that is already selected clicks nothing.
- **Page awareness:** every poll records the page in `Status.Page`. `Status.Stale()` is true, with a reason, when the console is disconnected or not on the Inputs page. The hub never changes a page the operator chose.
- **Polling:** when no command is waiting the hub polls the full screen (`PollWait`, default 50 ms, which is also the longest a new command waits to be noticed) and hands each new image to `Options.OnFrame`. Spec 27 puts the strip parser there.
- **Disconnects:** a command never waits for the console to come back; it fails at once with the connection error. After a reconnect, `Status.Connects` and `Status.ConnectedAt` change, and any planned restore is dropped. Old control values are kept; a timestamp before `ConnectedAt` shows a value predates the gap. Re-reading is left to whoever owns the values (the frame handler re-reads the band on its first frame; sweeps watch `Connects`).
- **Action log:** each `Write` command is one `command` line with its name and result. Clicks, drags, typing and key presses made through `Turn.Screen()` are logged as before. `screen.Screen` gained logged `Type` and `Key`, and `screen.ActionLog` an exported `Record`.
- `screen.DryRun` gained `Poll` and `Mirror`, so it can serve as a hub session in later dry-run tests.

## Acceptance (met)

- Fake-console tests: writes run before reads before background work; fader commands coalesce and keep their queue place; a sweep yields to a write after exactly one step.
- Selection is restored after the quiet time, once; not restored when the fake operator changed it; a page change is restored; a page the operator chose is left alone.
- Disconnect, reconnect, state copies, subscriptions, the dropped slow subscriber, logging, cancelling a queued command, and `Close` are tested.
- 20 concurrent callers under the race detector, with a check that only one command is ever inside the owner. The whole test file passes 25 runs in a row with the race detector.
