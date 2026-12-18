# 45: EQ View

**Phase:** Run. **Package:** `internal/web` (browser files only).

## Goal

In the CHANNEL view, the selected input channel's EQ as a graph with handles to drag. It works fully in `--demo`; on the console it shows values once spec 44 reads them and changes them once spec 46 is built.

The layout follows the reference Mike gave (2026-12-18): the channel's strip on the left, the graph in the middle, band controls under it. Colours, fonts and controls are this project's (`docs/mixer-design.md` §4).

## Behavior

- **Graph:** frequency 20 Hz to 20 kHz on a log axis, gain -18 to +18 dB, grid lines at the usual marks. The white curve is the sum of every band that is in, and the HPF if it is on. With `EQ IN` off the curve is drawn dim.
- **The curve is a picture, not a measurement.** It is computed in the browser from the values with the standard audio-EQ-cookbook filters (peaking, shelving, 12 dB/octave high-pass). The console's own filter shapes are not known.
- **Handles:** HPF, Lo, Lo Mid, Hi Mid, Hi, each in its own colour, at the band's frequency and gain (the HPF sits on the 0 dB line). A band that is out is drawn hollow.
  - Tap or drag a handle to select its band. The selected band's own curve is shaded.
  - Drag: frequency left and right, gain up and down (HPF: frequency only). The handle moves by the finger's travel; `FINE` divides it by 4.
  - Double-tap: gain to 0 dB.
  - Each handle captures its own pointer; the graph has `touch-action: none`.
- **Readout** for the selected band: `141 Hz  +3.9 dB  Q 1.89`.
- **Under the graph:** a band-select row; for the selected band `IN`, a Q slider, and `SHELF` on Hi and Lo; `EQ IN` and `ANALOG` for the whole EQ.
- **Values** go through the control store as faders' do: a held handle shows the finger's value until the console answers. A number is typed on the console (spec 46), which takes about 100 ms (measured 18 Dec 2026), so during a drag the console steps to the newest value about ten times a second. EQ numbers are sent at most every 60 ms.
- The left rail lists the channel's sections. For now it has one entry, `EQ`.

## Status (2026-12-18): built; works in `--demo`. iPad and console not yet checked.

- Driven in headless Chrome against `--demo`: dragging the Hi Mid handle changed its frequency and gain; a double-tap set the gain to 0 dB; the Q slider, band `IN`, `EQ IN`, the HPF band (no gain, Q or shelf) and `SHELF` on Lo all worked, with no script errors. Two fingers at once were not tried.
- The HPF is drawn whether or not `EQ IN` is on: on the console it is in the input section, not the EQ.
- On the real console the view says "The console has not shown this channel's EQ yet" until spec 44 reads it.

## Code

- `static/eq.js`: scale mappings and filter responses. Pure; tested in `meters.test.js`.
- `static/channel.js`: the view.

## Acceptance

- Browser tests: a peaking band of +6 dB at 1 kHz gives +6 dB at 1 kHz and under 0.1 dB at 20 Hz and 20 kHz; a high-pass at 100 Hz gives about -3 dB at 100 Hz; flat bands give a flat curve; the x and y mappings round-trip.
- `--demo` on the Mac and the iPad: every control works; two fingers move two handles.
