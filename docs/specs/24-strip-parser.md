# 24: Strip Parser

**Phase:** Walk. **Package:** `internal/mixer`.

## Goal

Turn one image of the Inputs page's bottom band into values for all 56 strips (channels 1–48, FX 1–8): meter level, fader position, mute, solo, and which channel is selected.

## Behavior

- **Geometry** lives in `assets/templates/<version>/manifest.json` under a new `strips` key: each bank's first-strip x, strip pitch, and the y ranges for meter, mute cell, solo cell and fader travel. Values come from the spec 20 frames.
- **Meter:** count lit rows in the meter column; return a level from 0 to 1 and a clip flag. The mapping from row to dBFS uses the scale recorded in spec 20, if the console's meter scale can be established there; otherwise the feed carries the 0–1 level only.
- **Fader:** find the cap's row; convert to dB with the taper table from spec 20. Report the resolution (dB per pixel at that row) with the value, so the hub can tell a real change from one-pixel noise.
- **Mute, solo:** colour test at the cell positions recorded in spec 20.
- **Selected:** the strip with the blue highlight.
- **Empty bank:** strips with no meter or fader drawn (41–48 in the reference frame) are reported as absent.
- The parser is a pure function: image in, values out. No VNC calls.

## Acceptance

- Table tests against `inputs.png` and each spec 20 frame: selected channel is 6 in `inputs.png`; the mute and solo states match the recorded truth; bank 41–48 is absent.
- Fader values for the spec 20 taper frames are within one pixel's resolution of the typed value.
- Parsing one band takes under 1 ms (benchmark), so it never limits the poll rate.
