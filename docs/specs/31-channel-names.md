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

- **Font:** `assets/templates/3.1.1.286/font-name.json`, rebuilt by `learn-name-font.sh` from eleven names found in recorded screens: Vox 1, Acoustic, Ipod, Hat, Strings, Aco2, Ch 25, Subs, ipod, vox, Guitar. It knows `A C G H I S V`, `a b c d g h i n o p r s t u x` and `1 2 5`. Any other letter reads as `?`, so most real names will have gaps until more are learned. No letters touched in these names; no brackets were needed.
- **Name box:** `[12, 64, 276, 98]`, the same on the Inputs and Outputs pages (`layout.panel.name_box`).
- **Passive read:** on every frame, if exactly one strip is selected, the name box is read for that strip. To avoid giving one strip's name to the next while the panel redraws, the box must have held still for a frame and either have changed since the selection changed or 0.7 s must have passed (two strips can share a name). **The 0.7 s is a guess.**
- **Sweep** (`Live.SweepNames`): a Background hub job over the page now showing. For each present strip: run waiting writes, wait until no write has run for 2 s, select the strip, and let polls run until the passive reader has its name (2 s at most). The Hub puts the operator's selection back afterwards, as for any select. It stops if the console leaves the page.
  - It sweeps one page only: the hub never changes page in the background.
  - **When:** the first time each strip page is shown after `serve` starts (`--no-name-sweep` turns that off), and when a client sets `names.sweep` to true (the `READ NAMES` button in the drawer). Other commands (`write-test`) never sweep.
  - Progress is in status as `names_done` / `names_total`; the top bar shows "Reading names 12/46".
- **Cache:** `var/names.json`. Names from it are published at start with `from: "cache"` and shown dimmed and italic until read again.
- Names with `?` are shown as read.

### Not built

- **The rest of the font.** One capture session on the console: for each name with a `?`, save the screen and add a line to `learn-name-font.sh`.
- **Per-show cache and the sweep on show or snapshot change.** The show name on the status bar is not read yet, so the cache has one entry (key `""`) and a change of show is not noticed. Cached names from another show stay, dimmed, until a sweep replaces them.
- "Never while a finger is on a control" is approximated: the sweep waits for 2 s without writes before each strip.

### To check on the console

- The 0.7 s settle and that the name box is fully drawn when the reader believes it.
- Time for a full sweep (38 inputs + 8 FX; about 0.2 s a select was measured, plus the read).
- That the automatic sweep at start is acceptable in use: it visibly steps the console's selection through every strip.

## Tests

- Font: all twelve recorded name frames read exactly, including `Hat` from `inputs.png`.
- The selected strip's name is read with no clicks, on both pages.
- Sweep over recorded frames: names read, one select click, the selection put back, progress reported and cleared, cache written; a new run shows cached names as unconfirmed and confirms the selected one.
- A write queued during a sweep runs before the next strip.
- A sweep on a page with no strips, or with no font, fails without clicking.

## Acceptance

- Font tests against the captured name-box frames, including `Hat` from `inputs.png`.
- Dry-run test: a sweep over recorded frames returns the expected names and restores the selection.
- Test: a write queued during a sweep runs before the next sweep step.
