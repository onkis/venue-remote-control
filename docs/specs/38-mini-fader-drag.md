# 38: Drag the Small Fader

**Phase:** Crawl (an experiment). **Package:** `internal/mixer`, `internal/strip`.

## Goal

See how much latency is saved by dragging a strip's own small fader in the band, which needs no channel select, instead of selecting the channel and dragging its large panel fader (spec 30).

## Why

- A select costs about 0.25 s (spike 20) and is paid whenever the fader being moved is not the selected strip: the first move of a fader, every hop to another fader, and two fingers on two faders, which take turns.
- A select also changes the channel the operator sees selected on the console.

## Cost

- The small fader has 61 px of travel: about 0.75 dB per pixel from +12 to -20 dB, coarser below. The large fader gives about 0.23 dB per pixel.

## Behavior

- `serve --mini-faders` and `write-test --mini-faders`. On by default since 2026-12-16, as is `--hold-faders`; `--mini-faders=false` goes back to the large fader. Ignored with `--type-faders`. Works with and without `--hold-faders`.
- A fader write reads the strip from the band, presses 11 rows into the small cap (its middle) in the strip's centre column, moves to the row for the value, and releases (or keeps the button down with `--hold-faders`). Then the band is watched until the cap is within a pixel of the target row. Three tries.
- No select, and no look at the panel or its value box.
- Unchanged from spec 30: a touched fader is refused; the operator's move wins; a value on the pixel the cap is already on sends nothing; off is a drag 6 px past the bottom row (667); the 0.4 s idle release of a held fader.
- `write-test --also in.26` adds a run that sets the two faders in turn, the case where the large fader pays for a select on every set.

## Status (2026-12-16): built, tested on recorded screens, used on the console by Mike. On by default.

- **First console use (2026-12-16, without `--hold-faders`):** writes were sometimes refused as "someone is holding this fader" with nobody at the console. The new `held` log entries showed the touched mark was this program's own, 18–34 ms after its drag. A plain drag now starts the own-release allowance, and the allowance is 200 ms (was 1 s).
- Dry-run tests: channel 28 from -2.9 to -10 dB is one drag from (452, 635) to (452, 646) and no click; a drag on unselected channel 27 sends only drags; a touched fader is refused; off drags to row 684; held, each further value is one move and Close releases the button.

## To check on the console (Mike present, spare channels)

- The press point in the middle of the small cap grabs it every time.
- The selected channel on the console does not change.
- The touched tint after this program's release does not outlast the allowance (200 ms since 16 Dec 2026, was 1 s; seen lasting 18–34 ms). A refusal is logged as a `held` entry in `var/actions.jsonl` with what was seen.
- How the 0.75 dB steps feel under a finger.

| Run | Large fader | Small fader (`--mini-faders`) |
|---|---|---|
| `write-test --channel 25 --hold-faders`, fader p50 / p90 / max | | |
| `write-test --channel 25 --also in.26 --hold-faders`, hop p50 / p90 / max | | |
| `write-test --channel 25 --also in.26`, hop p50 / p90 / max | | |
| `serve --timing --hold-faders`, two faders at once: server ms per set | | |

**Default on (Mike's decision, 2026-12-16):** after using it on the console ("feels much better"), with `--hold-faders` also made the default. The table above was not filled in first; the timed runs are still worth recording. Pass `=false` to either flag for the "large fader" column.
