# 30: Console Writes

**Phase:** Crawl. **Package:** `internal/mixer`.

## Goal

A `set` from the browser changes the real console: fader, mute, solo and pan for inputs and FX returns. Completes V1.

## Behavior

- **Mute and solo are set, not toggled.** The hub reads the cell first. If it already matches, it does nothing. Otherwise it clicks once and reads again. A click that had no effect is retried; a click is never retried without a fresh read, so a swallowed click cannot turn into a double toggle.
- **Fader:** the method comes from the spec 20 report.
  - *Drag* the mini fader when the target is within that row's pixel resolution.
  - *Select and type* the value into the selected channel's fader box otherwise, then read the box back.
  - The result reports the value actually reached.
- **Pan:** select the channel and type, as for the fader box.
- **Operator wins:** if a read shows the control moved since the command was queued and not by this hub, the command is dropped and the client gets the console's value.
- **Failure:** after three failed attempts the command returns an error, a screenshot goes in the action log, and the hub keeps running.
- Each write is one line in the action log with the control id, the requested value and the reached value.

## Acceptance

- Dry-run tests with recorded frames: set mute on a muted channel sends no click; a swallowed click is detected and retried once; a fader set picks drag or type by resolution.
- Test: operator-wins drops a stale command.
- On the console, with Mike present: 50 mute sets and 50 fader sets on a spare channel, all reaching the requested state, with the measured time per write added to this spec.
