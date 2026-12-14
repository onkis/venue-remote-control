# 04: Channel Preset Save

**Phase:** Walk. **Package:** `internal/console`.

## Goal

`venue preset save --channel <n> --preset <name>` saves channel `n` as the named Input Channel Preset.

## Behavior

- **The preset exists:** right-click the preset name and choose **Overwrite**. No history is kept. This is Mike's decision.
- **The preset is new:** click **New** and type the name.
- After saving, check that the preset is in the list.

## Acceptance

- Dry-run passes against the recorded screenshots.
- Live test, part 1: save a test channel as `zz-test`. Change one setting on the channel. Load `zz-test` again and check the setting is restored.
- Live test, part 2: save over `zz-test` and check the overwrite worked. Then delete `zz-test`.
