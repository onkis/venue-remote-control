# 39: Recall the Next and Previous Snapshot

**Phase:** Crawl. **Package:** `internal/mixer`, `internal/web`, `internal/strip`.

## Goal

PREV and NEXT buttons in the browser that recall the snapshot before or after the last recalled one, and a display of which snapshot that is. This is a slice of spec 33, which keeps the snapshot list and recall by name.

## What the manual gives (ch. 21, pp. 177–184)

- The **(–)** and **(+)** buttons above the Snapshots list are Recall Previous and Recall Next. One click targets and recalls, counted from the last recalled snapshot. They mirror the Previous and Next switches on the surface.
- Keyboard shortcuts, only while the Snapshots page is shown: Up/Down target the previous/next snapshot, Home/End the first/last, Page Up/Down the top/bottom of the page, Ctrl+R recalls the target, Ctrl+S stores, Ctrl+U undoes, Ctrl+N makes a new one, Ctrl+A selects all. Typing a number or a name targets a snapshot.
- No key recalls next or previous in one step, and no key is documented for showing the Snapshots page.
- The Events list has Recall Next Snapshot and Recall Previous Snapshot actions, but its triggers are surface switches, footswitches and GPI, not keys.

## Behavior

- Control `snapshot.step` takes `"next"` or `"prev"`. A read-only server refuses it.
- The write shows the Snapshots page with F4 (its tab if the key does nothing), makes sure the MAIN sub-tab is showing (clicking it if RECALL SAFE is), and clicks (+) or (–) once with a 20 ms hold.
- It then watches the status bar's last-recalled row (x 512–860, y 745–766) for up to 2 s. A change means the recall happened.
- **One click only, never a retry.** A second click after a slow recall would step twice. If the row does not change, the write fails with "no next snapshot" or "no previous snapshot". That covers both ends of the list and a click the console ignored; the two cannot be told apart.
- The console goes straight back to the page it was on (`Turn.Visit`; see Speed below). If it was already on the Snapshots page it stays.
- Each step is logged as a `write` entry in `var/actions.jsonl`, with a screenshot if it failed.
- Control `snapshot.current` (read-only) names the last recalled snapshot. From the console it is a **picture**: a PNG data URL of the status bar's row, read on every page and published when its pixels change. The demo's value is plain text. The browser shows either.
- The name is in the browser's top bar. PREV and NEXT are in the left drawer, under the console page switch (moved there 2026-12-16, Mike). **One tap recalls.** Both buttons are disabled until the console answers.
- The demo has eight pretend snapshots; stepping changes only the name.

## Speed (2026-12-16)

The first build, used from the browser, was "way too slow" (Mike). The action log showed about 0.9 s between the tab click and the (+) click, and 45 ms for the recall itself. The write was reading the whole new Snapshots page, about 3 MB of pixels, before clicking.

Now the write asks the console only for three small regions: the tab strip (to see the page change), the MAIN sub-tab, and the status bar's row. The whole page is read afterwards by the background poll.

**Page by key (2026-12-16, Mike):** the page is shown with **F4**, not a tab click, which drops the 150 ms hold and leaves the pointer alone. The key is not in the manual. `venue snapshot-test --probe-keys` pressed F3 to F7 once each on the console: F3 Filing, F4 Snapshots, F5 Patchbay, F6 Plug-Ins, F7 Options. `ScreenConsole.ShowPage` now presses a page's key (F1, F2 or F4) once and falls back to the tab if the page does not show within 0.7 s. It never presses twice: a second F4 may switch to RECALL SAFE, as the surface's Snapshots switch does (not checked). The Hub's return to Inputs or Outputs uses F1 or F2 the same way.

**Timed from the browser (2026-12-16, `serve --timing`, F4 build, five taps):** the server took 208 to 235 ms a step: `page` 28–88, `click` 106–166, `recalled` 1–40. One tap waited 279 ms in the queue behind a whole-page read.

**But it still felt like 2 to 4 s (Mike).** The recall was quick; the confirmation was late:

- The name picture was published only after the background poll had read the whole Snapshots page, about a second.
- The console then sat on the Snapshots page for 2 s with "Meters paused" showing, and read the whole Inputs page on the way back.

