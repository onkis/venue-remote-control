# 29: MIX View

**Phase:** Crawl. **Package:** `internal/web/static`.

## Goal

The main mixing screen: a scrolling bay of channel strips and a pinned master strip, laid out as in `docs/mixer-design.md` §4. Built and tuned against `--demo`; it drives the console once spec 30 lands.

## Behavior

- **Strip**, top to bottom: dB readout, pan slider, mute, solo, fader beside a live meter, scribble strip (number and name; the number alone until spec 31).
- **Fader:** `PointerEvent` with pointer capture and `touch-action: none`. Several faders can be moved at once. Double-tap sets 0 dB. A `FINE` toggle scales movement.
- **Sending:** while a finger is down, the latest value is sent at a fixed interval, and once more on release. The fader shows the finger's value while held and the console's value otherwise (the echo rule in spec 26).
- **Honest values:** when the server reports a fader's resolution as coarse (spec 24), the readout shows `≈`. An unacknowledged change shows a pending mark on the strip.
- **Banks:** drawer buttons scroll the bay to `1–8` … `33–40`, `FX`. Swiping the scribble row scrolls.
- **Master strip:** pinned right, shows Main L-R.
- **Mute and solo** buttons show console state, and a pending state until acknowledged.

## Acceptance

- `--demo` on iPad Safari: two faders move at once; dragging a fader never scrolls the page; bank buttons scroll. Mike checks by hand.
- Browser unit tests: fader position to dB and back (the UI's own scale), the send throttle, and the echo-hold logic.
- With `--demo-latency` raised to 1 s the UI stays usable: no jumping back under the finger.
