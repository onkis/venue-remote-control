# 32: Aux Sends

**Phase:** Crawl. **Package:** `internal/mixer`, `internal/web`.

## Goal

`AUX SENDS` view: pick an aux, and the channel faders show and set each channel's send to it (sends on faders).

## Constraint

The console shows a channel's 16 sends only when that channel is selected (the Aux Sends panel in `inputs.png`). There is no screen that shows one aux across all channels. So filling this view costs one channel select per channel, and it changes the FOH screen's selected channel while it runs.

## Behavior

- **Read:** selecting an aux in the UI starts a sweep (as in spec 31) that reads that aux's send level, on/off and pre/post for each channel. Levels fill in as the sweep reaches them. Values are cached and marked with their age.
- **Send level reading** uses the numeric reader if spec 34 is done; until then it reads the encoder ring position, which is coarse, and says so in the UI.
- **Write:** select the channel, set the send (type the value, or drag the encoder; spec 20's findings decide), read back.
- **UI:** the purple wash from the design doc, the aux's name, and the aux master on the pinned strip (control added in spec 36; shown read-only until then).
- Any aux may be changed. There is no whitelist.

## As built (10 Dec 2026)

- **Control ids:** `in.<ch>.send.<aux>.level` (dB, as a fader; below -90 is off), `.on` and `.pre` (bools). Input channels only; FX returns are not read.
- **Panel:** `layout.panel.sends` in the manifest. Sixteen knobs, two to a row. Each has a ring of 15 lights, an ON button, a PRE switch and a name field. A stereo aux pair (9/10 in this show) has one knob for both; the reader notices the missing second knob, and both auxes' ids carry the pair's send.
- **Free read:** whenever an input channel is selected, by anyone, all of its sends are read with no clicks: ON, PRE, and the level as far as the ring tells. The ring has 16 states for 61 knob positions, so a ring level is the middle of 3–5 positions: within about 1.5 dB above -20 dB, much coarser below. It is marked approximate (`≈` in the UI). No lights reads as off.
- **Sweep:** the names sweep of spec 31 selects every channel, so it reads every send of every channel on the way. There is no separate sweep per aux. Opening AUX SENDS shows the console's Inputs page and, if no send is known yet, asks once for that sweep.
- **Cache:** `var/sends.json`, shown dimmed and italic until read again. Not per show, as for names. Ages are not shown.
- **Write, level:** press the knob, which makes its name field show the exact level; drag one pixel per knob position; read the field again; let go. The value the field shows is published as exact and kept while the ring still agrees with it. The field is read with `font-value.json` (`learn-value-font.sh`).
  - A knob has 61 positions a pixel apart: -INF, -103, -91.9 … +12.0 dB, about 0.7 dB apart above -20 dB (`taper` in the manifest). A long drag can land a little between two positions, so the result is within half a position of the request, not always on the table.
  - No "operator moved it" or "someone is holding it" check yet, unlike faders.
  - The numeric reader of spec 34 is not needed for levels this program set. Levels set on the console stay approximate until then.
- **Write, ON and PRE:** read, click only if wrong, read again, as for a mute.
- **UI:** `AUX SENDS` tab. A row of aux buttons with their names; the input channels with the send's level on the fader, `ON` in place of `MUTE` (green) and `PRE` in place of `SOLO`; the purple wash; the aux's master pinned on the right once the aux strips are known (they are read on the console's Outputs page).
- **Commands:** `venue write-test --channel N --aux A` times level, ON and PRE sets of one send and puts them back.

### Console results (10 Dec 2026, channel 25, show Baseline 10.18.26)

| Send | Level sets | ON sets | PRE sets |
| :-- | :-- | :-- | :-- |
| aux 16 | 10/10, p50 125 ms, max 159 ms | 10/10, p50 264 ms | 10/10, p50 269 ms |
| aux 1 | 20/20, p50 106 ms, max 162 ms | 20/20, p50 276 ms | 20/20, p50 267 ms |
| aux 9 (stereo pair) | 20/20, p50 104 ms, max 171 ms | 20/20, p50 267 ms | 20/20, p50 271 ms |

- Every send was put back to off, post, -INF and checked on the screen.
- The three knobs follow the same 61-position table, each swept a pixel at a time.
- A full Inputs sweep read all 1,824 send controls (38 channels) in 32 s, the same as names alone.
- Opening AUX SENDS in a browser against the console showed the cached sends and names for all 38 channels.
- Found and fixed: a send asked to go to off could stop at -127 dB, one step above -INF.

### Not built, or not checked

- **Mike has not yet confirmed a send on the surface** (the last acceptance line): everything above was verified on the ECx screen only.
- Setting a send from the browser on the real console (only `write-test` and the demo have driven writes).
- FX returns' sends; the pan of a stereo pair's send.
- Held-knob streaming while a finger drags: each value is a press, a move and a release.
- A `4` touches the digit after it in the value field. Only the pairs seen (`42`, `47`, `4.`) are known; a level between -40 and -49.9 dB with another digit cannot be read, and that write fails without moving the knob.
- While this was tested someone selected channel 1 on the console several times, which pulled the selection back mid-sweep; the sweep skips a strip it cannot read in 2 s and says nothing.

## Acceptance

- Dry-run test over recorded frames: a sweep for aux 3 returns the expected sends.
- `--demo`: switching between MIX and AUX SENDS swaps fader values and colours.
- On the console with Mike: set one send on a spare channel and confirm on the surface. *(Set and verified on screen; surface check still owed.)*
