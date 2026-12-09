# HTML Mixer GUI & Live Meter Feed: Design

This is the design for the project's goal. The build order and acceptance tests are in the specs: [`docs/specs/README.md`](specs/README.md), specs 20–37.

## 1. Goal

The single static Go binary (`venue serve`) serves a responsive, touch-friendly **HTML5 mixing GUI** styled after the **Violet Audio dMix-128** web console (`demos.violetaudio.com/demos/dmix-128/mixer.html`).

Any device on the church network or Tailscale (iPad as a fullscreen PWA, Mac or Windows laptop, phone) can open a browser to:

- Mix live on the **Avid VENUE Profile + Mix Rack (48×32, VENUE 3.1.1.286)** over **ECx (VNC)**.
- View live channel meters and consume a standalone **meter data feed** (`/ws/meters` and `/api/meters`).

---

## 2. Why ECx (VNC) + Go Web Server

| Console Interface | Capability on Profile / Mix Rack (VENUE 3.1.1) | Role in This Architecture |
| :--- | :--- | :--- |
| **ECx (VNC / RFB, TCP 5900)** | Access to every on-screen control (faders, mutes, solos, meters, gain, HPF, EQ, dynamics, aux sends, groups, VCAs, patchbay, plug-ins, snapshots, filing). | **Primary control & metering transport.** |
| **MIDI I/O** (5-pin DIN on Mix Rack) | Snapshot recall (Bank Select + Program Change) and MTC. No MIDI CC for faders, mutes or EQ. | **Optional side-channel** for screenless snapshot recall (noted in spec 33, not built). |
| **GPI / Footswitches** (DB-25 on Profile) | GPI inputs and footswitches via Events. | Out of scope. |
| **VENUE Link** (TCP 29292) | Pro Tools session, transport and marker sync only. | Not used. |
| **On-Stage / OSC / EUCON / Mixing Station** | Not available for VENUE 3.1.1. | Not applicable. |

The MIDI, GPI and VENUE Link rows come from the manual and community documentation and have not been tested on this console.

A self-built UI covers every input the show uses (38 in the reference show) plus FX 1–8, 16 auxes and 8 VCAs, and needs no app install on client devices.

---

## 3. System Architecture

```text
┌─────────────────────────────────────────┐       WebSocket / HTTP        ┌────────────────────────────────────┐
│  Any Browser (iPad PWA, Laptop, Phone)  │ ◄───────────────────────────► │   `venue serve` (Single Go Binary) │
│  • dMix-128 styled HTML5 / Canvas UI    │   • /           (mixer UI)    │   • Embedded static UI (embed.FS)  │
│  • Touch faders, Mutes, Solos, Sends    │   • /ws         (state+ctrl)  │   • Mixer hub: one VNC owner,      │
│  • Meters eased to display rate         │   • /ws/meters  (live feed)   │     command queue, shadow state    │
│  • Channel Edit (EQ / Comp / Gate)      │   • /api/meters (JSON / SSE)  │   • Bottom-strip parser            │
│                                         │                               │   • `--demo` offline simulator     │
└─────────────────────────────────────────┘                               └────────────────┬───────────────────┘
                                                                                           │ Wired Ethernet (ECx)
                                                                                           ▼
                                                                          ┌────────────────────────────────────┐
                                                                          │  VENUE Profile + Mix Rack (3.1.1)  │
                                                                          └────────────────────────────────────┘
```

### Principles

- **No build step, one static Go binary.** Plain HTML, CSS and ES modules embedded with `//go:embed`. No Node toolchain, no cgo.
- **DOM and CSS for layout and controls, `<canvas>` for meters and curves.** The dMix-128 demo itself is one full-screen canvas driven by a proprietary 1.4 MB engine; none of it is reused. Only its colours and layout are borrowed.
- **One VNC owner (`internal/mixer`).** One goroutine owns the ECx connection, with reconnect and a priority queue, so browser touches and meter polling never fight over the pointer (spec 23).
- **`--demo` mode.** `venue serve --demo` runs the full server and UI against a simulated console, for UI work away from the church (spec 25).
- **Measured, not assumed.** Meter rate, click speed and fader accuracy are set by the console spike (spec 20), which gates everything after it.

