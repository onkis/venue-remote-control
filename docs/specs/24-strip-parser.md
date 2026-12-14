# 24: Strip Parser

**Phase:** Walk. **Package:** `internal/mixer`.

## Goal

Turn one image of the console screen into values for every strip in the bottom band: meter level, fader position, mute, solo, and which strip is selected. Also supply the real `mixer.Console` the hub (spec 23) needs.

## Status (2026-12-09): done, checked on the console

## As built

**Package `internal/strip`** (not `internal/mixer`, so that `assets` can load the layout without an import cycle). Pure functions: image in, values out.

- **Layout** is in `assets/templates/<version>/manifest.json` under `layout`, loaded with `assets.Layout(version)`. It holds a band per page (`inputs`, `outputs`) and the page tabs.
- **Inputs band:** six banks of eight channels and FX 1–8, 56 strips. **Outputs band:** AUX 1–16, PQ 1–8, MATRIX 1–8, GROUP 1–8, VCA 1–8 and LMR, 51 strips. Both share the same rows. `Band.Find("in", 28)` gives a strip's position.
- **Present:** a strip is present if its mute cell has a black frame. In the reference show channels 39–48 are absent: **the show uses 38 channels, not 40.** The parser takes whatever the band shows.
- **Meter:** bar height and highest lit row (peak-hold line), each 0 to 1 over the meter's 57 rows. Stereo strips report both sides and the louder one. VCAs have no meter (`HasMeter` false).
  - No dB value: the mini meter's scale could not be established from the frames.
  - `Clip` is true when the peak reaches the top two rows. **This is a guess:** no frame shows a clipping meter, and the colours above the green zone have not been seen.
- **Fader:** the cap's top row, converted with the taper table from spike 20 and interpolated between points. `FaderStep` is what one pixel is worth there (0.6–1 dB above -20 dB, much more below). Rows between -90 dB and minus infinity were not measured and read as -90.
- **Touched:** a held fader's cap is tinted blue; a resting one starts pure white. One frame backs this (Mike holding channel 28).
- **Mute, solo, selected:** colour tests at the cell and marker positions, tolerant of the pointer's tint. `Selected` returns 0 if two strips are marked.
- **Page:** the lit tab is blue at one sample point per tab; the others are grey. No templates needed.
- **Speed:** 22 µs per band.

**`mixer.ScreenConsole`** is the real `Console`:

- `Page` and `Selected` read the image as above. Pages without a band (Filing, Snapshots, Patchbay, Options) report selection 0.
- `Select` clicks the strip's meter with the 20 ms hold and waits for its marker; `ShowPage` clicks the tab with the 150 ms hold and waits for it to light. Both click up to three times if the screen does not respond.
- The `Console` interface now takes the hub's `Turn` instead of a `Screen`, so it can refresh the mirror while it waits.

## Found on the console

- **Asking for the whole screen makes a select slow.** Selecting a channel redraws the whole selected-channel panel, about 2 MB of Raw pixels. Press-to-marker was about 0.2 s when polling the band only and about 0.5 s when polling the full screen (12 selects each). `Select` therefore polls the band rectangle only (`Turn.RefreshRect`). The panel arrives with the next full refresh, and stalls meters for roughly a quarter of a second when it does.
- This weakens the "Raw is enough" conclusion of spike 20: it holds for meters, not for anything that redraws the panel. A compressed encoding would help selects and sweeps (specs 31, 32, 34). Not built.
- The Snapshots page shows a band too, but it can be switched between inputs and outputs, so it is not parsed.

## Acceptance (met)

- `inputs.png`: channel 6 selected, fader -8.1 dB as its box shows, mutes as on screen, 39–48 absent.
- Channel 28 clear, muted and soloed frames read correctly, the muted one with the pointer on the cell.
- Typed fader values +12, 0, -2.9, -10, -20, -40, -90 and -INF are read back within one pixel.
- `outputs.png`: VCA 6 selected; matrix 5 and 6, VCA 6 and 7 and the centre master muted; VCAs have a fader and no meter.
- Page detection is right for eight reference frames.
- `ScreenConsole` over recorded screens: one click at the right point and hold; a second click when the first is ignored; an error after three; no click for a strip or page that does not exist.
- **Live (2026-12-09):** the hub ran on the console at 23 frames per second, read 46 strips (38 channels and 8 FX), selected channel 30 in about 0.3 s, and put the selection back on 28 after the 2 s quiet time. Three runs.

## Meter calibration (13 Dec 2026)

Measured on the console with channel 10 (Acoustic) clipping, by comparing its strip-band meter with the selected channel's large meter, which has a printed scale. Three screens agreed within half a percent of the height.

- The band meter is the large meter shrunk evenly. Height 0 is -60 dB, 0.70 is 0 dB, 1 is +15 dB. The full table is `meterScale` in `internal/web/static/meters.js`: -60, -50, -40, -30, -21, -15, -9, -3, 0, +3, +9, +15 dB at heights 0, 0.07, 0.133, 0.187, 0.303, 0.402, 0.502, 0.602, 0.701, 0.801, 0.9, 1.
- The console colours the meter green below 0 dB and yellow above. It has no red zone: when the channel clips it turns the whole bar and the peak line red.
- **Clip** is now read from that red. Before, a peak line in the top two rows counted as a clip, which flagged a loud channel whose peak line was still yellow.
- The UI draws the same: green below 0 dB, yellow above, all red while clipping.
- The scale lives in the UI only; `/api/meters` still reports heights from 0 to 1.

