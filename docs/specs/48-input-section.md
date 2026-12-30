# 48: INPUT section

**Phase:** Run. **Package:** `internal/web`, `internal/mixer`, `internal/strip`.

## Goal

The CHANNEL view's INPUT section (spec 47) shows the selected channel's input controls, as the console's Input panel does: gain, 48V, pad, polarity, delay, pan, direct out and bus assignment, with the color picker below. Since 30 Dec 2026 it also reads and changes them on the console, the input-section part of specs 34 and 35.

Drafted from the console screenshots on 29 Dec 2026, away from the console, for Mike to review: `sends-ch25.png`, a mono channel from a stage-rack mic preamp, and `inputs-ch28-clear.png`, Ipod, a stereo channel from a FOH-rack line input.

## Controls

| Card | Controls | Control ids |
|------|----------|-------------|
| PREAMP | SOURCE (read-only, with a STEREO tag), GAIN slider, R OFFS slider (stereo), `48V`, `PAD`, `Ø`, `GUESS` | `in.N.input.source`, `.stereo`, `.gain` (dB), `.offset` (dB), `.phantom`, `.pad`, `.phase`, `.guess` |
| DELAY | TIME slider, `IN` | `in.N.delay.ms`, `in.N.delay.on` |
| PAN, or BAL / WIDTH on a stereo channel | the strip's pan, which is the balance on a stereo channel; WIDTH (stereo) | `in.N.pan`, `in.N.input.width` |
| DIRECT OUT | the output it is patched to (read-only), `ON` | `in.N.direct.patch`, `in.N.direct.on` |
| BUS ASSIGN | `L-R`, `C/MONO`, groups 1–8 with their names, `STEREO PAN` | `in.N.bus.lr`, `.cmono`, `.1`…`.8`, `.stereo` |
| COLOR | spec 47 | |

## Behavior

- Sliders move by the finger's travel, as faders do, and `FINE` divides it by 4. A double tap resets delay to 0 ms and pan to centre. Gain has no double tap, because a stray reset could make a channel feed back.
- **48V switches only when held for 0.6 s**, with a bar filling along the button. A short tap only says to hold it. This stops a stray touch from switching phantom power on a live microphone.
- 48V is red when on, as on the console. PAD is yellow. `Ø` is cyan. The `ON`, `IN` and bus buttons are green.
- **Ranges** are from the VENUE Profile Guide, chapter 7. Gain is +10 to +60 dB on a mic input and -20 to +18 dB on an analog line or digital input. The slider uses the channel's own range: a channel with 48V is a mic input. Right Offset is -20 to +20 dB. Delay is 0 to 250 ms.
- **GUESS** is VENUE's Gain Guess, a one-shot: one tap and the console sets gain, and pad if needed, so the signal reaches 0 dB. The button lights only until the console has done it. In the demo a guess lands on +32 dB, pad off, for a mic input and +4 dB for a line input.
- **Delay** is shown in feet, as the console shows it, then in ms: `4.7 ft · 4.2 ms`, at 1.13 ft per ms.
- **Polarity** on a stereo channel inverts only the left side (the Guide). The button's tip says so.
- Gain and delay are typed numbers on the console, so they are sent at most every 60 ms, as EQ numbers are.
- Until the console has shown a channel selected, INPUT shows its controls disabled, with no values.
- Under 700 px wide the cards stack in one column.

### Stereo channels, and line inputs

What the Ipod screenshot shows differently:

- **RIGHT OFFSET:** a second gain control under Gain, for the right side against the left. It is shown only on a stereo channel. A double tap resets it to 0 dB.
- **Bal/Width replaces Pan.** The pan control becomes the balance (`<0>` on the console), and WIDTH sits beside it. The Guide gives width as full L–R through mono at the centre to full reversed L–R. The console reads -100 `RvrStr`, 0 `Mono`, 100 `Stereo` and a signed number between (`+50`); the app shows the same.
- **No 48V or PAD.** This is because Ipod's source is a FOH-rack line input (`FOHAnalg5-6`), not because it is stereo: the Guide gives 48V and the pad only to analog stage inputs. A control a read channel does not have is hidden, not disabled. GUESS is on both.
- **Direct Out shows `-`**, not patched. INPUT shows `—`.
- **Two meters**, left and right. The CHANNEL and MIX strips still draw one meter per channel. The strip parser already tells stereo meters apart (`strip.Stereo`), but the meter feed does not carry it yet. That is a separate change.
- In the demo, channels 16 (Tracks) and 28 (Ipod) are stereo FOH line inputs.

## Read off the console (30 Dec 2026, Mike; `testdata/screens/3.1.1.286/input/`)

Mono shots on ch 25 (Stage 35); stereo shots on ch 28 (Ipod, `FOHAnalg5-6`). Each shot changes one thing from the one before (`base`, `st-base`), so some settings carry over.

