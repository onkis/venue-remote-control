# 34: Numeric Reader and GAIN View

**Phase:** Run. **Package:** `internal/text`, `internal/mixer`, `internal/web`.

**2026-12-18:** the reader for the EQ and HPF fields is now spec 43. What is left here is gain, delay, pan and the GAIN view.

**2026-12-29:** the INPUT section's browser side is spec 48. This spec still covers reading and setting those fields on the console.

## Goal

Read and type the small numeric fields on the Inputs page (`+21.4 dB`, `500 Hz`, `12.6:1`, `1.33 ms`), and use that for a `GAIN` view where faders set preamp gain.

## Behavior

- **Font:** learn the numeric field font (digits, `+ - . : ∞`, and the unit letters) from the selected-channel panel. Store as `font-field.json`.
- **Field map:** the rectangle of each field on the selected-channel panel goes in the manifest: gain, delay, HPF frequency, fader box, pan, and the EQ and dynamics fields used by spec 35.
- **Parse:** a field reads as a number and a unit. A reading with any `?` glyph is rejected, never guessed.
- **Write a field:** click it, type the value, press Enter, read it back.
- **GAIN view:** faders show gain. Filling it needs a sweep (one select per channel), with the same rules and caching as spec 31. Buttons for 48V, pad and phase read their lights and are set with the read-first rule from spec 30.
- This spec also upgrades spec 30's fader read-back and spec 32's send levels to exact values.

## Acceptance

- Reader tests: every numeric field in `inputs.png` reads correctly (`+21.4 dB`, `-8.1 dB`, `500 Hz`, and the rest).
- Dry-run test: writing gain types the right keys and verifies the read-back.
- On the console with Mike: change gain on a spare channel by 1 dB and back.
