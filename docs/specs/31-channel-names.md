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

## Acceptance

- Font tests against the captured name-box frames, including `Hat` from `inputs.png`.
- Dry-run test: a sweep over recorded frames returns the expected names and restores the selection.
- Test: a write queued during a sweep runs before the next sweep step.
