# 03: Channel Preset Load

**Phase:** Walk. **Package:** `internal/console`.

## Goal

`venue preset load --channel <n> --preset <name>` loads an Input Channel Preset onto one input channel.

## Behavior (manual p. 54)

1. Select input channel `n` and go to the Inputs page.
2. Click the Channel Presets icon (the folder icon to the right of the routing indicator).
3. Choose the preset folder, if one is set in the catalog.
4. Select the preset by name, then press Enter to load it.
5. Check that the channel name on screen now matches the preset's channel name.

## Notes

- Loading a preset changes the live channel straight away. The caller (spec 08 or spec 12) decides when loading is safe.
- A loaded preset changes aux sends. Spec 07 restores the sends that are not on the whitelist.

## Acceptance

- Dry-run passes against the recorded screenshots.
- Live test: load a test preset onto a spare channel. Check that the name, gain and EQ changed.
