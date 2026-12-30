# VENUE Remote Control: Specs

## Goal

`venue serve` is one static Go binary that serves a touch-friendly **HTML5 mixing GUI** for the Avid VENUE Profile + Mix Rack (48x32, VENUE 3.1.1.286), driven over ECx (VNC). Any browser on the church network or Tailscale (iPad, laptop, phone) can:

1. See live meters for all inputs, and read them from a standalone meter feed.
2. Mix: faders, mutes, solos, pan, aux sends, snapshots.
3. Edit a channel: gain, HPF, EQ, dynamics.
4. Control outputs: main, aux masters, groups, VCAs.

The look is modeled on the Violet Audio dMix-128 web console. The design is in [`docs/mixer-design.md`](../mixer-design.md).

This goal replaced the earlier one (one-button Planning Center lineup setup) on 2026-12-09. The old specs 03–16 are in [`archive/`](archive/README.md).

## Anti-goals

- No build step, no Node toolchain, no cgo.
- No copying of Violet Audio code or image assets. Only colours and layout are borrowed; the UI is written from scratch.
- No rate or latency is stated as fact until spec 20 has measured it on the console.

## Key facts

From the VENUE Profile Guide (`venue-manual.pdf`, kept local and not committed):

- ECx Ethernet Control is **VNC remote desktop** (ch. 30). It has no command API, so all control is screen automation over VNC.

From this repo's own measurements (`docs/spikes/00-vnc-report.md`, specs 01 and 02):

- The console runs UltraVNC at 1024x768. It answers non-incremental requests from a stale cache, so the client reads the full screen once on connect and uses incremental requests after that.
- The client (`internal/vnc`) speaks Raw encoding only. The first full frame of a connection takes 2–4.5 s over Wi-Fi.

From the mixer spike (`docs/spikes/20-mixer-report.md`, 2026-12-09, over Wi-Fi):

- Incremental updates arrive about **20 times per second**, for the band or the full screen alike.
- A channel select takes about 0.25 s, and clicks register with a 20 ms hold (50/50). The 150 ms hold from spike 00 is not needed for band and panel controls.
- A fader can be set exactly by typing into the selected channel's fader box (about 0.3 s), or dragged pixel for pixel on the mini fader or the large panel fader.
- **Text the console cannot parse sets the fader to 0 dB.** `-150` gives -INF.
- In the band, the middle cell is solo (yellow) and the bottom cell is mute (red).
- Selecting a channel redraws the selected-channel panel, about 2 MB of Raw pixels. Watching only the band, the selection shows in about 0.2 s; watching the whole screen, about 0.5 s (spec 24).
- The reference show uses 38 input channels; strips 39–48 are not drawn.
- F1 shows the Inputs page and F2 the Outputs page, in about 0.2 s (checked 2026-12-09). F3 to F7 show Filing, Snapshots, Patchbay, Plug-Ins and Options (checked 2026-12-16). The console draws a new page in pieces, so a band is read only once its page has settled.
- On the Outputs page the band shows outputs (aux, PQ, matrix, group, VCA, LMR) instead of inputs. On the Snapshots page the input band stays visible.
- The console sometimes ignores a remote click while someone is touching the surface.
- The remote pointer and the selected channel are shared with the FOH screen.

From `testdata/screens/3.1.1.286/inputs.png`:

- The Inputs page shows a bottom band with channels 1–48 and FX 1–8 at once: a meter, a mute cell, and a mini fader per strip.
- Each strip is about 12 px wide, the meter about 60–85 px tall, and the fader travel about 61 px. Reading or dragging a mini fader is coarse (about 0.75 dB per pixel at best). The selected channel's large fader gives about 0.23 dB per pixel.
- Channel names, pan, gain, EQ, dynamics and exact fader values are shown only for the **selected** channel.

## Stack

- Go, built as one static `venue` binary with no cgo.
- VNC: the in-house RFB client in `internal/vnc`.
- Template matching and text reading: pure-Go pixel matching (`internal/screen`, `internal/text`). No OpenCV, no OCR.
- CLI: `cobra`.
- Web: `net/http` with `embed`. Plain HTML, CSS and ES modules. WebSocket library: `github.com/coder/websocket` (spec 26).
- The FOH Mac connects to the ECx port by wired Ethernet. Tailscale gives remote access.

## Specs

Build in order. Each spec is small and stands alone.

