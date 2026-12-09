# 21: VNC Transport

**Phase:** Walk. **Package:** `internal/vnc`.

## Goal

The client can poll a small part of the screen quickly, and it survives the console dropping the connection.

## Today

- `Capture(r)` requests the whole framebuffer and waits up to 250 ms when nothing changes (`client.go`). Only `WaitChange` requests a sub-rectangle.
- Raw encoding only. No reconnect. Spec 01 asked for reconnect and it was not built.

## Behavior

- **`Poll(r, wait)`**: send one incremental request for `r`, apply any update that arrives within `wait`, and return the mirror crop of `r` plus a flag saying whether anything changed. It never sends a non-incremental request (the UltraVNC stale-cache rule from spike 00).
- `Capture` keeps its current meaning for existing callers.
- **Reconnect:** `Dialer` wraps `Dial`. When a read or write fails, the next call re-dials with backoff (1 s, 2 s, 5 s, then every 5 s), does the full first read, and re-runs the profile check. Callers see an error for the failed call and a `Reconnected` event after.
- **Encodings:** Raw only. Spike 20 measured about 20 updates per second on Raw, for the full screen as well as the band, so `Poll` is normally called with the full screen.
- **Bind interface:** an optional `VENUE_VNC_BIND` setting (an interface name such as `en0`) binds the socket to that interface, for machines where a VPN claims the route to the console. `DialWith` and `Poll` already exist from the spike; this spec adds tests and reconnect.

## Acceptance

- Fake-server tests: `Poll` requests exactly `r`, incremental; returns unchanged when the server sends nothing; applies a partial update.
- Fake-server test: the server closes the connection mid-read; the next call reconnects and the mirror matches the server's screen.
- No non-incremental request is sent after the first read of a connection (asserted in the fake server).
