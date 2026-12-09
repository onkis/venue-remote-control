# 14: Remote Save Flow

**Phase:** Run.

## Goal

After Sunday, Mike or an agent works from home. They look at a channel that sounded great, then save it as that person's preset.

## Flow

1. `venue channel show --slot vox2`: find who was on that slot (from the last applied lineup), select the channel and take a screenshot.
2. `venue preset save --slot vox2`: overwrite that person's preset with spec 04.
3. Check the safety lock (source `remote`) and record the save in the action log.

## Notes

- The flow needs the last applied lineup, saved by spec 08 to `var/last-lineup.yaml`.
- The console must still be on and in Sunday's state. If its loaded show is not the expected one, warn before saving.

## Acceptance

- In dry-run, the full flow works.
- A live save over Tailscale on a non-service day works.
