# 51: Direct out LEVEL

**Phase:** Run. **Package:** `internal/web`, `internal/mixer`, `internal/strip`.

## Goal

A LEVEL control for the selected input channel's direct out, in the DIRECT OUT card of the CHANNEL view's INPUT section (spec 48).

## Controls

For input channel N:

| Id | Value | Range |
|---|---|---|
| `in.N.direct.level` | dB, as a fader: `-150` is -∞ | -∞ to +12 (the Guide: "up to 12 dB of gain can be added") |
| `in.N.direct.read` | bool, a one-shot like GUESS: `true` reads the level off the console, then it reads `false` | |

Values below -90 dB become -∞, and the rest are rounded to tenths, as for the faders.

## Behavior

- **LEVEL is five buttons: 0, +3, +6, +9, +12** (dB), under the patch box and ON (Mike, 2026-12-30, replacing a slider). The button matching the level is lit. A level that matches no button, set on the console, shows beside them (`-10.0 dB`).
- **There is no READ button.** Until the level is read the readout shows `—`, and the buttons still work: a press reads the level as it sets it. The browser sends that set although the control has not been read yet (`tap(…, { unread: true })`). `direct.read` stays for the command line and `write-test`.

## The console

The console's **Inputs page has no direct-out level**. Its Direct Out block shows only the patch box and the ON switch. The level is on the **Patchbay page**, in the channel strip at bottom left: a Direct Out field (`+0.6 dB` in `patchbay.png`) with a knob and IN. Mike chose (2026-12-30) to have each set **hop to Patchbay**:

1. The channel is already selected on Inputs.
2. The Patchbay tab is clicked. Patchbay has no page key.
3. The strip's name is checked against the channel, so a wrong strip is never changed.
4. The value is typed into the level field and read back.
5. The console goes back to Inputs (`Turn.Visit`).

The engineer sees the page flash for about a second. `direct.read` makes the same hop without typing. The level is also read whenever the console is left on Patchbay.

## Read off the console (3.1.1.286, captures in `patchbay/`)

- **The strip is the same on every Patchbay tab** (INPUTS, OUTPUTS, DIRECTS) and on a stereo channel.
- **The level field** uses the Inputs panel's field font: `+6.0 dB`, `-10.0 dB`, `+12.0 dB`; the bottom reads `-INF` (glyphs learned from `min.png`). Typing `-150` gives `-INF`, as in a fader box. The knob covers the field's right end; an open field has a white border on its left, as on the Inputs panel.
- **The name box** uses the Inputs page's name font at the same size. The font matches whole columns, so the box is read 34 px tall with the text 4 px below its top, as on Inputs. A long name may be cut short there, so a name that starts the stored one (six letters or more) also matches.
- **Speed:** a read takes about 0.8 s, with 0.3 s on Patchbay. A set takes about 1 s.

## Status

Built 30 Dec 2026: browser, demo and console.

- Browser and demo: LEVEL drags, a double tap gives 0.0 dB, READ stays hidden in the demo.
- On the console, ch 25: `venue set in.25.direct.read true` read -10.0 dB. Sets of -6, 0, +12, -∞ and -20.5 each read back. `write-test --channel 25 --input --only direct.level,direct.on` passes and puts everything back. The console ends on Inputs with the channel still selected.
- Mike's slider run on ch 9 found that every other set in a quick run failed with "the show does not use this strip": the next set read the Inputs band while the console was still redrawing it. The hop now waits for the band to be drawn in full (`bandDrawn`).
- Buttons, live on ch 25 from a headless browser: +3 then +6 pressed 150 ms apart both reached the console. Of +12 then +9, +12 was replaced while waiting and +9 reached it.