---

## 4. Visual & UX Design (Modeled on Violet Audio dMix-128)

### Colour Palette & Surface Tokens

Every value below was found in the demo's source (`mixer.html`, `style.css`, `app.js`) on 2026-12-09.

| Element | Value |
| :--- | :--- |
| App canvas / mixer bay / top navbar | `#17191B` / `#1D1D1D` / `#111111` |
| Strip background gradient (channel) | `#2D2D2D` → `#1E1E1E` |
| Strip background gradient (Master) | `#353535` → `#2D2D2D` |
| Outlines / fader track slot | `#131414` / `#0E0E0E` |
| Cyan LED dB readout (text / bg) | `#78FFFF` (`#73FBFB`) on `#283B46` |
| Semantic strip accents | Inputs `#73899C` · Aux `#925DB8` · FX `#1D93DA` · Group `#C9782E` · VCA `#7AC06B` · Master L-R `#954071` · Gain `#A94649` |
| Control states | Mute `#BC484B` (`#673E3E` active bg) · Solo `#C8B36D` · EQ Curve `#00AAFF` on `#0A0B0C` |
| Sends-on-Faders wash overlays | Aux `rgba(146, 93, 184, 0.08)` · Gain `rgba(153, 64, 65, 0.08)` · FX `rgba(29, 147, 218, 0.08)` |
| Meter segments | Green `#49AD56` / `#5CFA6F` → Yellow `#FCFF5E` → Red/Clip `#FF645E` |
| Typography | `Barlow Condensed`, `Inter`, system condensed sans-serif; `user-select: none`. Fonts are embedded in the binary. |

### Four-Region Screen Layout

1. **Top Navigation Bar (`#111111`):**
   - View tabs: `MIX`, `GAIN`, `AUX SENDS`, `EDIT`, `METERS`, `SNAPSHOTS`. A tab appears when its spec is built.
   - Console status: active snapshot (`012 Key A`), mode badge (`SHOW` / `CONFIG`), connection light, and which console page is showing.
   - Left drawer toggle.
2. **Left Slide-Out Drawer:**
   - **Layers / Banks:** `CH 1–8`, `9–16`, `17–24`, `25–32`, `33–40`, `FX 1–8`, `AUX`, `GROUPS`, `VCA`.
   - **Snapshots** quick list.
3. **Main Scrollable Channel Strip Bay (~112px wide strips):**
   - Cyan LED numeric dB readout (`-8.1 dB`)
   - Horizontal pan slider (centre-zero)
   - `MUTE` (red) and `SOLO` (yellow) buttons
   - Long-throw vertical fader with dB scale marks (`+12, +6, 0, -5, -10, -20, -40, -∞`) beside a **live segmented meter with peak hold**
   - Colour-coded scribble strip (channel number + name, e.g. `06 Hat`); tap to open `EDIT`
4. **Pinned Right Master Strip (~113px wide):**
   - Docked to the right edge.
   - Shows **Main L-R**, or the **selected aux master** in `AUX SENDS` mode.

### iPad & Cross-Device Ergonomics

- Fullscreen PWA meta tags (`apple-mobile-web-app-capable`, `apple-mobile-web-app-status-bar-style: black`, `viewport` zoom lock), as the demo uses.
- `touch-action: none` on faders, knobs and EQ handles so vertical drags never scroll the page; a horizontal swipe on the scribble row scrolls banks.
- `FINE` toggle for small moves, and double-tap to reset to nominal (`0 dB` / centre pan).

---

## 5. What the Console Screen Gives Us

From `testdata/screens/3.1.1.286/inputs.png` and `internal/vnc/client.go`.

### Passive: visible without touching anything (Inputs page)

