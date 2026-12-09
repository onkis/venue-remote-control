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

## Acceptance

- `venue serve --demo`: meters move on desktop Chrome, desktop Safari and iPad Safari (added to the home screen). Mike checks the iPad by hand.
- Stopping and restarting the server shows the banner, then recovers with no reload.
- A JS unit test (run in the browser from a `/test.html` page, no toolchain) covers the easing and peak-hold functions.
