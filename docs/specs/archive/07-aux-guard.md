# 07: Aux Guard (Spike, Then Build)

**Phase:** Crawl.

## Goal

After a channel preset loads, every aux send that is **not** on the whitelist must be back at its baseline value. This protects monitor mixes and the rule to never touch outputs.

## Spike: pick one option

1. **Read and re-type values over VNC.** Before the preset loads, read each non-whitelisted send. After the load, type the values back.
   - For: no setup at the console.
   - Against: needs value fields we can type into, and reading values from the screen is fragile.
2. **A guard snapshot in the baseline show.** One snapshot scoped to Aux Mon sends on the input channels. Recall it after the presets load, over MIDI or with a VNC click.
   - For: one recall restores everything.
   - Against: it needs care when the baseline is authored.
3. **Neutral presets plus a check.** Author presets with neutral sends, then check the sends on screen after each load. Fail if anything changed.
   - For: simplest.
   - Against: it detects mistakes but does not fix them.

## Output

- `docs/spikes/07-aux-guard.md` with the option chosen and why.
- The build part of this spec is then written for the option chosen.
