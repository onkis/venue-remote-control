# 44: EQ State

**Phase:** Run. **Package:** `internal/mixer`.

## Goal

The EQ and HPF of input channels as controls, so the browser can show and set them.

## Controls

For input channel N (`<band>` is `hi`, `himid`, `lomid` or `lo`):

| Id | Value |
|---|---|
| `in.N.eq.on`, `in.N.eq.analog` | bool |
| `in.N.eq.<band>.gain` | dB, -18 to +18 |
| `in.N.eq.<band>.freq` | Hz, 20 to 20000 |
| `in.N.eq.<band>.q` | 0.1 to 10 |
| `in.N.eq.<band>.on` | bool |
| `in.N.eq.hi.shelf`, `in.N.eq.lo.shelf` | bool: true is shelf, false is bell |
| `in.N.hpf.on` | bool |
| `in.N.hpf.freq` | Hz, 20 to 20000 |

The gain range is the console graph's. **The frequency and Q limits are provisional:** each band's real limits are read off the console in spec 46's run.

## Behavior

- **Reading (console):** on every frame where an input channel is selected and its panel can be trusted to belong to it (the name reader's test, spec 31), the EQ block is read with spec 43's reader. A reading seen on two frames running is published, exact, from the console. The values of a channel that is not selected stay as last read.
- **Demo:** every input channel starts with an EQ (a few channels shaped, the rest flat). A set applies after the demo latency.
- Until spec 46 is built the real console refuses EQ sets ("not built yet").

## Status (2026-12-18): the controls and the demo are built. Reading from the console waits for spec 43.

## Acceptance

- `ParseEQ` and `CheckValue` tests: every id above, and the near misses, with ranges.
- Demo test: an EQ set is stored and published.
- Live test on recorded frames (after spec 43): selecting channel 6 publishes the values of `inputs.png`.

## Status, console half (2026-12-18)

Built: `internal/mixer/eqread.go`. On the Inputs page, once the name reader trusts the panel, the EQ block and the HPF are read on every frame and a reading seen twice running is published, `FromConsole`. A field that is not read keeps its last value. Tested on a captured frame; not yet run live against the console. Channels that have not been selected since the server started have no EQ values, and the view says so.
