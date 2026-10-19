# 01b: Text Reader

**Phase:** Walk. **Package:** `internal/text`. Added after spec 01 because specs 02, 03, 04, 06 and 16 must read names on screen. Mike chose a console-font reader over OCR (2026-10-18), to keep one portable, pure-Go binary.

## Goal

Read the names in VENUE's on-screen lists (show folders, shows, channel presets) and find a given name's row, so the driver can click it.

## Findings that shape the design

These come from the 3.1.1.286 screenshots:

- List text is a proportional Windows font drawn with ClearType, in rows that are 20 px apart.
- Text is bright. The backgrounds are dark (normal row) or green (selected row).
- **A fixed luminance threshold makes letters about 1 px fatter on green rows** (ClearType tints edges by background), which merged "as" in a selected "Baseline". **Fix:** a per-row cutoff halfway between the row's median luminance (background) and its brightest pixel. With it, green and black rows split into the same glyph widths. Rows with contrast under 60 are empty.
- Some pairs still touch on every background: "rt", "ow", "ff", "rv".
- Small pixel differences remain between backgrounds, so matching still tolerates them.
- **The gap after "1" inside a number (4 px) is as wide as some word spaces**, so a fixed space width fails ("Baseline 1 0.16.26").
- The selected row has a bright 1 px left border, so text areas start 2 px inside the row.

## Design

1. **Mask:** threshold the row's pixels to text or not text.
2. **Segments:** split the mask at empty columns.
3. **Font:** a library of glyphs. Each glyph is a segment bitmap (full row height, so descenders count) with its text, which can be one character or a touching pair such as `rt`. A character may have more than one variant.
4. **Spaces:** each glyph records its **trail**, the widest gap seen after it inside a word. A gap is a space when it is at least the previous glyph's trail + 2 (default trail 2, so usually 4 px; 6 px after "1").
5. **Classify:** for each segment, choose the glyph of similar width (±1 px, offsets −1..+1) with the fewest differing pixels. Accept it only if the difference is at most 15% of the larger ink count. Otherwise the character is `?`.
6. **Learn:** from a row with known text. Letters that touch on screen are written in **[brackets]**: `Andy O[rt]iz Setup`. Each bracket group or single letter must match one segment, or Learn fails and reports the segment widths. Identical bitmaps are stored once.
7. **Lists:** `ReadRows(img, listArea, rowHeight)` returns the text of each row. Empty rows are skipped at the end.
8. **Storage:** each version's font is embedded as `assets/templates/<version>/font-list.json` (bitmaps as `#`/`.` rows, so diffs are readable). It is rebuilt by `assets/templates/<version>/learn-font.sh` from the reference screenshots.

## Character coverage (2026-10-18)

The font has 55 glyphs learned from 23 rows.

- **Covered:** `' . 0 1 2 5 6 8 A B D E G H J K M N O S Y _` and every lowercase letter except `f` and `q` (`f` exists only as the pair `ff`).
- **Missing:** `C F I L P Q R T U V W X Z f q 3 4 7 9 - ( ) &`.

**Next capture (read-only):** on Filing > Load, click each show folder (Services, Nate Stuff, Stephen's Mixes, ...). Selecting a folder only changes the show list and loads nothing. Grab the screen for each folder and add the rows to `learn-font.sh`. The preset window's other folders can be covered the same way, by clicking the Folder selector and **never** a preset name.

Names with unknown characters read as `?`. Callers that look for a name must fail clearly instead of guessing.

## Acceptance

- Unit tests read every list row in the reference screenshots back to its known text. They also cover tolerance (a letter from a black row read on a green row) and rejection (an unknown shape reads as `?`).
- `venue font learn` adds glyphs from a screenshot row. `venue font read` prints the rows of a list area.

**Status:** done. Mutation checks confirmed that the trail rule and the tolerance are each needed by a test.
