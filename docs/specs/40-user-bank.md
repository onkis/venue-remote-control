# 40: USER Bank in the MIX View

**Phase:** Crawl. **Package:** `internal/web` (browser files only).

## Goal

A USER button under the drawer's bank buttons that shows only the faders the operator picked, e.g. on Inputs: Electric, Leader, Vox2, Pastor2. The MIX view otherwise shows every fader of the console page in one scrolling bay.

## Behavior

- In MIX, with the console on its Inputs or Outputs page, the drawer has a row under the bank buttons: `USER` (lit when on) and `EDIT`.
- **USER on:** the bay holds only the picked strips of this page, in console order. Faders, mutes, solos, pan and meters work as before. **USER off:** the whole page.
- **EDIT** opens a picker: this page's strips as toggle buttons under bank headings, each with its number and name (`5 Tom 2`). A tap toggles and saves at once. `CLEAR` empties the bank and turns USER off. `DONE`, Esc or a tap outside closes.
- **Closing the picker with strips picked turns USER on.**
- Tapping USER while its bank is empty opens the picker.
- Tapping a console bank button while USER is on turns USER off and scrolls to that bank.
- Each page has its own bank and its own on/off state. Switching the console page switches both, and closes an open picker.
- With USER on, the Outputs page does not jump to the VCAs.
- A picked channel the show does not have is left out of the bay but stays saved.
- AUX SENDS and METERS have no USER row and show every strip.

## How it is kept

- In the browser's `localStorage`, key `userbank.inputs` or `userbank.outputs`, as `{ "on": true, "ids": ["in.5", "in.12"] }`. Each device has its own.
- Strips are kept by id (kind and number), so a show that moves a name to another channel does not move the bank.
- Missing or damaged data gives an empty bank. If the browser refuses storage, the bank lasts until the page is closed.

## Code

- `static/userbank.js`: `loadBank`, `saveBank`, `pick`, `toggle`. Pure, tested in `meters.test.js`.
- `static/mix.js`: `MixView.user`, `userOn`, `userBank`, `setUser`, `setUserIds`. `rebuild` groups the whole page for the drawer and fills the bay from `pick` when USER is on.
- `static/app.js`: `renderUserBank` (the drawer row) and `openPicker`.
- `static/index.html`: `<dialog id="user-picker">`.
- No Go change and no protocol change.

## Decisions

Mike's (2026-12-16):

- Saved on this device, not on the server.
- One USER bank per page.
- MIX view only.
- The bank follows the channel number, not the name.

Claude's (change if wrong):

- Console order, not the order picked.
- EDIT is a second button beside USER.
- USER on/off is remembered per page across reloads.
- A console bank button turns USER off.
- Closing the picker with strips picked turns USER on. This was not in the approved plan; it saves a tap after every edit.

## Status (2026-12-16): built, tested in the demo. Not yet tried on the iPad or the console.

- `go test ./internal/web`: `pick` keeps console order and drops unknown strips; `toggle`; save and load per page; damaged data and refused storage give an empty bank.
- `venue serve --demo` in headless Chrome, 1180 x 820:
  - Picked channels 12, 5, 30 and FX 2; the bay showed 5, 12, 30, FX 2. A mute on channel 5 took. A reload kept the bank and USER on.
  - `CH 9–16` turned USER off and scrolled the full bay.
  - Outputs had its own empty bank; picking AUX 3 and VCA 1 showed those two, unscrolled. CLEAR gave the full page back.
  - AUX SENDS showed all 38 channels and no USER row; METERS had no USER row; MIX afterwards still showed the USER bank.
- At 390 x 844 the picker fits the screen and scrolls, and closing it closes the drawer.

## To check (Mike)

- iPad Safari: the picker's buttons are easy to hit and the list scrolls with one finger.
- On the console: names show in the picker after READ NAMES; a channel the show lacks is left out.
