# Spike 20: Mixer Report

**Result: PASS (2026-12-09).** All three gates are met. Two questions are still open (see the end).

Run from Mike's Mac over **Wi-Fi** (not wired) against the console at 192.168.111.190, show loaded, audio playing on channel 28 ("Ipod"). Code: `spike/mixer`. Raw frames: `var/spike20/` (not committed); reference frames copied to `testdata/screens/3.1.1.286/`.

## Gates

| Gate | Result |
|------|--------|
| Meters update at least 5 times per second | **About 20 per second**, on Wi-Fi |
| A channel can be selected reliably and its fader set within 0.5 dB | **Yes.** 50/50 selects; typed values land exactly |
| Mute and solo states can be read from the band | **Yes** |

## 1. Meter rate

Incremental requests in a loop for 30 s each, Raw encoding:

| Region | Updates/s | Gap p50 / p90 / max | Data |
|--------|-----------|---------------------|------|
| Bottom band (1024x230) | 19.8 | 34 / 136 / 292 ms | 13 KB per update, 262 KB/s |
| Meter rows only (960x95) | 20.4 | 34 / 136 / 288 ms | 10 KB per update, 201 KB/s |
| Full screen | 21.4 | 34 / 129 / 193 ms | 17 KB per update, 365 KB/s |

- The rate is set by the server, not by the region size or the link: UltraVNC sends only the changed rectangles. Asking for the full screen costs almost nothing extra.
- A new connection's first full frame takes about 2.0–2.4 s. This is a one-time cost with a persistent connection.
- Raw encoding is enough. No other encoding is needed.

## 2. Click speed and channel select

Clicking a strip's meter in the band (y = 540) selects the channel. Time is from button press to the blue highlight appearing.

| Hold per pointer state | Registered | p50 | p90 | max |
|------------------------|-----------|-----|-----|-----|
| 150 ms | 20/20 | 208 ms | 234 ms | 288 ms |
| 75 ms | 20/20 | 170 ms | 214 ms | 285 ms |
| 40 ms | 20/20 | 202 ms | 232 ms | 244 ms |
| 20 ms | 50/50 | 210 ms | 244 ms | 266 ms |
| 10 ms | 20/20 | 207 ms | 239 ms | 251 ms |
| 0 ms | 50/50 | 144 ms | 164 ms | 200 ms |

- Fast clicks work in the band. The 150 ms hold from spike 00 is not needed here. Use 20 ms as a margin; a select costs about 0.25 s in all.
- A 40-channel sweep is therefore about 10 s of selects, plus reading time.

## 3. Fader: three ways to set it

**Type a value.** Click the selected channel's fader box at (76, 429): the text is selected. Type the number and press Enter. The fader moved about 300 ms after the click started. Values land exactly (`-5` gives `-5.0 dB`).

- **`-150` gives `-INF`.**
- **Hazard: text the console cannot parse sets the fader to 0.0 dB.** Typing `-inf` did this. Only ever type a validated number.

**Drag the large fader** in the Input panel (cap at x = 76). The cap follows the pointer pixel for pixel: 10 px moved it 9–10 px, 1 px moved it 1 px, 20 px in 40 ms moved it 19 px.

**Drag the mini fader** in the band. Also pixel for pixel (8 px moved 8 px). The cap changes colour while held.

### Taper (channel 28)

Top row of the cap, in screen pixels:

| dB | Mini fader row | Large fader row |
|----|----------------|-----------------|
| +12 | 606 | 169 |
| +6 | 612 | 194 |
| +3 | 616 | 207 |
| 0 | 620 | 220 |
| -2.9 | 624 | 235 |
| -5 | 627 | 246 |
| -10 | 635 | 272 |
| -15 | 642 | 297 |
| -20 | 649 | 320 |
| -30 | 655 | 339 |
| -40 | 658 | 350 |
| -60 | 661 | 362 |
| -90 | 664 | 372 |
| -INF | 667 | not recorded |

