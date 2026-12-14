# 36: Outputs

**Phase:** Run. **Package:** `internal/mixer`, `internal/web`.

## Goal

Control the main L-R, aux masters, groups and VCAs. Outputs are normal mixer controls with no guard (Mike's decision, 2026-12-09).

## Constraint

Confirmed in spike 20 (`outputs.png`): on the Outputs page the bottom band shows AUX 1–8, AUX 9–16, PQ 1–8, MATRIX 1–8, GROUP 1–8, VCA 1–8 and LMR, with the same cell layout as the input band, and the input strips are not visible. Whichever page is showing, the other page's live read-back stops. The Snapshots page has a side tab that switches its band between inputs and outputs; whether that can show output meters without leaving the page is worth a check when this spec starts.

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

## Already built (2026-12-09, with spec 27)

Reading is done: on the Outputs page the meter feed carries aux, PQ, matrix, group and main meters, and state holds the faders, mutes and solos of auxes, PQs, matrixes, groups and VCAs. Clients can switch the console between Inputs and Outputs (`console.page`). What is left for this spec is writing to those strips and a view for them.
