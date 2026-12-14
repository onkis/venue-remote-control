# 37: Console Screen Peek

**Phase:** Run. **Package:** `internal/web`.

## Goal

A "Console Screen" panel shows the real VENUE screen in the browser and passes taps through, as a fallback for anything the mixer UI does not cover (plug-in windows, patchbay, options).

## Behavior

- `GET /api/screen.png` returns the hub's current mirror of the screen (no extra VNC request beyond a full-screen `Poll`).
- The panel refreshes the image while open. Opening it raises the hub's poll area from the bottom band to the full screen, which slows meters; closing it restores the band.
- A tap on the image sends a click at the matching console coordinate through the hub queue. Drags are passed through as spec 22 drags. Text entry is a field that sends `Type` then Enter.
- Clicks made here bypass the read-first checks of spec 30, since the hub does not know what was clicked. After any click the hub re-reads all state.
- Every click is in the action log with its coordinate.

## Acceptance

- `httptest`: the PNG endpoint returns the fake session's screen; a tap message becomes a click at the right coordinate, including when the image is scaled.
- `--demo` shows a placeholder image and says the peek needs a real console.
