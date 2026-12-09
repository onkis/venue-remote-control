# 25: Demo Simulator

**Phase:** Walk. **Package:** `internal/mixer`.

## Goal

`venue serve --demo` runs the whole server and UI with no console, so the UI can be built and tried on an iPad away from the church.

## Behavior

- The simulator implements the same interface the web layer uses for the real hub: `Do`, `Subscribe`, `State`.
- It holds 40 input channels, FX 1–8, 16 auxes, 8 groups, 8 VCAs and the main, with names, fader, mute, solo and pan.
- Meters animate from a seeded generator (same seed, same sequence), following fader and mute.
- Writes take effect after a configurable delay (`--demo-latency`, default taken from the spec 20 report), so the UI is tuned against realistic lag, not instant response.
- It sits **above** the strip parser: it produces state, not screen images. The parser is tested separately in spec 24.

## Acceptance

- Test: a fader command changes state after the configured delay and emits one change event.
- Test: the same seed gives the same meter sequence.
- `venue serve --demo` starts with no VNC settings in the environment.
