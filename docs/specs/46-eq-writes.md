# 46: EQ Writes on the Console

**Phase:** Run. **Package:** `internal/mixer`.

## Goal

Change the selected input channel's EQ and HPF on the real console.

## Decision (Mike, 2026-12-18): type into the fields

Numbers are typed into the console's fields, as `--type-faders` does for the fader box. No measuring spike was run first, so the list under "To confirm" is checked on this spec's first console run. Dragging the console's knobs or graph may come later.

## Behavior

- **Switches** (`EQ IN`, `ANALOG`, band `IN`, shelf/bell, HPF `IN`): the switch is read first and clicked only if a fresh reading shows the wrong state; then the light is watched, and a swallowed click is retried (spec 30's rule for mute and solo).
- **Numbers:** the channel must be the selected one. The pointer rests on the field, the field is clicked, and **nothing is typed until the field is seen open on the right channel**. Then the value and Enter. The field is read back with spec 43's reader and must show the value typed.
- Only a validated number is ever typed: text the console cannot parse resets a control (spike 20).
- A set for a channel that is not selected selects it first; it stays selected (spec 42).
- A field left open by someone is closed with Escape, entering nothing.
- `venue write-test --channel N --eq` on a spare channel: sets each kind of field several times, checks the read-back, times it, and puts everything back.

## To confirm on the first console run (Mike present)

- The fields open on a click as the fader box does, and whether they need the same 400 ms rest first.
- The form a frequency takes when typed (`3480` or `3.48k`).
- Each band's frequency and Q limits, and what a number outside them does.
- How long a typed value takes to show.

## Acceptance

- Dry-run tests on captured frames: a switch already right sends no click; a number is typed only into an open field; a read-back that differs fails the write.
- On the console with Mike: `write-test --eq` passes on a spare channel; one band dragged from the iPad.

## Status (2026-12-18)

Built: `internal/mixer/eqwrite.go`, `venue write-test --channel N --eq`. Dry-run tests pass on captured frames. **Not yet run on the console**, so everything under "To confirm" is still open.

- A field open for typing keeps its dark inside; its border turns white and its number is selected (`strip.FieldOpen` looks at the left border).
- What is typed, until the console run says otherwise: gain `3.0`, Q `1.50`, frequency in whole Hz (`3480`).
- The read-back must be near what was asked (gain 0.05 dB, frequency 2%, Q 3%) and the value the field shows is what is published. If the console makes something else of the number, the write fails and says what the console set.
- `write-test --eq` first does one set of each kind and reports it in full, then the timed runs (band IN, gain, frequency, Q on Hi Mid), then puts everything back. It does not touch ANALOG.

## Console run (2026-12-18, channel 25, Mike present)

`write-test --channel 25 --eq --count 10` passed: every set reached the requested state and everything was put back.

| Kind | Reached | p50 | p90 | max |
|---|---|---|---|---|
| band IN | 10/10 | 113 ms | 152 ms | 152 ms |
| gain | 10/10 | 564 ms | 584 ms | 584 ms |
| frequency | 10/10 | 574 ms | 601 ms | 601 ms |
| Q | 10/10 | 566 ms | 1691 ms | 1691 ms |

Confirmed:

- The fields open on a click after the 400 ms rest. Whether a shorter rest works was not tried; the rest is most of each typed set's time.
- Frequency is taken as plain Hz (`2000`). Gain as `3.0`, Q as `1.50`.
- The console rounds Q to its own steps: 1.50 typed shows 1.49. The value shown is what is published.
- EQ IN, band IN, bell/shelf and HPF IN each toggled and toggled back in 94–256 ms.

Still open: each band's frequency and Q limits, what a number outside them does, and ANALOG (not touched by the run).

## Latency work (2026-12-18, channel 25, Mike present)

Mike asked for about 100 ms a set. Three changes got typed sets from about 570 ms to about 105 ms:

- **No rest before the click.** Unlike the fader box, these fields open without one (`--field-rest` on `write-test` still sets one, to compare).
- **Successive clicks alternate between two spots 20 px apart in the field.** With no rest, a second click on the same spot within about half a second was swallowed (10 of 10 second sets needed a retry, about 870 ms each); the console seems to take it for a double-click.
- **Only the field's area is asked for** while waiting for it to open and to show the value. The selection is checked on the frame read just before the click, not again after it.

`write-test --channel 25 --eq --count 20` after the changes:

| Kind | Reached | p50 | p90 | max |
|---|---|---|---|---|
| band IN | 20/20 | 102 ms | 132 ms | 132 ms |
| gain | 20/20 | 106 ms | 140 ms | 153 ms |
| frequency | 20/20 | 102 ms | 135 ms | 138 ms |
| Q | 20/20 | 102 ms | 143 ms | 149 ms |

The browser now sends EQ numbers at most every 60 ms (was 150 ms). The HPF's top frequency is 500 Hz (Mike, read off the console); sets above it are refused and the handle stops there.
