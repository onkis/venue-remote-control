# 24: Strip Parser

**Phase:** Walk. **Package:** `internal/mixer`.

## Goal

Turn one image of the Inputs page's bottom band into values for all 56 strips (channels 1–48, FX 1–8): meter level, fader position, mute, solo, and which channel is selected.

## Behavior

- **Geometry** lives in `assets/templates/<version>/manifest.json` under a new `strips` key: each bank's first-strip x, strip pitch, and the y ranges for meter, mute cell, solo cell and fader travel. Values come from the spec 20 frames.
- **Meter:** count lit rows in the meter column; return a level from 0 to 1 and a clip flag. The mapping from row to dBFS uses the scale recorded in spec 20, if the console's meter scale can be established there; otherwise the feed carries the 0–1 level only.
- **Fader:** find the cap's row; convert to dB with the taper table from spec 20. Report the resolution (dB per pixel at that row) with the value, so the hub can tell a real change from one-pixel noise.
- **Mute, solo:** mute is the bottom cell (y 594, red when on), solo the middle cell (y 579, yellow when on), sampled at strip x + 6. The pointer tints the cell it is over, so classify by hue with a wide tolerance. The top cell (y 502) is ignored.
- **Geometry from spike 20:** strip pitch 15 px; bank n starts at x = 8 + 131 n; FX at x = 794; selected marker at (x + 6, 603); meter y 512–571; fader slot y 606–696; taper table in the report.
- The same parser reads the Outputs page band (spec 36) with a second geometry entry.
- **Selected:** the strip with the blue highlight.
- **Empty bank:** strips with no meter or fader drawn (41–48 in the reference frame) are reported as absent.
- The parser is a pure function: image in, values out. No VNC calls.
- **Console for the hub:** this spec also supplies the real `mixer.Console` (spec 23): `Page` from the page-tab templates, `Selected` from the blue marker, `Select` by clicking the strip's meter with the fast hold and waiting for the marker, `ShowPage` by clicking the tab. Checked on the console with a short live run: select a channel through the hub and watch it come back.

## Acceptance

- Table tests against `inputs.png` and each spec 20 frame: selected channel is 6 in `inputs.png`; the mute and solo states match the recorded truth; bank 41–48 is absent.
- Fader values for the spec 20 taper frames are within one pixel's resolution of the typed value.
- Parsing one band takes under 1 ms (benchmark), so it never limits the poll rate.
