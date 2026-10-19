# Spike 00: VNC Report

**Result: PASS (2026-10-18).** 20 of 20 cycles passed. The design holds.

## Connection

| Item | Value |
|------|-------|
| VENUE software | 3.1.1.286 |
| Console address | 192.168.111.190, **assigned by DHCP** (Options > Interaction). The FOH Mac reaches it over Wi-Fi at 192.168.111.x. |
| VNC port | 5900. Port 29292 is also open but sends nothing on connect. It may be VENUE Link, which is enabled. |
| RFB version | `RFB 003.006` (UltraVNC). The client handles it as 3.3. |
| Auth | Security type 2 (VNC DES). The password is in `.env`, which is git-ignored. |
| Desktop | `venueracka6924d`, 1024x768 |
| Native pixel format | 32 bpp, true colour, little-endian, RGB shifts 16/8/0 |
| Full screenshot | About 2.5–4.5 s with Raw encoding over Wi-Fi |

## Reliability run

Each cycle does the following: connect, read the tab strip, click Filing, check it, click Inputs, check it, disconnect.

- **20/20 passed.** Average 3.1 s per cycle, mostly connecting plus the first full read.
- Time until a click shows on screen: min 67 ms, median 96 ms, max 635 ms.

## Lessons for the driver (spec 01)

1. **Use incremental update requests to check results.** UltraVNC answers non-incremental requests from a cached copy of the screen, so the change never appears. Incremental requests return it in about 100 ms. This cost one failed 20-cycle run (0/20) before it was found.
2. **Use slow clicks.** The working sequence is: move next to the target, move onto it, press, release, holding each state for 150 ms. Note: a fast click was never proven to fail. The early "click ignored" result was really the stale-screen problem from lesson 1.
3. A **new connection** always gets a fresh full screen, so connecting once per job is a safe default.
4. Connect in **shared mode** (shared flag = 1) so a person using another viewer is not disconnected.

## Hand-rolled client

`spike/vnc/main.go` is about 300 lines of standard-library Go. No third-party library is needed.

## What the screens show

All screens are in `testdata/screens/3.1.1.286/`.

- **inputs.png:** the Inputs page. Channel name, `Ch N: Stage X` patch indicator, preset folder icon at about (265,118).
- **channel-presets.png:** the window titled "D-Show Input Channel".
  - Folder shown: `Factory Presets`.
  - It **already holds per-person presets**: Acoustic, Acoustic_1, Bass, E Guitar, Godwin, HandHeld, josh, Justin, Justin_1, Kick test...
  - Buttons: NEW and CANCEL. **Clicking a name previews it on the live channel. Never click a name except to load on purpose.**
- **filing-load.png / filing-save.png:** Show Folders (Andy Ortiz Setup, **Baseline**, Demo Shows, Nate Stuff, Services, Stephen Stay Out, Stephen's Mixes, You can come in and do whatever).
  - The Baseline folder holds dated shows (`Baseline 10.18.26`, `Baseline 10.16.26`, `Baseline 6.5.25`, ...) and `Member Meeting`.
  - The LOAD button is at about (467,693).
- **patchbay.png:** the Inputs > Stage grid. Channel rows run down, stage inputs run across.
  - **It scrolls both ways.** Only inputs 15–46 and about 20 channel rows are visible at once.
  - There is also a "source → destination" text field above the grid, which might allow patching without scrolling (check in spec 06).
- **options.png:** the Interaction tab. Enable Remote Control is on (status Connected). VENUE Link is enabled. The IP address comes from DHCP.

## Follow-ups

- **Reserve 192.168.111.190 for the console** in the router's DHCP settings, or set it static. Otherwise the address can change and the system loses the console.
- **Snapshots** per song key (`012 Key A`, ...) are in use. Spec 08 must work alongside them.
- **Aux sends** are mostly effects and subs. They feed the spec 07 whitelist.
- **VENUE Standalone** as a development target was not checked. Real-console testing turned out to be safe and fast, so this is now optional.
