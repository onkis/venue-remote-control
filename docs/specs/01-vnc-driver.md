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
- Reconnect automatically if the connection drops. Each action has a timeout.
- Templates are PNG crops in `assets/templates/<version>/`.
- On connect, the driver checks the console's resolution and software version against the values recorded in spec 00. **If either differs, the driver refuses to run.**
- **Dry-run:** a `Session` implementation that replays recorded screenshots and logs each planned action without sending it.
- **Action log:** every action writes a JSON line to the log: time, action, target, result, and the path to a screenshot.

## Acceptance

- Unit tests run against a fake RFB server in the same process.
- `Find` is tested against the screenshots captured in spec 00.
- A live smoke test, `venue screen grab`, saves a PNG of the console screen.
