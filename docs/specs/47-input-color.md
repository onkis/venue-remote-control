# 47: INPUT section and channel color

**Phase:** Run. **Package:** `internal/web` (browser files only).

## Goal

The CHANNEL view gets an `INPUT` section, above `EQ` in its rail. It will later hold the input controls: gain, polarity, 48V, direct out. For now it holds a color picker that tints the channel's strip, as Pro Tools' Color Palette does for a track. The color is a label in the browser. Nothing is read from or written to the console.

## Decisions

Mike's (2026-12-19):

- The tint shows wherever the channel's strip is drawn: MIX, AUX SENDS, and the CHANNEL view's strip and title.
- It is kept on this device (localStorage), as the USER bank is. Each device has its own colors.
- The picker is a grid of preset swatches, hue across and light to dark down, with `NONE`.
- A color follows the strip id (`in.5`), not its name.

Claude's (Mike can override):

- Input channels only, since only they open in CHANNEL. The storage is keyed by strip id, so other strips can be added later.
- CHANNEL still opens on `EQ`. Which section is shown is remembered while the page is open.
- INPUT has only the picker until the input-control specs exist: no placeholder controls.
- 48 swatches: 12 hues × 4 shades, made in code.
- The tint is a wash over the strip's grey, and the solid color on the scribble and the fader cap's line. The scribble text is dark or light, whichever reads on the color.

## Behavior

- **Rail:** `INPUT`, then `EQ`. On screens under 700 px wide the rail is a row above the section.
- **INPUT:** the heading `COLOR`, the swatch grid (a radio group; the current color is outlined), `NONE`, and a note that the color stays in this browser. A tap sets the selected channel's color at once, in every view.
- **Title:** a tinted channel has a bar of its color beside its number.
- **Strips:** `.strip.tinted` with `--tint` and `--tint-text`. In AUX SENDS the tint lies over the sends' purple wash, and the scribble shows the tint, not the aux purple.
- **Storage:** one key, `tints`: `{"in.5": "#d6995c"}`. Damaged data gives no colors; an entry that is not `#rrggbb` is dropped. A refused or full storage is ignored: the colors then last until the page closes. Colors are read once when the page loads, so another tab's changes show after a reload.

## Code

- `static/tint.js`: the palette, load/save, `setTint`, and the page's shared tints (`tintOf`, `pickTint`, `onTint`).
- `static/mix.js`: `applyTint`, for MIX, AUX SENDS and the CHANNEL strip.
- `static/channel.js`: the rail and the INPUT section.

## Status (2026-12-19): built; works in `--demo`. iPad not yet checked.

- Driven in headless Chrome against `--demo`, at 1180 × 820 and 600 × 760. Picking a swatch tinted the CHANNEL strip, the title and the MIX strip, and no other strip. The color was still there after a reload. Another channel showed `NONE` pressed. `NONE` cleared the color. AUX SENDS showed both washes. There were no script errors.

## Acceptance

- Browser tests: the palette has 48 different `#rrggbb` colors; `hslHex` gives pure red, green and blue; load and save round-trip; damaged JSON, an array, bad entries, a refused storage and no storage all give a usable result.
- `--demo` on the iPad: the swatches are easy to tap, and the tint shows in MIX, AUX SENDS and CHANNEL.
