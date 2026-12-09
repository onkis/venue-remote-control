# 12: Safety Lock

**Phase:** Crawl. **Package:** `internal/lock`.

## Goal

No remote or agent write can reach the console during a service or rehearsal. A volunteer at FOH is never blocked.

## Rules

- **Lock windows:** taken from the PCO plan times (rehearsal and service), with padding set in the config (default 30 minutes before and after). The windows are cached, so the lock still works if PCO is unreachable.
- **Source:**
  - `foh`: the CLI run on the FOH Mac, or a page request from localhost. It is always allowed.
  - `remote`: the CLI over Tailscale, MCP, or a page request from another host. It is refused inside a window.
- If the lock cannot work out the windows (no cache and no PCO), it blocks remote writes.
- Reads (screenshots, listings) are always allowed.
- Every write path calls `lock.Check(source, now)`. Each refusal goes in the action log.

## Acceptance

- Table-driven tests cover times inside, at the edges of, and outside windows; both sources; and the no-data case.
