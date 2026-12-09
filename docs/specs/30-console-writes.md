# 30: Console Writes

**Phase:** Crawl. **Package:** `internal/mixer`.

## Goal

A `set` from the browser changes the real console: fader, mute, solo and pan for inputs and FX returns. Completes V1.

## Behavior

- **Mute and solo are set, not toggled.** The hub reads the cell first. If it already matches, it does nothing. Otherwise it clicks once and reads again. A click that had no effect is retried; a click is never retried without a fresh read, so a swallowed click cannot turn into a double toggle.
- **Fader** (methods measured in spike 20):
  - *Select and type* for a single exact set: select the channel (about 0.25 s), click the fader box at (76, 429), type the number, Enter (about 0.3 s). Check the result against the cap row.
  - *Drag the large panel fader* while a finger is moving a fader in the browser: one press, a stream of moves, one release. About 0.23 dB per pixel above 0 dB.
  - The mini fader is not dragged; it is too coarse.
  - **Only a validated number is ever typed.** Unparseable text sets the fader to 0 dB. -INF is typed as `-150`.
  - The result reports the value actually reached.
- **Pan:** select the channel and type, as for the fader box.
- **Held faders (spike 20, section 8):** a remote value typed into a fader the operator is holding is applied for about half a second before the surface takes it back, which is audible. If the band shows the fader as touched, the hub does not write to it. Confirming the touch highlight is the first task of this spec.
- **Operator wins:** if a read shows the control moved since the command was queued and not by this hub, the command is dropped and the client gets the console's value.
- **Failure:** after three failed attempts the command returns an error, a screenshot goes in the action log, and the hub keeps running.
- Each write is one line in the action log with the control id, the requested value and the reached value.

## Acceptance

- Dry-run tests with recorded frames: set mute on a muted channel sends no click; a swallowed click is detected and retried once; a fader set picks drag or type by resolution.
- Test: operator-wins drops a stale command.
- On the console, with Mike present: 50 mute sets and 50 fader sets on a spare channel, all reaching the requested state, with the measured time per write added to this spec.
