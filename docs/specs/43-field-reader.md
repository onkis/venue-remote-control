# 43: Field Reader

**Phase:** Run. **Package:** `internal/text`, `internal/strip`.

## Goal

Read the EQ block and the HPF of the selected channel's panel: the numbers in the small fields and the state of the switches. This takes over the reader half of spec 34 for these fields.

## Behavior

- **Font:** `font-field.json`, the small field font (`0–9 + - .`, `dB`, `Hz`, `kHz`), learned with `venue font learn` from recorded frames by `learn-field-font.sh`.
- **Field map** in the manifest, `layout.panel.eq` and `layout.panel.hpf`: each number field's rectangle, and for each switch a click point and the point whose colour shows its state.
- **Fields:** `EQ IN`, `ANALOG`; for Hi, Hi Mid, Lo Mid and Lo: gain (dB), Q, frequency (Hz; `kHz` is scaled) and `IN`; shelf/bell on Hi and Lo; HPF `IN` and frequency.
- **Parser:** `strip.EQPanel.Read(img, font)` returns typed values and, per field, whether it was read. A field with a `?` glyph or text that is not a number and its unit is not read. Nothing is guessed.

## Captures needed from the console (spare channel, Mike present)

`inputs.png` shows one state only. With `venue screen grab`: EQ IN off; one band's `IN` off; Hi and Lo as bell and as shelf; ANALOG on; HPF on and off; one number field open for typing (for spec 46); and enough different values to cover every digit in every field.

## Acceptance

- Reader test: every EQ and HPF field of `inputs.png` reads to the value on the screen (Hi `-0.6 dB`, `0.64`, `20.00 kHz`; Hi Mid `+0.2 dB`, `1.67`, `3.48 kHz`; Lo Mid `-0.6 dB`, `4.90`, `412 Hz`; Lo `-1.1 dB`, `0.81`, `782 Hz`; HPF `500 Hz`).
- Each captured switch state reads correctly.
- A field covered by something else reads as not read, not as a number.

## Status (2026-12-18)

Built, from frames captured on the console that day (`testdata/screens/3.1.1.286/eq/`). Not yet run live against the console.

- `font-field.json` (`learn-field-font.sh`), `layout.panel.eq` and `layout.panel.hpf` in the manifest, `internal/strip/eq.go` (`EQLayout.Read`, `HPFLayout.Read`).
- In this font a `4` touches whatever follows it. `text.Font.ReadTight` reads such a segment as two known glyphs set together, and gives `?` if it splits in more than one way.
- What the captures showed:
  - The bell/shelf button of Hi and Lo is **lit for bell**, dark for shelf. Lo as a shelf was captured separately (`eq/lo-shelf.png`) and reads correctly.
  - **ANALOG** changes the block: Hi and Lo lose their Q field and their bell/shelf button, the middle bands' Q is labelled `B/W` and shows another number, and a frequency changed (Lo 247 Hz → 200 Hz). Analog mode keeps its own settings. In that mode Hi/Lo Q and shelf are "not read".
  - With EQ IN off, or a band's IN off, the numbers are dimmed but still read.
  - A field open for typing is white with its text selected; it reads as "not read".
  - Limits seen: gain −18.0 to +18.0 dB, Q 0.10 to 10.00.
