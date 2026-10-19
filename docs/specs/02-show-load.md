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

## Status (2026-10-18): partly built, offline

Built and tested against the reference screenshots (dry runs):

- `Console.OpenFilingLoad`: works from any page (Filing tab, then the LOAD sub-tab) and from the Save sub-tab, and does nothing when Load is already open.
- `Console.Folders` / `Shows`: read the lists with the font from spec 01b.
- `Console.SelectFolder` / `SelectShow`: click the row by exact name, then wait for its green highlight. They do nothing if the row is already selected. If the name is missing, they fail without clicking and list what is there.
- `LatestDated`: the newest `<prefix> M.D.YY` show. A tie on the newest date is an error, not a guess.
- CLI commands. **None of them loads a show**:
  - `venue show list [--folder F]`
  - `venue show latest [--folder Baseline]`
  - `venue show select FOLDER (SHOW | --latest)`

**Not built:** pressing **LOAD**. What the console shows after the press (a confirmation dialog, a "save changes?" prompt, progress) is unknown, so the wait-and-check step can't be written yet.

## Next console session (on 192.168.111.x, outside services)

1. `bin/venue screen grab -o test.png`: the live smoke test left over from spec 01.
2. `bin/venue show list` then `bin/venue show latest`. Check the output against the screen.
3. **Font capture (read-only):** for each folder, `bin/venue show list --folder "<name>"` and `bin/venue screen grab -o testdata/screens/3.1.1.286/filing-<name>.png`. Then add the rows to `learn-font.sh` to cover the missing characters.
4. **LOAD discovery (needs Mike's go-ahead; it really loads a show):** select a harmless show (for example a copy of the current baseline). Press LOAD by hand while I grab screenshots of each step, then build the press-and-verify step from them.
