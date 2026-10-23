# 02: Show File Load

**Phase:** Walk. **Package:** `internal/console`.

## Goal

`venue show load "<name>"` loads a named show file. This is how the baseline gets loaded.

## Behavior

1. Go to the Filing page and open the Load tab.
2. Find the show by its name in the list. If the list needs scrolling, scroll until the name is visible.
3. Load the show and confirm any dialogs that appear.
4. Wait until loading is complete. Then check that the loaded show name matches the requested name, using the Show File Information area or the status display.

## Errors

- The show is not found: list the visible shows and exit with an error.
- An unexpected dialog appears: take a screenshot, stop, and exit with an error. Do not guess.

## Acceptance

- The step sequence passes in dry-run against the recorded screenshots.
- A live test on a non-service day loads `Baseline` and verifies it.

## Notes from spike 00

- Shows live in folders. Baselines are dated shows in the `Baseline` folder (`Baseline 10.18.26`, and so on). The command takes a folder and a show, for example `venue show load Baseline "Baseline 10.18.26"`. A `--latest` flag picks the newest show by date in the name.
- The Filing page opens on the tab used last (Save or Load). Always click the **LOAD** tab first.

## Open

- Does the console need Config mode for this? Check in spec 00 and record the answer here.

## Status (2026-10-22): done, verified on the console

**What LOAD does** (recorded while Mike pressed it; fixtures `load-before.png`, `load-busy.png`, `load-after.png`, `load-status-ok.png`):

- **No dialog.** VENUE also does not warn about unsaved changes, so anything not saved is lost.
- The status bar's TIME box shows **STATUS: BUSY** for a few seconds, then **STATUS: OK** for a while, then the clock again.
- The show line under INFO (`Show: Baseline\Baseline 10.18.26`) gets the new load time.
- The current snapshot changes to the one stored in the show.

**Built (test-first):**

- `Console.LoadShow(folder, show)`. Its steps:
  1. Refuse if the console is busy.
  2. Open Filing > Load, then select the folder and the show.
  3. Press LOAD.
  4. Wait until the console is not busy, and either BUSY was seen or the show line changed. Each sign alone can be missed: a fast load can finish between checks, and a reload in the same minute leaves the time unchanged.
- **Swallowed clicks.** The console sometimes ignores a remote click, here while Mike touched a fader. Tab and row clicks go through `screen.ClickAndWait`: click, wait up to 2 s for the expected change, and try again, up to 3 times. LOAD is pressed a second time only if neither BUSY nor a new load time appeared.
- CLI: `venue show load FOLDER (SHOW | --latest)`, plus `show list`, `show latest` and `show select`.

**Verified on the console (2026-10-22):**

- `venue screen grab` passes the profile check. This was the live smoke test left over from spec 01.
- `show list` and `show latest` match the screen. `show latest` picks `Baseline 10.18.26`.
- `venue show load Baseline --latest` loaded Baseline 10.18.26 in 3.1 s, and the show line showed the new load time (9:40 PM).
- 3 of 3 `show list` runs starting from Inputs (confirmed by screenshot) clicked Filing once each and read the lists.

**Not done:**

- The font capture for missing characters (spec 01b). Until it is done, shows with `3 4 7 9` in the name can't be selected.
- Reading the show line to confirm *which* show loaded. It uses dark text on a light background, which the font reader does not handle yet.
