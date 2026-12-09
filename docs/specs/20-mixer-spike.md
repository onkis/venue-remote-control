# 20: Mixer Spike (Gate)

**Phase:** Walk. **Package:** `spike/mixer`. Throwaway code, run on the real console.

**Status (2026-12-09): passed.** Report: `docs/spikes/20-mixer-report.md`. Run over Wi-Fi. Question 7 (operator collisions) and the wired comparison are still open.

## Goal

Measure what the mixer design assumes. Nothing after this spec is built until the report is written and Mike has read it.

## Setup

- The FOH Mac on **wired** Ethernet to the ECx port. Repeat the capture test on Wi-Fi for comparison.
- A show loaded with audio playing, so meters move.
- Start from `spike/vnc/main.go` and `internal/vnc`.

## Questions to answer

1. **Meter rate.** Request only the bottom band (about 1024x230) incrementally in a loop for 60 s. Record updates per second, bytes per update, and the gap between updates. Do the same for the full screen.
2. **Click speed.** Find the shortest pointer hold at which 50 of 50 channel-select clicks register. Record the time from click to the selection bar moving.
3. **Mini-fader drag.** Does pressing and dragging a fader cap in the bottom band move the fader? Record how many dB one pixel moves at the top, middle and bottom of the travel.
4. **Fader taper.** For one channel, type known dB values (+12, +6, 0, -5, -10, -20, -40, -60, -INF) and record the cap's pixel row for each.
5. **Type a value.** Can the selected channel's fader box be clicked and typed into? Record the time for select + type + Enter.
6. **Mute and solo cells.** Capture the band with one channel muted, one unmuted, one soloed, and all clear. Record the pixel positions and colours. (In `inputs.png` every mute cell is red and no solo light is visible.)
7. **Operator collisions.** While someone moves a fader and presses buttons on the surface, send 50 remote clicks. Count how many are ignored.
8. **Page dependence.** What does the band show when the FOH screen is on another page? Does a second viewer change anything?
9. **Reference frames.** Save `outputs.png`, `snapshots.png`, and Inputs frames for each state in question 6 into `testdata/screens/3.1.1.286/`.

## Output

`docs/spikes/20-mixer-report.md` with a table of the measurements above and a PASS or FAIL against these gates:

- Meters update at least 5 times per second on wired Ethernet.
- A channel can be selected reliably, and its fader set to within 0.5 dB, by drag or by typing.
- Mute and solo states can be read from the band.

If a gate fails, the report says what changes in specs 21–30 before any is built.
