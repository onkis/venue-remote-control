# 29: MIX View

**Phase:** Crawl. **Package:** `internal/web/static`.

## Goal

The main mixing screen: a scrolling bay of channel strips and a pinned master strip, laid out as in `docs/mixer-design.md` §4. Built and tuned against `--demo`; it drives the console once spec 30 lands.

## Behavior

- **Strip**, top to bottom: dB readout, pan slider, mute, solo, fader beside a live meter, scribble strip (number and name; the number alone until spec 31).
- **Fader:** `PointerEvent` with pointer capture and `touch-action: none`. Several faders can be moved at once. Double-tap sets 0 dB. A `FINE` toggle scales movement.
- **Sending:** while a finger is down, the latest value is sent at a fixed interval, and once more on release. The fader shows the finger's value while held and the console's value otherwise (the echo rule in spec 26).
- **Honest values:** when the server reports a fader's resolution as coarse (spec 24), the readout shows `≈`. An unacknowledged change shows a pending mark on the strip.
- **Banks:** drawer buttons scroll the bay to `1–8` … `33–40`, `FX`. Swiping the scribble row scrolls.
- **Master strip:** pinned right, shows Main L-R.
- **Mute and solo** buttons show console state, and a pending state until acknowledged.

## Status (2026-12-09): built; checked in headless Chrome with touch events. The iPad is Mike's to check.

## As built

- **Files:** `mix.js` (the view), `fader.js` (scale and formatting), `controls.js` (what the UI knows and has asked for). `MIX` is the first tab and the default; the view is remembered in the address (`#mix`, `#meters`).
- **Strips** are DOM, one small canvas each for the meter. The bay shows every strip that has a fader: inputs, FX, then auxes, PQs, matrixes, groups and VCAs, 112 px wide (86 px on a phone). The master is pinned right with the main left and right meters.
- **Fader scale (the UI's own):** marks `+12, +6, 0, -5, -10, -20, -40, ∞` evenly spaced, linear in dB between marks; below -40 the last stretch runs to -90 and the very bottom is off. Values are tenths of a dB.
- **Dragging is relative:** the cap moves by the finger's travel from where it was and never jumps to the finger. `FINE` (top bar) divides movement by four. A second tap within 0.32 s sets 0 dB (centre for pan).
- **Several faders at once:** each control captures its own pointer. Faders and pans have `touch-action: none`; the rest of the bay scrolls sideways natively.
- **Sending:** the first movement is sent at once, then the newest value every 100 ms while held, then the final value on release if it was not already sent. 100 ms is my choice: three sends per demo write, and the server supersedes the ones it cannot keep up with.
- **Which value shows:** the user's while held and until the server answers their last request; the console's otherwise. Answers to older requests are ignored. An error puts the console's value back and shows the message in the banner. A request unanswered for 10 s stops being pending.
- **Pending mark:** a yellow dot on the readout, and a dashed outline on a mute or solo button, until the server answers.
- **Honest values:** a fader value read from the console's on-screen fader carries `approx` (new field on a control) and shows as `≈-8.1`. A value the server wrote, or the demo's, shows without it.
- **Read-only consoles:** `hello` has a new `read_only` flag, true for the real console until spec 30. The view then shows everything and moves nothing, and the badge says `LIVE · READ ONLY`.
- **Banks:** in `MIX` the drawer's bank buttons scroll the bay to the bank; in `METERS` they still show one bank alone.
- **Scribble strip:** number and name (the demo has names; the real console shows numbers until spec 31). Tapping it does nothing yet; `EDIT` is spec 35.

### Server change: no stale value after the final ack

With a slow console, a value kept back during a drag could reach the client after the ack of its final set, and the fader would jump back for a moment. The server now remembers when each client's set for a control was acknowledged and does not send that client anything stamped earlier. A Go test drags against a slow demo and fails if any other value follows the final ack.

### Known gaps

- On the real console, output strips appear only after the console has shown its Outputs page once, and their values go out of date while it shows Inputs. Nothing marks them as old yet.
- The real console's master strip has meters only: the main fader is not read yet.
- The whole show's strips are in the DOM (78 in the demo). Only meters on screen are redrawn.

## Checked (headless Chrome, real touch events through its debugging protocol)

- Two fingers on two faders: both moved together; neither the bay nor the page scrolled.
- After release at 300 ms and at 1 s demo latency: each fader held the released value with its pending mark, then confirmed. No jump back.
- Double-tap set 0 dB. Mute showed at once with a pending mark and confirmed. `FINE`: 60 px of finger moved the cap 14 px.
- The `FX` bank button scrolled FX 1 to the left edge. Switching to `METERS` and back works.
- Real console, read-only: 46 strips with `≈` values matching the console's faders; after showing the Outputs page the output strips appeared.
- 28 JS tests pass in the browser page and under node.

## Not checked

- iPad Safari, desktop Safari, a real finger. A first browser run found a bug the unit tests could not (timers called with the wrong receiver), so expect that a real iPad may find more.

## Acceptance

- `--demo` on iPad Safari: two faders move at once; dragging a fader never scrolls the page; bank buttons scroll. Mike checks by hand.
- Browser unit tests: fader position to dB and back (the UI's own scale), the send throttle, and the echo-hold logic.
- With `--demo-latency` raised to 1 s the UI stays usable: no jumping back under the finger.
