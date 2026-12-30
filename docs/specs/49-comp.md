# 49: COMP (Comp/Lim)

**Phase:** Run. **Package:** `internal/web`, `internal/mixer`, `internal/strip`.

## Goal

A COMP section in the CHANNEL view for the selected input channel's built-in Compressor/Limiter. It shows its settings on a transfer-curve graph with a live gain-reduction meter, and changes them on the console. The look follows Mike's reference, the dMix-128 compressor screen (30 Dec 2026).

## Decisions (Mike, 2026-12-30)

- COMP and GATE are separate entries in the CHANNEL rail (INPUT, EQ, COMP, GATE). Each uses the full width.
- The side-chain (key in, HPF/LPF key filters) is in this spec. LISTEN is left out: it is for someone at the console (Mike, 2026-12-30).
- One spec per processor: this one, then spec 50 (GATE). The graph, meter and side-chain pieces are written here and reused there.

## Controls

For input channel N:

| Id | Value | Range (Profile Guide, ch. 16) | Default |
|---|---|---|---|
| `in.N.comp.on` | bool | | off |
| `in.N.comp.threshold` | dB | -40 to +20 | 0 |
| `in.N.comp.ratio` | x:1 | 1.25 to 100 (100 is limiting) | 2 |
| `in.N.comp.attack` | ms | 0.1 to 200 | 10 |
| `in.N.comp.release` | ms | 10 to 4000 | 100 |
| `in.N.comp.knee` | | 0 (hard) to 100 (soft) | 0 |
| `in.N.comp.gain` | dB, make-up | -40 to +20 | 0 |
| `in.N.comp.key.on` | bool | | off |
| `in.N.comp.key.hpf.on`, `.key.lpf.on` | bool | | off |
| `in.N.comp.key.hpf.freq`, `.key.lpf.freq` | Hz | 10 to 20000 | 10, 20000 |

Values are rounded as the console shows them: dB to 0.1, knee to a whole number, and ms, Hz and ratio to 3 significant figures. The Comp/Lim is always keyed from its own channel, so it has no key source.

## Live meter

The frames on `/ws/meters` carry an optional `dyn` object while an input channel is selected and its panel is trusted: `{"strip": "in.25", "comp": 6, "gate": 0}`, gain reduction in dB. On the console it is read from the panel's segment meters on every frame, so it is no finer than the console's segments. The demo works it out from the channel's level, threshold and ratio.

## Behavior (browser)

- **Header:** `IN`, a `COMP` / `LIMIT` tag (the ratio at 100 is a limiter), and SIDE-CHAIN `KEY IN`.
- **Graph:** input level on x, output level on y, -80 to +20 dB. The curve is drawn from threshold, ratio, knee and make-up gain. **It is a picture, not a measurement**, as the EQ curve is (spec 45). Dragging the threshold handle moves it left or right, and `FINE` divides the travel by 4. A dot rides the curve at the channel's level from the meter feed.
- **Beside the graph:** the gain-reduction meter, falling from the top, and the channel's level meter. Both move only while COMP is the open section.
- **Faders (vertical):** THRESH, RATIO (log scale), GAIN. **Sliders:** ATTACK and RELEASE (log scales), KNEE. A double tap resets one to its default.
- **SC FILTERS:** one track, log 10 Hz to 20 kHz, with an HPF thumb and an LPF thumb, each with its own `IN`.
- Numbers are typed on the console, so they are sent at most every 60 ms, as EQ numbers are.
- Under 700 px the graph goes on top and the controls stack.

## Behavior (console)

