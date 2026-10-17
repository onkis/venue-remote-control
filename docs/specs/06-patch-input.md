# 06: Patch Input

**Phase:** Crawl. **Package:** `internal/console`.

## Goal

`venue patch --channel <n> --input <stage input>` routes a stage input to an input channel from the Patchbay page. Channel presets do not store patching, so this needs its own step.

## Behavior

1. Before touching the console, check the catalog: the input must be allowed for the slot that owns the channel, and no other slot in the lineup can already use that input.
2. Open the Patchbay and go to the Inputs tab. Click the grid cell where the channel and the stage input cross.
3. Check that the cell now shows as assigned.

## Acceptance

- The validation rules have unit tests.
- Dry-run passes against the recorded screenshots.
- Live test: patch a spare channel to a spare input and check the assignment.

## Open

- Is the Patchbay grid big enough that we must scroll to reach some cells? Check this with the screenshots from spec 00.
