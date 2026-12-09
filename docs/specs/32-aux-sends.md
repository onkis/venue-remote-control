# 32: Aux Sends

**Phase:** Crawl. **Package:** `internal/mixer`, `internal/web`.

## Goal

`AUX SENDS` view: pick an aux, and the channel faders show and set each channel's send to it (sends on faders).

## Constraint

The console shows a channel's 16 sends only when that channel is selected (the Aux Sends panel in `inputs.png`). There is no screen that shows one aux across all channels. So filling this view costs one channel select per channel, and it changes the FOH screen's selected channel while it runs.

## Behavior

- **Read:** selecting an aux in the UI starts a sweep (as in spec 31) that reads that aux's send level, on/off and pre/post for each channel. Levels fill in as the sweep reaches them. Values are cached and marked with their age.
- **Send level reading** uses the numeric reader if spec 34 is done; until then it reads the encoder ring position, which is coarse, and says so in the UI.
- **Write:** select the channel, set the send (type the value, or drag the encoder; spec 20's findings decide), read back.
- **UI:** the purple wash from the design doc, the aux's name, and the aux master on the pinned strip (control added in spec 36; shown read-only until then).
- Any aux may be changed. There is no whitelist.

## Acceptance

- Dry-run test over recorded frames: a sweep for aux 3 returns the expected sends.
- `--demo`: switching between MIX and AUX SENDS swaps fader values and colours.
- On the console with Mike: set one send on a spare channel and confirm on the surface.
