# 00: VNC Spike (Gate)

**Phase:** Walk. **Type:** a throwaway spike. Its output is a report, not production code.

## Why

All control goes through ECx, and ECx is VNC. If we cannot connect and click reliably, stop the project and change the design.

## Do

1. Connect the FOH Mac to the ECx port with a wired cable. Set the IP addresses as described in manual ch. 30. Enable remote operation on the console.
2. Write a minimal Go program under `spike/vnc/`. It must:
   - Try an existing Go RFB client library first. If that fails, use a hand-rolled RFB 3.3/3.8 client with Raw encoding and VNC DES auth.
   - Connect to the console and print the server version, the security types, the framebuffer size and the pixel format.
   - Save a full screenshot as a PNG.
   - Send one harmless click, for example open the Options page and then go back to the previous page. Save a second screenshot to confirm the click worked.
3. Capture a screenshot of each page we need:
   - Filing (Load tab).
   - Inputs, with a channel selected.
   - The Channel Presets window.
   - Patchbay (Inputs).
   - Options > System, for the software version.
4. Run connect + click + verify 20 times. Record the success rate and the latency.
5. Check whether VENUE Standalone exists for this software version and can be driven over VNC. If it can, use it as the development target.

## Output

- `docs/spikes/00-vnc-report.md`. Record:
  - The VENUE software version.
  - The screen resolution.
  - The RFB version and auth method.
  - The library you chose, or the reason you wrote your own client.
  - The success rate.
  - Any surprises.
- The screenshots, saved to `testdata/screens/<version>/`.

## Pass / fail

- **Pass:** at least 19 of 20 cycles succeed, and no cycle leaves the console in an unexpected state.
- **Fail:** stop and bring the findings to Mike before you start spec 01.
