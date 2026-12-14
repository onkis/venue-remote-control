# 31: Channel Names

**Phase:** Crawl. **Package:** `internal/text`, `internal/mixer`.

## Goal

Scribble strips show the console's channel names.

## Today

`internal/text` reads only the Filing list font: bright text on dark rows, with some glyphs missing. The channel name box on the Inputs page uses a different, larger font and is not readable yet. The bottom band shows no names.

## Behavior

- **Learn the name-box font** with the existing `venue font learn` flow, from frames captured for this spec. Store it as `font-name.json` beside `font-list.json`. Unknown glyphs read as `?`, as today.
- **Sweep:** select each present channel in turn and read the name box. The sweep is a low-priority hub job that yields between channels and restores the selection at the end (spec 23). Its duration is whatever the spec 20 click time allows; the UI shows progress.
- **When:** on first connect, when the snapshot or show changes (status bar), and on request from the UI. Never automatically while a client has a finger on a control.
- **Cache:** names are stored per show name in `var/names.json` and shown immediately on start, marked unconfirmed until the next sweep.
- **Passive refresh:** whenever a channel happens to be selected, by the operator or the hub, its name is re-read for free.

## Status (2026-12-10): built without the console, minus the full font (Mike's decision). **Nothing here has run on the console.**

## As built

- **Font:** `assets/templates/3.1.1.286/font-name.json`, rebuilt by `learn-name-font.sh` from the eleven names found in recorded screens and the 94 name boxes captured from the console on 10 Dec 2026 (show Baseline 10.18.26; `testdata/screens/3.1.1.286/names/`, names in `labels.txt`). 57 glyphs. Still unknown, and read as `?`: capitals `N U W Y Z`, lowercase `f` (alone), `j q z`, digits `0 9`, and punctuation other than `-` and `/`. Two pairs touch and are learned as one glyph: `tx` (Mtx) and `fx`.
- **Name box:** `[12, 64, 276, 98]`, the same on the Inputs and Outputs pages (`layout.panel.name_box`).
- **Passive read:** on every frame, if exactly one strip is selected, the name box is read for that strip. To avoid giving one strip's name to the next while the panel redraws, the box must have held still for a frame and either have changed since the selection changed or 0.7 s must have passed (two strips can share a name). **The 0.7 s is a guess.**
- **Sweep** (`Live.SweepNames`): a Background hub job over the page now showing. For each present strip: run waiting writes, wait until no write has run for 2 s, select the strip, and let polls run until the passive reader has its name (2 s at most). The Hub puts the operator's selection back afterwards, as for any select. It stops if the console leaves the page.
  - It sweeps one page only: the hub never changes page in the background.
  - **When:** the first time each strip page is shown after `serve` starts (`--no-name-sweep` turns that off), and when a client sets `names.sweep` to true (the `READ NAMES` button in the drawer). Other commands (`write-test`) never sweep.
  - Progress is in status as `names_done` / `names_total`; the top bar shows "Reading names 12/46".
- **Cache:** `var/names.json`. Names from it are published at start with `from: "cache"` and shown dimmed and italic until read again.
- Names with `?` are shown as read.
- **`I` and `l` are the same shape** in this font. The reader guesses from the neighbours: capital when alone, before a capital, after a capital at the end of a word (`Bass DI`), or at the start of a word before a lowercase consonant (`Ipod`); otherwise lowercase (`Click`, `Signal`, `last`). A name like `Al` will read `AI`.
- **Capture:** `venue names capture --page inputs|outputs --dir DIR` shows the page, sweeps it, saves each name box as `DIR/<strip>.png` and prints the names and the time taken. To teach new letters, copy the pictures of names that read with `?` into `testdata/.../names/`, add them to `labels.txt` and run `learn-name-font.sh`.

### Not built

- **Per-show cache and the sweep on show or snapshot change.** The show name on the status bar is not read yet, so the cache has one entry (key `""`) and a change of show is not noticed. Cached names from another show stay, dimmed, until a sweep replaces them.
- "Never while a finger is on a control" is approximated: the sweep waits for 2 s without writes before each strip.

### Console results (10 Dec 2026)

- Both pages swept with the finished font: all 46 input names and all 48 output names read exactly, no `?`.
- **Sweep time:** Inputs (38 channels + 8 FX) 28–38 s over three runs; Outputs (48 strips) 21 s. About 0.3–0.7 s a strip.
- The operator's selection (channel 20) was put back after each sweep.
- **Bug found and fixed:** a sweep started just after a page change read the strip band while it was still being drawn and missed strips (33 of 46 once, none once). The sweep now waits for the whole band, as the frame reader does.

### Still to check on the console

- The 0.7 s settle. No two neighbouring strips of this show share a name, so the wait was not exercised.
- That the automatic sweep at start is acceptable in use: it steps the console's selection through every strip for 20–40 s a page.
- The letters not yet learned, as shows that use them turn up.

## Tests

- Font: all twelve recorded name frames and all 94 captured name boxes read exactly.
- The selected strip's name is read with no clicks, on both pages.
- Sweep over recorded frames: names read, one select click, the selection put back, progress reported and cleared, cache written; a new run shows cached names as unconfirmed and confirms the selected one.
- A write queued during a sweep runs before the next strip.
- A sweep on a page with no strips, or with no font, fails without clicking.

## Acceptance

- Font tests against the captured name-box frames, including `Hat` from `inputs.png`.
- Dry-run test: a sweep over recorded frames returns the expected names and restores the selection.
- Test: a write queued during a sweep runs before the next sweep step.
