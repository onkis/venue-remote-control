# 30: Console Writes

**Phase:** Crawl. **Package:** `internal/mixer`.

## Goal

A `set` from the browser changes the real console: fader, mute, solo and pan for inputs and FX returns. Completes V1.

## Behavior

- **Mute and solo are set, not toggled.** The hub reads the cell first. If it already matches, it does nothing. Otherwise it clicks once and reads again. A click that had no effect is retried; a click is never retried without a fresh read, so a swallowed click cannot turn into a double toggle.
- **Fader** (methods measured in spike 20):
  - *Select and type* for a single exact set: select the channel (about 0.25 s), click the fader box at (76, 429), type the number, Enter (about 0.3 s). Check the result against the cap row.
  - *Drag the large panel fader* while a finger is moving a fader in the browser: one press, a stream of moves, one release. About 0.23 dB per pixel above 0 dB.
  - The mini fader is not dragged; it is too coarse.
  - **Only a validated number is ever typed.** Unparseable text sets the fader to 0 dB. -INF is typed as `-150`.
  - The result reports the value actually reached.
- **Pan:** select the channel and type, as for the fader box.
- **Held faders (spike 20, section 8):** a remote value typed into a fader the operator is holding is applied for about half a second before the surface takes it back, which is audible. If the band shows the fader as touched, the hub does not write to it. Confirming the touch highlight is the first task of this spec.
- **Operator wins:** if a read shows the control moved since the command was queued and not by this hub, the command is dropped and the client gets the console's value.
- **Failure:** after three failed attempts the command returns an error, a screenshot goes in the action log, and the hub keeps running.
- Each write is one line in the action log with the control id, the requested value and the reached value.

## Status (2026-12-09): built, tested on recorded screens, and the console run passed on channel 25. Pan and the fader drag are not built.

## As built

- **Code:** `internal/mixer/write.go`. `Live.Set` now changes mute, solo and fader for inputs and FX returns.
- **Mute and solo:** as specified. Read; if it matches, no click; otherwise one click at the cell, move the pointer off the band (the console tints the cell under the pointer), and poll up to 0.7 s for the change. Each retry starts with a fresh read. Three clicks at most.
- **Fader: select and type only.** Select the channel, rest the pointer on the box at (76, 429) for 0.4 s, click it, wait to see the box open, check the channel is still selected, type, Enter, then poll up to 1.2 s for the band's fader to land within a pixel of the value.
  - **Nothing is typed unless the box is seen open** (its border turns white; frames in `testdata`). If the box does not open, the write fails having sent only clicks on the box.
  - **The box ignores a click unless the pointer has rested on it first** (found in the console run). After 350 ms of rest, 21 of 21 clicks opened it; after 250 ms about a third did; with no rest the first click failed every time and the retry worked. The code rests 400 ms.
  - A box found open, or left open by a failed try, is closed with Escape.
  - Typed text is always a number with one decimal, or `-150` for off.
- **Exact values:** the band shows a fader only to the pixel. A typed value that the band confirms is kept as typed (no `≈`) for as long as the cap stays within a pixel of it. Asking again for the same value sends nothing.
- **Held fader:** if the band shows the fader touched, the write is refused with "someone is holding this fader on the console". Nothing is sent. Tested on the spike's recorded frame of a held fader.
- **Operator wins (faders):** on the first read, if the fader is neither where the client last saw it nor where this program last put it, the command is dropped and the console's value is published. Mute and solo need no such rule: they are set to a state, not toggled.
- **Failure:** the error goes to the client; the action log gets the write line with a screenshot. A held fader or an operator's move is logged without a screenshot.
- **Action log:** `serve` now writes `var/actions.jsonl`: one `write` line per change with `target`, `requested`, `reached`.
- **Protocol:** `hello` gains `writable` (the strip groups that can be changed: `in`, `fx` on the console; absent in the demo, meaning all). The UI greys the strips it cannot change.
- **`serve --read-only`** changes nothing on the console except the page it shows. The server refuses the sets itself.

### Output strips (added 2026-12-09, after Mike found them dead in the UI)

- Auxes, PQs, matrixes, groups and VCAs are written the same way on the Outputs page: same cells in the band, and the selected strip's panel has the same fader box in the same place (seen in `outputs.png`). `venue write-test --strip vca.1` runs the same 50 + 50 test on an output strip.
- **Console run, 2026-12-09, VCA 1, Mike present:** mute 50/50 (p50 203 ms, p90 226 ms, max 258 ms); fader 50/50 (p50 690 ms, p90 724 ms, max 741 ms); one box click per fader write. Put back to unmuted at -5 dB.
- A write to a strip on the other page switches the console to that page first.
- **UI:** the `MIX` view now shows only the strips of the page the console is on (inputs and FX, or auxes, groups and VCAs), and switches with the `INPUTS` / `OUTPUTS` buttons. The console reads one page at a time, so the other page's strips would be out of date.

### Faders are dragged, not typed (Mike's decision, 2026-12-09)

Mike chose lower latency over exactness. A fader write now drags the selected strip's large panel fader; typing is kept behind `serve --type-faders`.

