# 01: VNC Driver Core

**Phase:** Walk. **Package:** `internal/vnc` (transport) and `internal/screen` (find, click, verify).

## Goal

Give the rest of the code a small, reliable way to see the console screen and act on it.

## Interface (sketch)

```go
type Session interface {
    Snapshot(ctx) (image.Image, error)
    Click(ctx, x, y int) error
    Type(ctx, text string) error
    Key(ctx, key Key) error
}

// in internal/screen
Find(img, tmpl Template) (Rect, bool)        // exact match, or match within a tolerance
WaitFor(ctx, s Session, tmpl, timeout) (Rect, error)
ClickOn(ctx, s Session, tmpl) error          // find, click, then verify the screen changed
```

## Behavior

**Lessons from spike 00:** see `docs/spikes/00-vnc-report.md`. Start from `spike/vnc/main.go`.

- **Checks must use incremental update requests.** UltraVNC answers non-incremental requests from a stale cache.
- Clicks are slow: move, press, release, holding each state for 150 ms.
- Connect in shared mode.
- Reconnect automatically if the connection drops. Each action has a timeout. (Reconnect was not built here; it moved to spec 21.)
- Templates are PNG crops in `assets/templates/<version>/`.
- On connect, the driver checks the console's resolution and software version against the values recorded in spec 00. **If either differs, the driver refuses to run.**
- **Dry-run:** a `Session` implementation that replays recorded screenshots and logs each planned action without sending it.
- **Action log:** every action writes a JSON line to the log: time, action, target, result, and the path to a screenshot.

## As built

- `internal/vnc`: an RFB 3.3 client. It keeps a **mirror** of the screen: one full read on connect (a fresh connection gets a fresh screen), then incremental requests only, so it never reads UltraVNC's stale cache.
- `internal/screen`:
  - `Find` (pixel match with a tolerance and an optional search area).
  - `Screen.WaitFor` and `Screen.ClickOn` (click a target, then wait for an *expected* template).
  - `DryRun` (plays recorded screenshots; each click moves to the next one).
  - `ActionLog` (JSON lines, with a screenshot saved when an action fails).
  - `Profile` / `Open` (the guard).
- `assets`: embedded templates per version, under `assets/templates/<version>/manifest.json` and one PNG per template.
- `internal/config`: reads `VENUE_VNC_ADDR`, `VENUE_VNC_PASSWORD` and `VENUE_VERSION` from the environment, with `.env` as a fallback.
- `cmd/venue`: `venue screen grab [-o file] [--skip-profile-check]` and `venue screen crop`.
- **Guard limitation:** the version check is a UI fingerprint (the status-bar labels plus the 1024x768 size), not a read of the version string. A VENUE update that leaves the status bar unchanged would get through. Reading the real version from Options > System was planned in archived spec 16 and is not built.

## Acceptance

- Unit tests run against a fake RFB server in the same process.
- `Find` is tested against the screenshots captured in spec 00.
- A live smoke test, `venue screen grab`, saves a PNG of the console screen. **Pending:** the console was not reachable when spec 01 was finished.