| # | Spec | Phase | Status |
|---|------|-------|--------|
| 00 | [VNC spike (gate)](00-vnc-spike.md) | Walk | done |
| 01 | [VNC driver core](01-vnc-driver.md) | Walk | done |
| 01b | [Text reader](01b-text-reader.md) | Walk | done |
| 02 | [Show file load](02-show-load.md) | Walk | done |
| 20 | [Mixer spike (gate)](20-mixer-spike.md) | Walk | passed ([report](../spikes/20-mixer-report.md)); operator-collision test still open |
| 21 | [VNC transport](21-vnc-transport.md) | Walk | done |
| 22 | [Pointer and key primitives](22-pointer-keys.md) | Walk | done |
| 23 | [Mixer hub](23-mixer-hub.md) | Walk | done |
| 24 | [Strip parser](24-strip-parser.md) | Walk | done, checked on the console |
| 25 | [Demo simulator](25-demo-simulator.md) | Walk | done |
| 26 | [Web server and protocol](26-web-server.md) | Walk | done (sets work in the demo only until spec 30) |
| 27 | [Meter feed](27-meter-feed.md) | Walk | done, checked on the console |
| 28 | [UI shell and METERS view](28-ui-shell-meters.md) | Crawl | built; Safari and iPad not yet checked |
| 29 | [MIX view](29-mix-view.md) | Crawl | built; iPad not yet checked |
| 30 | [Console writes](30-console-writes.md) | Crawl | built; console runs passed (mute 0.2 s, fader by drag 0.27 s); pan not built |
| 31 | [Channel names](31-channel-names.md) | Crawl | built; both pages' names read correctly on the console 10 Dec 2026; cache is not per show yet |
| 32 | [Aux sends](32-aux-sends.md) | Crawl | built; sends set and read on the console (channel 25) 10 Dec 2026; surface check with Mike still owed |
| 33 | [Snapshots](33-snapshots.md) | Crawl | closed 29 Dec 2026 (Mike): the current snapshot's name and PREV/NEXT (spec 39) are what was built; the snapshot list and recalling any snapshot are not |
| 34 | [Numeric reader and GAIN view](34-numeric-gain.md) | Run | |
| 35 | [Channel EDIT view](35-edit-view.md) | Run | |
| 36 | [Outputs](36-outputs.md) | Run | |
| 37 | [Console screen peek](37-screen-peek.md) | Run | |
| 38 | [Drag the small fader](38-mini-fader-drag.md) | Crawl | built; on by default since 16 Dec 2026 (Mike, after using it on the console); timed runs not yet recorded |
| 39 | [Recall the next and previous snapshot](39-snapshot-step.md) | Crawl | built; timed on the console 16 Dec 2026 (188 ms p50 from the Inputs page); not yet used from the browser on the console |
| 40 | [USER bank in the MIX view](40-user-bank.md) | Crawl | built; tested in the demo 16 Dec 2026; iPad and console not yet checked |
| 41 | [Container image for TrueNAS SCALE](41-container.md) | Crawl | built; run in demo mode on the Mac 16 Dec 2026; not pushed, not yet on TrueNAS |
| 42 | [Selected channel](42-selected-channel.md) | Run | built; demo and recorded screens 18 Dec 2026; not yet run on the console |
| 43 | [Field reader](43-field-reader.md) | Run | built from captures of 18 Dec 2026; not yet run live on the console |
| 44 | [EQ state](44-eq-state.md) | Run | built; console reading tested on a captured frame 18 Dec 2026; not yet run live |
| 45 | [EQ view](45-eq-view.md) | Run | built; works in the demo 18 Dec 2026; iPad and console not yet checked |
| 46 | [EQ writes on the console](46-eq-writes.md) | Run | built; `write-test --eq` passed on the console 18 Dec 2026 (channel 25); limits and the iPad not yet checked |
| 47 | [INPUT section and channel color](47-input-color.md) | Run | built; works in the demo 19 Dec 2026; iPad not yet checked |
| 48 | [INPUT section](48-input-section.md) | Run | read and written on the console 30 Dec 2026 (mono ch 25: all 11 sets); 48V, GUESS and a stereo channel not yet run live; source, patch and width not read |
| 49 | [COMP (Comp/Lim)](49-comp.md) | Run | built 30 Dec 2026: browser, demo and console (write-test --comp passes); LISTEN left out |
| 50 | [GATE (Exp/Gate)](50-gate.md) | Run | built 30 Dec 2026 with 49 (write-test --gate passes); key source not read |
| 51 | [Direct out LEVEL](51-direct-level.md) | Run | built 30 Dec 2026: browser, demo and console (a hop to the Patchbay page, about 1 s a set) |

Numbers 03–19 are not used, so the archived specs keep their numbers.

**V1** is specs 20–30: live meters, the meter feed, and MIX with working faders, mutes and solos.

## Decisions

### Mike's decisions

- The stack is Go.
- Phases are Walk, Crawl, Run.
- Specs are small and compartmentalized.
- The text reader is a console-font reader, not OCR (2026-10-18).
- **The project goal is the HTML mixer** (2026-12-09).
- **There is no service lock.** Remote writes are allowed at any time, including during services (2026-12-09).
- **Outputs are fully allowed.** Main, aux masters, groups and VCAs are normal mixer controls with no guard (2026-12-09).
- **Specs 03–16 are archived** (2026-12-09).
- **Spec 20 gates the speed numbers** (2026-12-09).
- **Snapshot PREV and NEXT recall on one tap**, with no arming tap, and the console goes back to the operator's page afterwards (2026-12-16, spec 39).
- **The MIX view has a USER bank**: one per console page, saved on each device, following channel numbers, in MIX only (2026-12-16, spec 40).
- **Channels can be given a color** from CHANNEL > INPUT: a Pro Tools-style swatch grid, kept on each device, following channel numbers, shown in MIX, AUX SENDS and CHANNEL (2026-12-19, spec 47).
- **Dynamics are two CHANNEL sections, COMP and GATE**, in the layout of the dMix-128 compressor screen, with live gain-reduction meters while open. The side-chain is included. One spec per processor, each covering browser, demo and console (2026-12-30, specs 49 and 50).

### Claude's calls

Mike can override these:

- Spec 20 is a hard gate: nothing after it is built until it passes.
- The mixer plan's role modes, Master Lock, aux whitelist and confirmation guards are dropped, following the two decisions above. The action log stays.
- The UI is DOM and CSS for layout and controls, with `<canvas>` for meters and curves.
- Read-only features (meters) ship before writes.
- Fader writes use whichever method spec 20 shows is accurate: drag, or select the channel and type the value.
- Channel colors are for input channels only for now; INPUT has no placeholder controls; CHANNEL still opens on EQ (spec 47).
