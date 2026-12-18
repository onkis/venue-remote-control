# 42: Selected Channel

**Phase:** Run. **Package:** `internal/mixer`, `internal/web`.

## Goal

The browser knows which channel is selected on the console and can select another. This is the base of the CHANNEL view (specs 43–46).

## Decision (Mike, 2026-12-18): follow the console

There is one selected channel: the console's. The CHANNEL view shows whatever is selected, whoever selected it (the operator, this browser, or another one).

## Behavior

- **Control `console.selected`:** the selected strip's id, such as `in.6`, or `""` when no strip of the page on screen is marked. It is read from the band's blue marker on every frame.
- **Setting it** selects that strip on the console: its page is shown if needed, then the strip is clicked. The FOH screen and the surface's selected channel follow.
- **The hub does not put this selection back.** A selection made for a write or a sweep is borrowed and returned once the queue has been quiet (spec 23). One made through `console.selected` is chosen: `Turn.Keep` makes the hub treat it as it treats the operator's own choice.
- A set for the strip already selected sends nothing.
- **Demo:** holds a selection (channel 1 at the start) and changes it at once.
- **Browser:**
  - Tapping a strip's scribble in MIX sets `console.selected` to that strip and opens CHANNEL. Input channels only for now; other strips' scribbles do nothing.
  - A `CHANNEL` tab opens the view on the current selection.
  - The view shows the strip's number and name and the strip itself (fader, mute, solo, pan, meter), which work as in MIX. The strip is MIX's own code: a second `MixView` limited to the one strip (`only`), not a copy.
  - If no input channel is selected, the view says so.
- **Known and accepted:** anything that borrows the selection (a names sweep, a send level set from another browser) makes the view follow for a moment, then return.

## Status (2026-12-18): built; tested on recorded screens and in the demo. Not yet run on the console.

- Server: `console.selected` in `Live` and `Demo`, `Turn.Keep` in the hub. No mark (or two) is published as no selection only after three frames running, since the console clears the old mark and draws the new one in pieces.
- Browser, driven in headless Chrome against `--demo`: tapping channel 5's scribble opened CHANNEL on `05 Tom 2` with that one strip.
- Opening CHANNEL on the real console asks for the Inputs page, as AUX SENDS does.
- With `--read-only` the tap does not select; the view still opens and follows the console.

## Acceptance

- Hub test: a `console.selected` set selects the strip and the hub does not put the old selection back; a borrowed select still is.
- Live test on recorded frames: `console.selected` reports the marked strip of `inputs.png` (channel 6).
- `--demo`: tap a scribble, CHANNEL opens on that channel; a second browser's CHANNEL view follows.
- On the console with Mike: selection follows both ways and is not put back.