**Changes for that (2026-12-16):**

- The step publishes the name itself, as soon as the status bar's row has changed and been looked at once more.
- **The console goes straight back** (Mike's decision, replacing "after 2 s of quiet"). `Turn.Visit` shows the page, runs the step and shows the old page again, watching only the tabs both ways, and leaves the Hub's memory of the operator's place untouched. The status never reports the Snapshots page, so no "Meters paused" banner. If the console was already on the Snapshots page it stays there.
- The MAIN sub-tab is not waited for once it has been seen showing; the sub-tab can only change while the page is on screen, where it is seen. The first step after a start still waits (up to 0.3 s).
- The row "before the click" comes from the mirror, not a fresh request.
- `--timing` steps are now `page`, `main`, `click`, `recalled`, `name`, `back`.

What going straight back costs: the FOH screen changes page twice a tap, and after each tap the background poll reads the whole Inputs page once (up to about 1 s), which a tap made in that time waits for. Several quick taps are slower each than they would be staying on the Snapshots page.

Not yet timed on the console with these changes.

## Hub fix

`putBack` used to wait for a readable selection before restoring. On a page with no strips the selection is never readable, so the Hub would never have left the Snapshots page. It now waits only when it is already on the page it is restoring.

## Timings (2026-12-16, on the console, `venue snapshot-test`, 5 runs each)

From the Inputs page. "Page" is from the end of the tab click (which itself holds 150 ms) to the Snapshots tab lighting.

| Method | Page p50 / max | Recall p50 / max | Total p50 / max |
|---|---|---|---|
| A: click (+) | 129 / 766 ms | 60 / 783 ms | 188 / 1550 ms |
| B: Down, then Ctrl+R | 108 / 288 ms | 83 / 100 ms | 207 / 325 ms |

With the page already showing, (–) took 57 ms p50.

- **A is used.** It is the faster at the median, it is one action, and it counts from the last recalled snapshot.
- **B's numbers are doubtful.** The test took "the last-recalled row changed" as proof of a recall, but that row also changes colour (yellow to green) when the target moves away from it. A screenshot after a B "recall" shows target `004 Key D` over recalled `003 Key C`: the row had changed colour and no recall had shown yet. So B's time may be the target move only, and Ctrl+R was not shown to work.
- Run 3 of A took 1.5 s. One slow run in five is why the wait is 2 s and why there is no second click.

## Why the name is a picture

The plan was to learn the status bar's font. Two things stopped it:

- The last-recalled row turns **italic** as soon as the mix is edited after a recall, and italic letters overlap, so the reader cannot split them (`012 Key A` gave 5 segments for 7 letters).
- The screenshots hold too few different letters and digits to learn from, and getting more means recalling every snapshot.

The picture needs no font and is exact, including the italic and the green or yellow colour. What it costs: the name is not text, so it cannot be searched or read aloud. Text names can come with spec 33's list.

## Decisions (Mike, 2026-12-16)

- Measure both methods on the console before choosing.
- One tap recalls; no arming tap.
- Show the current snapshot in this spec.
- Go back to the operator's page afterwards: at once, not after 2 s.

## Status (2026-12-16): built, tested on recorded screens and in the demo. Not yet used on the console from the browser.

- Dry-run tests on `inputs.png`, `snapshots-003.png`, `snapshots-004.png`: NEXT presses F4, clicks (+) at (114, 128), then presses F1, and the name has changed when the step returns; PREV clicks (–) at (63, 128); a status bar that never changes gives one click and "no next snapshot"; the picture changes with the recall.
- Hub test: the page is restored from a page with no readable selection.
- WebSocket test against the demo: the ack, the new name, a bad value refused, read-only refused.

## To check on the console (Mike present, outside a service)

- NEXT and PREV from the browser recall the right snapshot, and the console is back on its page at once.
- The picture of the name is readable in the top bar on the iPad and the phone.
- With the Snapshots page left on RECALL SAFE: the write clicks MAIN first. The check is one pixel, (14, 81), measured only with MAIN showing; there is no RECALL SAFE screenshot yet.
- NEXT on the last snapshot and PREV on the first: the refusal message, and nothing else changes.
- What a step does while the console is in Preview mode or with snapshots disabled. Neither is detected.
