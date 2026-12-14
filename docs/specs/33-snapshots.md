# 33: Snapshots

**Phase:** Crawl. **Package:** `internal/mixer`, `internal/web`.

## Goal

See the current snapshot, list the show's snapshots, and recall one.

## Behavior

- **Current snapshot:** read from the status bar on every poll (it is visible on every page). This needs the status-bar text learned as a font (it is not the list font).
- **List:** read from the Snapshots page on request, using the list reader. Opening that page changes the FOH screen, so the list is fetched only when the user opens the view, then cached until the show changes.
- **Recall:** select the snapshot in the list and press Recall, then confirm the status bar shows it. The UI asks for a second tap before recalling, because a recall changes the whole mix at once.
- After a recall the hub re-reads all state.
- **Optional, not built here:** recall by MIDI program change through a USB-MIDI interface on the FOH Mac, which would not touch the screen. Noted for a later spec if screen recall proves too disruptive.

## Acceptance

- Reader tests against `snapshots.png` from spec 20 and the status bar in `inputs.png` (`012 Key A`).
- Dry-run test: recall clicks the right row and waits for the status bar.
- On the console with Mike: recall a test snapshot and return.