- **Reading** happens with the EQ and the input section (`panelReading`), whenever an input channel is selected on the Inputs page. The side-chain controls are read when the C/L Sidechain tab is in front.
- **Writing:** switches are clicked only while a fresh reading shows them wrong. Numbers are typed into their fields and read back (spec 46's rules). A side-chain set brings the C/L Sidechain tab to the front first.
- `venue write-test --channel N --comp [--only …]`: one set of each control, reported in full, then everything put back.

## Read off the console (captures of 2026-12-30, `testdata/screens/3.1.1.286/dyn/`)

- **Fields** (manifest `layout.panel.dyn`, field font): threshold `-40.0 dB`…`+20.0 dB`, attack `100 us`…`200 ms`, release `10.0 ms`…`4.00 s`, ratio `1.25:1`…`100:1` (a typed whole number shows bare: `4:1`; nothing says LIMIT), knee `0`…`100`, gain `-40.0 dB`…`+20.0 dB`. Times show three figures. A block that is out shows its fields dimmer; the glyphs are the same.
- **A 4 touches the digit after it** (not a 1), so each pair `40`…`49` is its own glyph in the font; before they were all learned, `43` read as `48` (knee, 2026-12-30). A field under the mouse pointer cannot be read: a write moves the pointer away and looks again.
- **Open field:** the knob covers a row-1 field's left border, so `FieldOpen` also looks for the right border, two columns right of the text rectangle.
- **Typing:** dB, ms, Hz and ratio as shown, **except attack, which takes microseconds** whatever it shows (`200` gives `200 us`). Typed values keep only the console's own steps: attack whole microseconds, release and hold whole milliseconds (`66.5` gives `66.0 ms`), so values are rounded to those steps before they are sent (`dynStep`, and `step` in `dynamics.js`). Shown: attack `20.0 us`/`100 us`…`999 us`, then `1.00 ms`…; release and hold `10.0 ms`…`999 ms`, then `1.00 s`…. Negative numbers type fine here (unlike Right Offset, spec 48).
- **Switches:** IN is an LED (green); the filters' IN buttons light up; KEY IN is an LED. LISTEN is not a control.
- **GR meter:** 35 segments, 3 px apart, lit from the right; about 0.5 dB a segment to −12, then 1.5 dB (`scale` in the manifest). Its reading goes in the meter frame, not the store.
- **Side-chain tabs:** C/L and E/G lay out their filters and KEY IN alike; only the one in front is read. `in.N.key.tab` (`comp` or `gate`) says which is; setting it clicks the other tab. A side-chain set brings its own tab forward first.

## Acceptance

- Go and JS tests: ids, ranges and rounding; the curve and scale helpers; the reader on every capture; dry-run writes (a switch already right sends no click; a number is typed only into an open field; a side-chain set brings its tab forward first).
- `--demo` in headless Chrome: every control works, the meters move only while COMP is open, the narrow layout works, and there are no script errors.
- On the console with Mike: `write-test --comp` passes on a spare channel, and the GR meter follows a live channel.

## Status (2026-12-30): built and checked on the console.

- Console: read with the EQ block (`dynControls` in `internal/mixer/dynlive.go`, `strip.DynLayout`), written by `setDyn`, live GR in `MeterFrame.dyn`. `venue write-test --channel 25 --comp`: all 12 sets passed (64–205 ms) and were put back. New `venue set ID VALUE` for one-off changes.
- Browser: when a side-chain is unread, its panel offers SHOW C/L (or E/G) SIDE-CHAIN, which sets `in.N.key.tab`.
- Not tried yet: the iPad with a live channel's GR meter moving.

- Built: `in.N.comp.*` controls and checks (`internal/mixer/dyn.go`), the demo's values and its made-up GR in `MeterFrame.dyn`, and `DynPanel` (`static/dynamics.js`), which COMP and GATE share. The panel has the graph with its threshold handle and live dot, level and GR meters, THRESH/RATIO/GAIN faders, ATTACK/RELEASE/KNEE sliders, and the side-chain switches and two-thumb SC FILTERS. The switches and sliders INPUT and COMP share moved to `static/widgets.js`.
- Checked against `venue serve --demo` in headless Chrome at 1180 and 600 px: every control moves its value, GR follows IN, and there were no script errors.
- Browser and demo (earlier the same day): as above.
