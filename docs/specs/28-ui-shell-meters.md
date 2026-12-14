# 28: UI Shell and METERS View

**Phase:** Crawl. **Package:** `internal/web/static`.

## Goal

The page frame every view lives in, and the first view: a full-screen meter bridge. This is the first thing usable in a service, and it is read-only.

## Behavior

- **Files:** `index.html`, `style.css`, and ES modules (`app.js`, `ws.js`, `meters.js`). No framework, no bundler.
- **Design tokens:** the colours and fonts from `docs/mixer-design.md` §4 as CSS custom properties. Fonts are embedded, not fetched from a CDN, so the page works with no internet.
- **Shell:** top bar with view tabs, snapshot name, mode badge, connection light; left drawer with bank buttons. Tabs for views not yet built are hidden.
- **PWA tags** for full-screen iPad use (listed in the design doc).
- **METERS view:** one segmented meter per strip, grouped by bank, with channel number, peak hold and a clip light. Drawn on `<canvas>` at the display's refresh rate, easing between frames from `/ws/meters` so motion looks smooth at whatever rate the feed delivers.
- **States:** a banner when the socket is down (with automatic retry) and when the feed is stale.
- Layout works from phone width to desktop.

## Status (2026-12-09): built; checked in headless Chrome only. Safari and the iPad are Mike's to check.

## As built

- **Files** in `internal/web/static`: `index.html`, `style.css`, `app.js` (shell), `ws.js` (reconnecting socket), `meters.js` (pure functions and the canvas view), `meters.test.js` and `test.html` (tests), `manifest.webmanifest`, two icons, and `fonts/`. The plain page from spec 26 is kept at `/debug.html`.
- **Fonts:** Latin subsets of Barlow Condensed (500, 600) and Inter (variable), 78 KB in all, with their SIL Open Font License texts beside them. A Go test fails if any HTML, CSS or JS file refers to another host.
- **Tokens:** every colour in the design doc's table is a CSS custom property in `style.css`, including those no view uses yet.
- **Top bar:** drawer button, view tabs (only `METERS`), the console page on screen, a badge, a connection light.
  - **Badge:** `DEMO` or `LIVE`. The spec asked for the console's `SHOW`/`CONFIG` mode; nothing reads that from the console yet.
  - **Snapshot name:** the element is there and hidden; no data until spec 33.
  - **Light:** green when both sockets are up and the feed is fresh, yellow when stale, red when the server is unreachable.
- **Console page switch** (added after Mike tried it): `INPUTS` / `OUTPUTS` buttons in the top bar, and in the drawer on a narrow screen. They change the page on the console's own screen, and the bridge then shows that page's meters. On the real console the bridge shows one page's banks at a time; the demo shows all.
- **Drawer:** `ALL` and one button per bank. A bank button shows that bank alone with wide meters; it does not scroll, because the bridge normally shows every bank at once. The drawer pushes the view on a wide screen and lies over it under 700 px.
- **Banner:** "Connecting to the server…" or "Lost the server. Reconnecting…" (red), or "Meters paused: *reason*" (yellow). Sockets retry after 0.5 s, doubling to 5 s, and at once when the page becomes visible again.
- **Meter bridge:** one canvas. Strips are grouped in banks of eight from the feed's header, with a bank label in the bank's accent colour, a clip light (latched 2 s), the meter, and the strip number.
  - **Layout** uses as few rows as fit with strips at least 16 px wide, spreads strips evenly over the rows, never splits a bank, and scrolls vertically when rows would be under 150 px tall. 72 strips fit one row at 1440 px, two at 1024 px, five at 390 px.
  - **Motion:** drawn every display frame. The bar eases toward the feed's level with a 35 ms rise and a 280 ms fall, independent of frame rate. The peak line holds 1.5 s and then falls.
  - **Colour zones** are fractions of meter height (top tenth red, next fifth yellow), because the console's mini meter has no known dB scale.
  - **Absent strips:** strips in the feed that have no controls (channels the show does not use) are left out.
  - When stale or disconnected, meters fall to nothing and dim.
- **Server:** static files are sent with `Cache-Control: no-cache`, so a tablet picks up a new UI after an upgrade; `.woff2` and `.webmanifest` get correct types.
- **Tests:** 13 JS tests for easing, peak hold, segments, grouping, layout and retry delay. `/test.html` runs them in a browser. `go test ./internal/web` also runs them under node when node is installed, and skips them when it is not.

## Checked (headless Chrome, driven over its debugging protocol)

- Demo: meters move; no page errors; `/test.html` reports `PASS: 13 tests`.
- Server stopped: red light and banner within 1.5 s, meters fall to nothing. Server restarted: recovered in 3.5 s with no reload.
- Drawer opens; a bank button shows that bank alone; a 390 x 844 phone screen lays out in five rows.
- Real console, read-only: 46 strips (39–48 left out), `LIVE` badge, signal on channels 28, 37 and 38.

## Not checked

- Desktop Safari, iPad Safari, and the home-screen (PWA) mode.
- Touch input of any kind.

## Acceptance

- `venue serve --demo`: meters move on desktop Chrome, desktop Safari and iPad Safari (added to the home screen). Mike checks the iPad by hand.
- Stopping and restarting the server shows the banner, then recovers with no reload.
- A JS unit test (run in the browser from a `/test.html` page, no toolchain) covers the easing and peak-hold functions.
