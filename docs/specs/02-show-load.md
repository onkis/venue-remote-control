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
