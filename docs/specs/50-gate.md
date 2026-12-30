# 50: GATE (Exp/Gate)

**Phase:** Run. **Package:** `internal/web`, `internal/mixer`, `internal/strip`.

## Goal

A GATE section in the CHANNEL view for the selected input channel's built-in Expander/Gate, built from spec 49's pieces: graph, gain-reduction meter, faders, sliders and side-chain.

## Controls

For input channel N:

| Id | Value | Range (Profile Guide, ch. 16) | Default |
|---|---|---|---|
| `in.N.gate.on` | bool | | off |
| `in.N.gate.threshold` | dB | -60 to +20 | 0 |
| `in.N.gate.ratio` | x:1 | 1.25 to 100 (100 is a gate, lower an expander) | 100 |
| `in.N.gate.attack` | ms | 0.02 to 500 | 1 |
| `in.N.gate.release` | ms | 10 to 4000 | 250 |
| `in.N.gate.hold` | ms | 10 to 4000 | 100 |
| `in.N.gate.range` | dB | -80 to 0 | -20 |
| `in.N.gate.key.on`, `.key.hpf.on`, `.key.lpf.on` | bool | | off |
| `in.N.gate.key.hpf.freq`, `.key.lpf.freq` | Hz | 10 to 20000 | 10, 20000 |
| `in.N.gate.key.source` | text | Self, any input or hardware input | Self |

## Behavior

As spec 49, except:

- **Header tag:** `GATE` at ratio 100, `EXP` below.
- **Graph:** an expander or gate curve. Below the threshold the output falls at the ratio, down to the range floor.
- **Faders:** THRESH, RATIO, RANGE. **Sliders:** ATTACK, HOLD, RELEASE.
- **Meter:** the gate's gain reduction, from the meter frame's `dyn.gate`.
- **Side-chain:** a set brings the console's E/G Sidechain tab to the front first. `key.source` is read. It is set through the selector's menu only if the capture shows that menu can be read safely; otherwise it stays read-only and this spec says so.

## Read off the console (2026-12-30)

The gate block sits 110 px under the comp's, with the same field shapes (hold in knee's place, range in gain's). Attack takes microseconds, as the comp's. The E/G Sidechain tab (`dyn/eg-tab.png`) puts its filters and KEY IN where the C/L tab does, and adds KEY SOURCE and SOURCE PICKOFF menus (dark text on a light box: not read, so `key.source` stays read-only and unread on the console). The gate meter's scale (−60…0, same segments) is from its labels: no capture shows it lit.

## Acceptance

As spec 49, with `write-test --gate`.

## Status (2026-12-30): built and checked on the console with spec 49.

`venue write-test --channel 25 --gate`: all 7 block sets and all 5 side-chain sets passed and were put back. Not done: the key source (left read-only, Mike 2026-12-30) and a capture of the gate meter lit.
