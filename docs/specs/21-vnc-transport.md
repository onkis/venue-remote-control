# 21: VNC Transport

**Phase:** Walk. **Package:** `internal/vnc`.

## Goal

The client can poll a small part of the screen quickly, and it survives the console dropping the connection.

## Status (2026-12-09): done

## As built

- **`Client.Poll(r, wait)`**: one incremental request for `r`; applies the update if one starts within `wait`; reports whether one arrived. `Client.Mirror(r)` returns the mirror without asking the server. Spike 20 measured about 20 updates per second on Raw for the full screen as well as the band, so callers normally poll the full screen. `Capture` and `WaitChange` are unchanged.
- **Encoding:** Raw only. Enough for meters. Spec 24 found that a channel select redraws about 2 MB of panel, which Raw makes slow to fetch; a compressed encoding is a possible later improvement.
- **`Client.Err()`**: the first error that left the connection unusable. A wait that times out before a message starts is not an error. A read that stalls or ends inside a message, a failed write, or an unknown message type breaks the connection, and every later call fails at once. Writes have a 5 s deadline.
- **`Link`** (`link.go`) keeps one `Client` connected. `Link.Client(ctx)` returns the live client or dials a new one. After a failure it waits 1 s, 2 s, then 5 s between attempts (`Backoff`), returning a `*DownError` without dialing in between. The call that hit the failure returns its own error.
- **`Link.OnConnect`** runs on every new connection, the first included. It is where the hub (spec 23) runs the profile check. **`Link.Connects()`** changes when a new connection is made; this replaces the `Reconnected` event in the original text of this spec.
- Each new connection does the full first read, so the mirror is fresh.
- **`VENUE_VNC_BIND`** (config field `Bind`): an interface name such as `en0`. `vnc.BindDialer` binds the socket to it (macOS and Linux), for machines where a VPN claims the route to the console. The `venue` CLI uses it.
- **Keepalive:** connections use TCP keepalive (4 s idle, 2 s interval, 3 probes), so a silent link is noticed in about 10 s while idle.

**Limit:** if the link dies while a request is unacknowledged, the operating system's retransmit timeout decides when the write fails, which can be longer than 10 s. Until then `Poll` reports no change. The hub should treat a long run of unchanged polls as stale.

## Acceptance (met)

- Fake-server tests: `Poll` requests exactly `r`, incremental; reports no change when the server sends nothing; applies an update inside `r` and nothing outside it.
- Fake-server test: the server hangs up half-way through an update; the call fails; the next `Link.Client` call inside the backoff does not dial; after it, a new connection's mirror matches the server's screen, including changes made while disconnected.
- Backoff steps, reset after success, and `OnConnect` refusal are tested.
- No non-incremental request is sent after the first read of a connection (asserted on the fake server's request log).
- `BindDialer` connects through the loopback interface and rejects an unknown name.
- On the console (2026-12-09): with a VPN holding the route, `venue screen grab` timed out without `VENUE_VNC_BIND` and worked with `VENUE_VNC_BIND=en0`.

**Not tested on the console:** a real dropped connection.
