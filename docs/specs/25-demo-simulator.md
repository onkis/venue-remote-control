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

## Status (2026-12-09): done

## As built

- **`mixer.Mixer`** is the interface the web layer will use: `State`, `Subscribe`, `Set(ctx, id, value)`, `MeterStrips`, `SubscribeMeters`, `Close`. The spec said `Do`; `Do` takes a function that drives the console screen, which a web client cannot send, so the shared call is `Set`. The real console gets its `Mixer` in spec 30.
- **Control ids** are `<group>.<number>.<parameter>`: `in.6.fader`, `fx.2.solo`, `aux.3.mute`, `main.fader`. Groups: `in`, `fx`, `aux`, `group`, `vca`, `main`. Parameters: `fader`, `mute`, `solo`, `pan` (inputs and FX only), `name` (read-only).
- **Values:** fader in dB, +12 to -90, rounded to tenths; anything lower becomes -150, which stands for minus infinity (the number that makes the console show -INF, and it survives JSON). Pan -100 to 100. Mute and solo are true or false. `CheckValue` rejects anything else.
- **The show:** 38 input channels by default, as the reference show has (the spec said 40), FX 1–8, 16 auxes, 8 groups, 8 VCAs and the main. 361 controls.
- **Writes** run one at a time and take the latency each. A newer write to the same control replaces one still waiting, which returns `ErrSuperseded`, as in the hub. Default latency is 300 ms: the cost of typing a fader value on a channel already selected (spike 20). A write to a different channel costs about 0.3 s more on the console; the demo does not model that.
- **Meters:** 72 per frame (VCAs have none; the main has left and right), every 50 ms. A frame is a pure function of the seed, the frame number and the control values. Input meters ignore fader and mute, as on the console; FX, aux, group and main meters follow the faders and mutes of the channels feeding them. Solo and pan do not affect meters.
- A slow meter subscriber misses frames and is never disconnected. A slow state subscriber is dropped and must subscribe again, as with the hub.
- The hub's state and subscriber code moved into a shared `board` type used by both.
- **`venue serve --demo`** starts the demo and prints the meter rate each second. It reads no `.env`. Flags: `--demo-latency`, `--demo-seed`. Without `--demo`, `serve` says it is not built yet. The web server replaces the printout in spec 26.

## Acceptance (met)

- Test: a fader command changes state after the configured delay and emits one change event.
- Test: the same seed gives the same meter sequence; a different seed gives a different one.
- Tests: the main meter follows faders and mutes; writes are serial; a newer write supersedes; 40 bad ids and values are refused.
- `venue serve --demo` ran from an empty directory with an empty environment: 20 meter frames a second.
