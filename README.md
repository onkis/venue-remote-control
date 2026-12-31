# Venue Remote Control

Venue Remote Control allows you to remote control your legacy (Venue 3) console with any device. It is one program, `venue serve`, that connects to the console and serves a touch mixer to any browser on your network: an iPad at the stage, a laptop in the balcony, a phone in the back row.

VENUE 3 consoles have no control API. What they do have is ECx Ethernet Control, which is a remote desktop of the console's own screen. Venue Remote Control reads that screen and works its mouse for you: it finds the meters, faders, mutes and names in the picture, and when you move a fader in the browser it moves the same fader on the console.

![The Mix view: channel strips with faders, mutes, solos and meters, tinted with channel colors](.github/assets/mix.png)

## What you get

- **Mix.** Faders, mutes, solos and pan for input channels and FX returns, with channel names read from the console.
- **Aux sends on faders.** Pick an aux and the faders become every channel's send to it, with ON and PRE.
- **Channel.** Tap a channel's name to open it on its own: its strip beside four sections, INPUT, EQ, COMP and GATE. The view follows whichever channel is selected on the console.
  - **Input.** Preamp gain, 48V, pad and polarity, the input delay, bus assigns, pan, and the direct out with its level.
  - **EQ.** A graph of the four-band EQ and high-pass filter. Drag a band to set its frequency and gain; Q, band in/out, shelf or bell, and EQ in/out are beside it.
  - **Comp and gate.** The channel's compressor/limiter and expander/gate: the curve, threshold, ratio, timing and side-chain filters, with a gain-reduction meter that moves while the section is open.
- **Channel colors.** Give a channel a color under CHANNEL > INPUT. It tints the channel's strip in every view and is kept on that device; the console does not see it.
- **Outputs.** Aux, group, matrix and VCA masters.
- **Meters.** Every strip's meter in one view, coloured as the console colours them, with clip shown when the console shows it.
- **Any device.** Plain HTML and JavaScript; nothing to install on the tablet. Add it to the home screen for a full-screen app.
- **A demo console.** `venue serve --demo` runs a pretend console, so you can try all of it without a VENUE.

![Aux sends on faders](.github/assets/sends.png)

![The Channel view's EQ section: one channel's strip beside its EQ graph, the Hi Mid band selected](.github/assets/channel.png)

![The Channel view's INPUT section: preamp, delay, direct out, bus assigns, pan and the color swatches](.github/assets/channel-input.png)

![The Channel view's COMP section: the compressor curve, gain-reduction meter and controls](.github/assets/channel-comp.png)

![The Channel view's GATE section](.github/assets/channel-gate.png)

![The Meters view](.github/assets/meters.png)

## Requirements

- An Avid VENUE console running VENUE 3 with ECx Ethernet Control turned on. It has been built and tested on one console only: a Profile with a Mix Rack, on VENUE 3.1.1.286. Other VENUE 3 versions and surfaces draw their screens differently and will need their own screen templates (see `assets/templates`).
- A computer on the same network as the console to run `venue` on (macOS or Linux).
- Go 1.27 or newer to build it.

## Install

Build it from source:

```
git clone https://github.com/onkis/venue-remote-control
cd venue-remote-control
go build -o bin/venue ./cmd/venue
```

The result is a single file with the web pages inside it. There is no Node toolchain and nothing else to copy.

## Use

Try it first without a console:

```
bin/venue serve --demo
```

Then open `http://localhost:8080`, or `http://<this computer's address>:8080` from a tablet.

For the real console, turn on ECx under Options > Interaction on the console and note its address and password. Copy `.env.example` to `.env`, fill those in, and run:

```
bin/venue serve               # serve the mixer on port 8080
bin/venue serve --read-only   # show the console, change nothing on it
bin/venue serve --addr :9000  # another port
```

**It uses the console's screen.** There is one screen, and the engineer at the console shares it with you. Meters, mutes, solos and fader positions are read without disturbing anything. Reading names and aux sends, and setting some values, selects channels and changes pages on that screen, where the engineer will see it happen. A click can be lost if someone is working the console's trackball at the same moment; the program checks the result and tries again.

**The first read.** The first time a page is shown the program selects each strip in turn to read its name and sends. That takes about half a minute and is remembered afterwards. `--no-name-sweep` turns it off.

**Safety.** Anyone who can open the page can move faders on a live console, and there are no accounts or passwords. Keep it on a network you trust, and use `--read-only` for a meter display.

Other commands help with setting up and looking around:

```
bin/venue screen grab -o screen.png   # save a picture of the console's screen
bin/venue show list                   # list the show files on Filing > Load
bin/venue --help
```

## Run it on TrueNAS SCALE

There is a container image for a NAS that can reach the console's network. Build and push it from a computer with Docker (set `IMAGE` to your own repository):

```
make image        # build for linux/amd64 and keep it locally
make image-demo   # try it: a pretend console on http://localhost:8080
make push         # build and push to Docker Hub
```

On TrueNAS, paste `deploy/truenas/compose.yaml` into Apps > Discover Apps > Install via YAML and fill in the console's address, its password, and a dataset for the app's files. The container runs as TrueNAS's `apps` user (568) and keeps what it has read in `/data`.

## If something does not work

- **It cannot connect.** Check `VENUE_VNC_ADDR` and that ECx is on. If the computer has a VPN running, the VPN may have taken the route to the console's network: set `VENUE_VNC_BIND` to the interface that reaches the console, such as `en0`.
- **"Meters paused".** The console is on a page with no channel strips, such as Plug-Ins or Filing. Meters resume when it returns to Inputs or Outputs.
- **Names read wrong, or as blanks.** The name reader knows the letters it has been taught. See `docs/specs/31-channel-names.md` for how to teach it more.
- **Nothing lines up.** Your console is probably on a different software version. `bin/venue screen grab` shows what the program sees.

## More

- [`docs/specs/README.md`](docs/specs/README.md): how it is built, one small spec per part, and what is still to come.
- [`docs/mixer-design.md`](docs/mixer-design.md): the design of the mixer.
- [`docs/spikes`](docs/spikes): what was measured on the console, and how fast it is.

Venue Remote Control is released under the MIT license. It is an independent project, not affiliated with or endorsed by Avid. VENUE is a trademark of Avid Technology, Inc.
