# VENUE Remote Control: Specs

## Goal

Rotating volunteers at FOH press **one button** and confirm this week's lineup from Planning Center. The Avid VENUE Profile + Mix Rack (48x32) then configures itself:

1. The baseline show file loads.
2. Each person's stage input is patched.
3. Each person's Input Channel Preset loads onto the slot they use that week.

After Sunday, Mike or an agent can remotely save a channel as that person's preset.

## Anti-goals

- No remote or agent writes inside a PCO service or rehearsal window. Actions started at the FOH Mac are always allowed.
- Never touch outputs. Aux sends may change only on **whitelisted** auxes.

## Key facts

These facts come from the VENUE Profile Guide (`venue-manual.pdf`, kept local and not committed):

- ECx Ethernet Control is **VNC remote desktop** (ch. 30). It has no command API, so all control is screen automation over VNC.
- An Input Channel Preset (p. 54) stores the input name, gain, EQ, dynamics, HPF, fader, aux sends and bus routing.
  - It does **not** store patchbay assignments or plug-in insert assignments and their in/out state.
  - It loads into one channel at a time, from the Channel Presets window on the Inputs page.
- Show files load from the Filing page.

## Stack

- Go, built as one static `venue` binary with no cgo.
- VNC: an existing RFB library, or a small in-house client if no library works with ECx.
- Template matching: pure-Go pixel matching. No OpenCV.
- CLI: `cobra`. MCP: `modelcontextprotocol/go-sdk`.
- Planning Center (PCO) API and the confirm page: `net/http`.
- The FOH Mac connects to the ECx port by wired Ethernet. Tailscale gives remote access.

## Specs

Build in order. Each spec is small and stands alone.

| # | Spec | Phase |
|---|------|-------|
| 00 | [VNC spike (gate)](00-vnc-spike.md) | Walk |
| 01 | [VNC driver core](01-vnc-driver.md) | Walk |
| 01b | [Text reader](01b-text-reader.md) | Walk |
| 02 | [Show file load](02-show-load.md) | Walk |
| 03 | [Channel preset load](03-preset-load.md) | Walk |
| 04 | [Channel preset save](04-preset-save.md) | Walk |
| 05 | [Catalog](05-catalog.md) | Walk |
| 06 | [Patch input](06-patch-input.md) | Crawl |
| 07 | [Aux guard](07-aux-guard.md) | Crawl |
| 08 | [Lineup apply](08-lineup-apply.md) | Crawl |
| 09 | [PCO reader](09-pco-reader.md) | Crawl |
| 10 | [Slot assigner](10-slot-assigner.md) | Crawl |
| 11 | [One-button confirm page](11-confirm-page.md) | Crawl |
| 12 | [Safety lock](12-safety-lock.md) | Crawl |
| 13 | [MCP server](13-mcp-server.md) | Run |
| 14 | [Remote save flow](14-remote-save.md) | Run |
| 15 | [Per-person plug-in presets (optional)](15-plugin-presets.md) | Run |
| 16 | [Drift and health check](16-health-check.md) | Run |

## Decisions

### Mike's decisions

- Baseline is a show file.
- Person presets are Input Channel Presets, one per person.
- Save overwrites the existing preset. No history is kept.
- Aux sends follow a whitelist.
- The service lock blocks only remote writes.
- The stack is Go.
- Phases are Walk, Crawl, Run.

### Claude's calls

Mike can override these:

- Spec 00 is a hard gate.
- Patching is a separate step from preset loading.
- The aux-guard mechanism is picked by a spike.
- Plug-in presets are optional.
- Development runs against VENUE Standalone first, if it can be driven over VNC.