- **GUESS is a one-shot.** One click sets the gain at once; a second click does nothing more, and the button does not stay lit. In the app GUESS sends `true` and lights only until the console has done it. (With no signal, `guess-1` left gain at +10.0 dB.)
- **Width** reads `Mono` (0), `Stereo` (full clockwise), `RvrStr` (full anticlockwise) and a signed number between, `+50`. The app now shows the same: -100 is `RvrStr`, 100 `Stereo`.
- **Delay is always in feet** (a console-wide setting): `10.0 f`, and 250 ms shows as `282.5 f`, so 1.13 ft per ms. The app shows `282.5 ft · 250.0 ms`. The reader divides by 1.13.
- **Direct out patch is on the Inputs page:** the box beside the switch shows `S 32`, `S 24`, or `-`. Its switch is on when its left LED is green (dark when off, `sends-ch1.png`).
- **Lamps:** a lit switch shows a coloured LED on its left. L-R and C/MONO: red. Groups 1–8: green, orange while STEREO PAN is on. PAD: green. Ø: green. Delay `IN`: light grey when in, dark when out.
- **Pan** reads `<100` (full left), `<0>`, `100>` (full right).
- **Gain** field `+10.0 dB` to `+60.0 dB`; **Right Offset** `+6.0 dB`, `0.0 dB`, `-6.0 dB`.
- **Fields open** as EQ fields do: white border, number selected (`field-gain-open`, `field-delay-open`).
- **48V** is a red button whether on or off. Off (`base`, `phantom-off`), its left LED is dark grey; on (`phantom`), the LED is lit and the whole button is a brighter orange. The reader looks at the LED.

## Code

- `static/input.js`: `InputPanel` and the pure scale helpers (tested in `meters.test.js`).
- `internal/mixer/input.go`: the ids, value checks and the demo's values.
- `internal/strip/input.go`: `InputLayout` (manifest `layout.panel.input`) and its reader; `FeetPerMs`.
- `internal/mixer/inputlive.go`: `inputControls` (published with the EQ by `readEQ`, through `panelReading`) and `setInput`. Switches go through `setPanelSwitch`, numbers through `setPanelNumber`, shared with the EQ (`eqwrite.go`).
- `venue write-test --channel N --input [--phantom]`: one set of each control, reported, then everything put back.

## Console (2026-12-30)

- **Read** whenever an input channel is selected on the Inputs page, as the EQ is: gain, right offset (stereo), delay (feet, published in ms), 48V and PAD (where shown), Ø, delay IN, direct out on, L-R, C/MONO, groups 1–8, STEREO PAN, pan (`<35` is -35, the balance on a stereo channel), width (`Mono` 0, `Stereo` 100, `RvrStr` -100, `+50`) and whether the channel is stereo. GUESS always reads off.
- **Not read:** the source and the direct-out patch (dark text on light boxes, which the field font does not know).
- **Direct out level** is not on the Inputs page at all; it is on the Patchbay page (spec 51).
- **Written:** switches are clicked only while a fresh reading shows them wrong, then watched. Gain, offset, delay, pan and width are typed into their boxes (delay in feet, to 0.1 ft; pan and width as whole numbers, `-35`) and read back. A pan set from MIX selects the channel first, so the console's selection follows it. GUESS is one click; the panel is then read again and published.
- **First run, ch 25 (mono, Stage 35), `write-test --input`:** all 11 sets reached the console and read back, 58 to 162 ms each, and everything was put back: gain 30 dB, delay 10 ms (typed 11.3), Ø, delay IN, direct out, L-R, C/MONO, groups 1 and 8, STEREO PAN, PAD. 48V, GUESS and a stereo channel were not run.
- **Pan, same day (Mike: "pan is not working").** Pan was never read or written on the console. Now it is: `write-test --input` typed `-35` on ch 25, the box showed `<35`, and it went back to `100>`. Width writes are built the same way but not yet run.
- **Stereo, same day (Mike: "still broken for stereo channels", ch 33 ProToolsStream).** The width and balance boxes' white border when open sits four and two columns left of their text (the fields' sits three), so an open box was not seen open: nothing was typed, the box stayed open, and every later write failed because an open box's text cannot be read. The width box was also missing from the open-field check, so it was never closed. Fixed (`PanBox`, `WidthBox`; frames `width-open.png`, `balance-open.png`). On ch 33 width 50 and balance -35 then set and read back in about 130 ms.
- **Right offset will not take a typed negative number.** `3.0` works; `-3.0`, `-3` and `- 3` show in the open field but leave `0.0 dB` after Enter (`spike/fieldprobe`). Mike to try by hand. Until then a negative right offset fails with the console's 0.0 dB.

## Status (2026-12-29): draft, built in `--demo` for review

- Manual pass, same day: in the demo, GUESS on channel 3 lit and showed its note, and the second tap set gain from +41.0 to +32.0 dB. Channel 9's delay read `4.2 ms · 4.7 ft`. Channel 28's +5.4 dB sat on the line-input scale. There were no script errors.

- Stereo, same day: channel 28 showed SOURCE `FOHAnalg5-6` with the STEREO tag, R OFFS, BAL / WIDTH reading `Mono`, no 48V or PAD, and Direct Out `—`. Dragging WIDTH a quarter of its track gave 51%. Channel 3 showed the mono layout. There were no script errors.
- Driven in headless Chrome against `--demo`, at 1180 × 820 and 600 × 900. A short tap on 48V did not switch it; a 0.8 s hold did. Dragging gain a quarter of the track moved it from +41.0 to +53.6 dB. Group 4 and `Ø` switched. The group names showed. There were no script errors.
