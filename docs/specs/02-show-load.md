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

## Open

- Does the console need Config mode for this? Check in spec 00 and record the answer here.
