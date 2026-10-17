# 13: MCP Server

**Phase:** Run. **Package:** `internal/mcp`. Command: `venue mcp`, using stdio, or HTTP over Tailscale.

## Tools

| Tool | Kind |
|------|------|
| `get_next_lineup` | read: the PCO lineup plus the proposed slots |
| `list_presets` | read |
| `screenshot` | read: returns a PNG of the console screen |
| `propose_lineup` | read: runs the assigner on lineup input |
| `apply_lineup` | write |
| `load_preset` | write |
| `save_preset` | write (overwrite) |

## Rules

- Every MCP call is source `remote` for the safety lock (spec 12).
- Write tools take a `dry_run` flag. The default is `true`. The agent must set it to `false` to change the console.
- MCP tools reuse the same core functions as the CLI. There is no separate logic.

## Acceptance

- From Claude Code, the server lists its tools, runs `get_next_lineup`, and runs `apply_lineup` in dry-run.
- A write call inside a lock window is refused.