- Mini fader: 61 px of travel. About 0.75 dB per pixel from +12 to 0, about 0.7 dB to -20, then 1.7 dB and worse.
- Large fader: about 0.23 dB per pixel from +12 to 0, about 0.2 dB down to -20, 0.5 dB to -30, then coarser. Good enough to read a selected channel to about a quarter dB above -20.
- For exact values, type.

## 4. Mute and solo

Each strip in the band has three cells. For the strip whose left edge is `x0`, sample at `x0 + 6`:

| Cell | y | Meaning | Off | On |
|------|---|---------|-----|----|
| Top | 502 | Not solo or mute. Shows a green "B" on channels 17–24 in this show. Meaning unknown. | `262822` | green |
| Middle | 579 | **Solo** | `2c2b25` | yellow `fefd0d` |
| Bottom | 594 | **Mute** | `2b2727` | red `fc0b0b` |

- Clicking the mute cell toggles mute; the cell changed in 50–100 ms. Clicking the middle cell toggles solo (about 130 ms). The panel SOLO button at (30, 460) also works (73 ms).
- **The pointer tints the cell it is over** (muted reads `ff991f`, unmuted `6f3535`). Move the pointer off the band before reading, or classify by hue with wide tolerance.
- The meter keeps showing signal while a channel is muted.

## 5. Band geometry

- Strip pitch is 15 px. Bank n (0-based) starts at x = 8 + 131 n; FX 1–8 start at x = 794.
- Selected channel: pixel (x0 + 6, 603) is blue (`4573e0`).
- Meter: y 512–571. Fader slot: y 606–696.

## 6. Pages

- **Outputs page:** the band shows outputs instead of inputs: AUX 1–8, AUX 9–16, PQ 1–8, MATRIX 1–8, GROUP 1–8, VCA 1–8, LMR, each with meter, solo, mute and fader. Input meters are not visible there.
- **Snapshots page:** the input band stays visible, with a side tab to switch it between `1-48` and `OUTPUTS`. The snapshot list (number and name) is on the left in the list font.
- The status bar (snapshot name, mode) is on every page.

## 7. Network note

A VPN on Mike's Mac claimed the route to 192.168.111.0/24, so a plain dial timed out. The spike binds its socket to `en0`. `venue serve` needs a setting for this.

## 8. Remote write to a fader held on the surface

Mike held channel 28's fader on the surface at +0.3 dB. `-10` was typed into its fader box remotely.

- The fader went to -10 dB (large cap row 271) for about half a second, then returned to +0.3 dB (row 218) and stayed there.
- So **the surface wins, but the remote value is applied first**, and that dip is audible.
- While the fader was held, the mini cap in the band no longer matched the normal cap colour (the white-row test failed). This looks like a touch highlight and may let the hub see that the operator is holding a fader. Not yet confirmed with a frame of a known touched, unmoved fader.

## 9. Correction from spec 24 (same day)

Section 1 says asking for the full screen costs almost nothing extra. That is true for meters only. After a channel select the console redraws the whole selected-channel panel (about 2 MB Raw). Press-to-marker over 12 selects each:

| Polling | p50 | p90 |
|---------|-----|-----|
| Band only | 206 ms | 230 ms |
| Full screen | 460–510 ms | 510–560 ms |

The select timings in section 2 were taken polling the band only.

## Not answered

- **Operator collisions (question 7), partly answered.** While Mike moved a fader on the surface, 200 of 200 remote channel-select clicks registered (100 at 20 ms hold, 100 at 0 ms), with the same latency as before. This covers select clicks during a surface fader move only. Not covered: surface button presses, and the ignored click recorded in spec 02 (a Filing page click), which did not reproduce here.
- **Wired Ethernet.** Everything above is over Wi-Fi. Wired can only be equal or better.
- A second VNC viewer was not tried.
- What the top cell ("B") means.

## What changes in the specs

- Spec 21: no new encoding. Poll the full screen, not a sub-rectangle.
- Spec 22: click hold drops to 20 ms for band and panel controls.
- Spec 24: solo is the middle cell; ignore the pointer tint; geometry as above.
- Spec 30: type for exact fader values, drag the large fader for continuous moves; never type unvalidated text; `-150` for -INF.
- Spec 36: the Outputs page has its own band with the same layout, so the strip parser is reused.