- **How:** select the strip, find the cap's top row on the large fader (column x = 76: a near-white row under a black one), press 17 rows into the cap, move to the target row, release, then poll until the cap shows at the target row. If it lands elsewhere the next try drags from where it is. Three tries.
- **Precision:** one pixel of the large fader: about 0.23 dB from +12 to 0, 0.2 dB to -20, 0.5 dB to -30, then 1–3 dB per pixel down to -90. Off is a drag past the bottom of the travel (cap row 380, measured).
- **Values:** state holds the requested value, marked approximate (`≈` in the UI), for as long as the band's small fader stays within a pixel of it.
- A request for a value on the pixel the fader is already on sends nothing.
- Held-fader refusal and operator-wins are unchanged.
- **Console run, input channel 25, Mike's go-ahead:** fader 50/50, p50 273 ms, p90 296 ms, max 339 ms, one drag per write (51 drags for 51 writes). Mute as before (p50 198 ms). Typing took 687 ms.
- **Console run, VCA 1 (Outputs page), Mike's go-ahead:** fader 50/50, p50 269 ms, p90 296 ms, max 314 ms, one drag per write; mute 50/50, p50 205 ms. Put back to unmuted at -5 dB. The fader's bottom row on the Outputs page was not exercised (no write to off).
- **After Mike's first real use (2026-12-09, `serve --timing`):** the log showed three things, now fixed.
  - Some writes took 2.5 s and failed: the cap had stopped one pixel short of the target row (243 for -4.4 dB, on two different VCAs), and one-pixel drags towards it did nothing, three times over. A landing within one pixel of the target now counts.
  - A failed write left state out of step with the console, so the next request was dropped as "moved on the console". State now takes the fader's real position when a write fails.
  - About 45 ms a write went on waiting for screen frames that were not needed (a select of a strip already selected, then another frame). Skipped when the frame just read shows the strip selected.
  - The drag itself is now press, one move, release with 10 ms between events (was four events 20 ms apart).
  - Channel 25, 30 sets: p50 176 ms with 20 ms between events, 139 ms with 8 ms; no failures, one drag per write. Before these changes: 273 ms.
- `serve --timing` logs every browser set: wait in the browser, queue and run time on the server, and the stages of the write.
- **Browser send interval:** 40 ms, down from 100 ms. In Mike's second timed run the wait in the browser was a third of the 232 ms from finger to console.

### Holding the button down (`serve --hold-faders`; built 2026-12-09; on by default since 2026-12-16)

The first value for a fader is written as above, but the mouse button stays down. Each further value for that fader is then a single pointer move: no read, no verify. In the timed run a write was read 37 ms + drag 44 ms + verify 45 ms; a held move should be a few ms.

- **The button is released** (where the pointer is, then the pointer is parked):
  - when no value has come for that fader for 0.4 s;
  - before any other control is written or the page is changed;
  - on `Close` (so on Ctrl-C);
  - if the first press-and-move does not show the fader at the target.
- If the connection is replaced while held, the grip is forgotten; nothing is sent to the new connection.
- A held fader's values are not read back until it is let go. Then the band is read as usual.
- The band marks a fader held by the mouse as touched. A touched mark within 200 ms of this program's own release is not taken for the operator (was 1 s until 16 Dec 2026; see spec 38).
- **On by default since 2026-12-16** (Mike's decision: he has run it on the console and it works; `--hold-faders=false` turns it off). It was off by default until these were checked on the console; which of them Mike checked is not recorded here: that a cap held by the mouse is still found on screen (if not, the band's small fader is used), that moves with the button down follow as single drags do, how long the touched mark lasts after release, and what the console does if the connection drops with the button down. If the server is killed outright (not Ctrl-C) the button is not released by us.
- While held, the operator cannot move that fader on the console's screen, and a physical move of it fights the mouse.

### Not built

- **Pan.** The pan box's place and what it accepts were not measured in spike 20, and text the console cannot parse resets a control. It needs a short look at the console first. The real console publishes no pan control, so the UI shows none.
- **The main fader:** it is not in a band and is not read yet (spec 36).

### Known gaps

- Selecting a channel to type a fader value changes what the operator sees on the console's panel. The hub puts the earlier selection back once writes have been quiet, unless the operator selects something else first.

## Console run

`venue write-test --channel N` does the acceptance run: 50 mute sets (each a real change) and 50 fader sets between -20 and -30 dB on input channel N, prints how many reached the requested state and the p50, p90 and max time, then puts the mute and fader back (the fader to within about 0.7 dB, since its starting value is read from the band).

Results, 2026-12-09, input channel 25, Mike present:

| | Reached the requested state | p50 | p90 | max |
|---|---|---|---|---|
| Mute | 50/50 | 176 ms | 219 ms | 248 ms |
| Fader | 50/50 | 687 ms | 716 ms | 744 ms |

Every fader write opened the box with its first click (51 clicks for 51 writes). The channel was put back to muted and off. Of the fader's 0.69 s, 0.4 s is the rest on the box.

## Acceptance

- Dry-run tests with recorded frames: set mute on a muted channel sends no click; a swallowed click is detected and retried once; a fader set picks drag or type by resolution.
- Test: operator-wins drops a stale command.
- On the console, with Mike present: 50 mute sets and 50 fader sets on a spare channel, all reaching the requested state, with the measured time per write added to this spec.
