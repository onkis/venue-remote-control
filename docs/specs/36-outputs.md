# 36: Outputs

**Phase:** Run. **Package:** `internal/mixer`, `internal/web`.

## Goal

Control the main L-R, aux masters, groups and VCAs. Outputs are normal mixer controls with no guard (Mike's decision, 2026-12-09).

## Constraint

Outputs live on the console's Outputs page. The input meters and faders in the bottom band of the Inputs page are not visible there (to be confirmed with `outputs.png` from spec 20). Whichever page is showing, the other page's live read-back stops.

## Behavior

- **Page switching:** opening an output bank in the UI switches the console to Outputs; returning to inputs switches back. The top bar shows which page the console is on, and the hidden page's values are marked stale. The hub never switches pages in the background.
- **Parser:** an Outputs-page strip parser in the style of spec 24, with geometry in the manifest, for meters, faders and mutes.
- **Writes:** the rules of spec 30 (read first, set not toggle, operator wins).
- **Main fader on the pinned strip:** shown from the last known value. Moving it while on Inputs switches page, writes, and switches back when idle; the UI warns the first time.
- **Layers:** `AUX`, `GROUPS`, `VCA` bank buttons in the drawer.

## Acceptance

- Parser tests against `outputs.png` and further frames captured for this spec.
- Dry-run test: a main fader set from the Inputs page switches, writes, verifies and returns.
- On the console with Mike, outside a service: move an unused aux master and a VCA.