The bottom band (`y ≈ 485..715`) shows channels 1–48 (bank 41–48 empty in the reference show) and FX 1–8 at once:

- A meter per strip, about 60–85 px tall.
- A solo cell (yellow) and a mute cell (red) per strip.
- A mini fader per strip with about 61 px of travel, so about 0.75 dB per pixel at best and much coarser low on the taper.
- The selected channel's blue highlight.

The status bar (`y ≈ 725..765`) shows the snapshot name and `SHOW` / `CONFIG` mode on every page.

The band is only there while the FOH screen is on the Inputs page.

### Active: needs a channel select or a page change

- Channel **names**, **pan**, **gain**, **HPF**, **EQ**, **dynamics**, **aux sends** and **exact fader values** appear only for the selected channel. Reading or writing them selects that channel on the shared FOH screen and moves what the surface's selected-channel controls act on.
- **Outputs** (main, aux masters, groups, VCAs) are on the Outputs page.
- The remote pointer is the console's pointer. A remote click can be ignored while someone is touching the surface (recorded in spec 02).

The hub restores the previous selection when idle and never changes page in the background (spec 23).

### Known costs (measured in this repo)

From spike 20 (`docs/spikes/20-mixer-report.md`), over Wi-Fi:

- Meter updates arrive about 20 times per second on Raw encoding.
- A channel select takes about 0.25 s when only the band is watched, about 0.5 s when the whole screen is, because the selected-channel panel (about 2 MB) is redrawn. A sweep that reads the panel for each channel pays the larger cost.
- A typed fader value lands exactly, about 0.3 s after the click. Dragging follows the pointer pixel for pixel.
- A new connection's first frame takes 2–4.5 s, paid once.

### Control strategy

- **Meters, mutes, solos, rough fader positions:** a background loop polls the bottom band and publishes changes (specs 24, 27).
- **Mutes and solos:** read the light first, click only if it differs, read again (spec 30).
- **Faders:** select and type for an exact value; drag the selected channel's large fader for continuous moves (spec 30).
- **Names and per-channel values:** sweeps that select each channel in turn, run at low priority, cached per show (specs 31, 32, 34).
- **Meter feed:** `/ws/meters` and `/api/meters` (JSON or `?stream=sse`) (spec 27).

---

## 6. Roadmap

See the spec table in [`docs/specs/README.md`](specs/README.md). In short:

- **Walk (20–27):** console spike, transport, hub, strip parser, simulator, web server, meter feed.
- **Crawl (28–33):** UI shell and METERS, MIX view, console writes (**V1 ends at spec 30**), channel names, aux sends, snapshots.
- **Run (34–37):** numeric reader and GAIN, EDIT view, outputs, screen peek.

---

## 7. Rules and Limits

### Rules (Mike's decisions, 2026-12-09)

- Remote writes are allowed at any time, including during services. There is no service lock.
- Outputs are normal controls with no guard.
- There are no roles and no login. Anyone who can reach the server on the LAN or tailnet can mix.
- Every write is recorded in the action log (`internal/screen` `ActionLog`).

### Limits to design around

1. **Shared FOH screen.** Selecting a channel or changing page from a browser shows on the FOH display. Only band polling is invisible to the operator.
2. **One pointer.** Multi-touch moves in the browser are queued and applied one at a time by the hub.
3. **Meter rate.** Bounded by what UltraVNC delivers for the band; the browser eases between frames so motion looks smooth.
4. **Coarse mini faders.** The band alone cannot show or set a fader to 0.1 dB.
5. **Text reading.** `internal/text` reads only the Filing list font today. The name box, status bar and numeric fields each need a font learned (specs 31, 33, 34).

---

## 8. Settled Decisions

1. Hybrid DOM/CSS + `<canvas>` UI.
2. V1 is specs 20–30.
3. Meter feed is JSON over WebSocket plus HTTP/SSE.
4. The console spike (spec 20) comes first; UI work against `--demo` starts after it reports.
