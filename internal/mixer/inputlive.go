package mixer

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"time"

	"github.com/onkis/venue-remote-control/internal/strip"
	"github.com/onkis/venue-remote-control/internal/vnc"
)

// The input section on the console (spec 48). It is read with the EQ
// block (readEQ publishes panelReading), and written as the EQ is:
// switches are clicked only while a fresh reading shows them wrong, and
// numbers are typed into their fields and read back.
//
// Not read: the source and the direct-out patch (dark text on a light
// box, which the field font does not know).

// inputControls lists what a reading of the input section says, by
// control id.
func inputControls(ch int, in strip.Input) map[string]any {
	out := map[string]any{
		InputID(ch, "input", "stereo"): in.Stereo,
		InputID(ch, "input", "phase"):  in.Phase,
		InputID(ch, "input", "guess"):  false, // a one-shot: never seen on
		InputID(ch, "delay", "on"):     in.DelayIn,
		InputID(ch, "direct", "on"):    in.Direct,
		InputID(ch, "bus", "lr"):       in.LR,
		InputID(ch, "bus", "cmono"):    in.CMono,
		InputID(ch, "bus", "stereo"):   in.StereoPan,
	}
	for i, on := range in.Groups {
		out[InputID(ch, "bus", strconv.Itoa(i+1))] = on
	}
	if in.HasPhantom {
		out[InputID(ch, "input", "phantom")] = in.Phantom
		out[InputID(ch, "input", "pad")] = in.Pad
	}
	number := func(id string, n strip.Number) {
		if n.OK {
			out[id] = n.Value
		}
	}
	number(InputID(ch, "input", "gain"), in.Gain)
	number(ID("in", ch, "pan"), in.Pan) // the balance, on a stereo channel
	number(InputID(ch, "input", "width"), in.Width)
	number(InputID(ch, "delay", "ms"), in.Delay)
	if in.Stereo {
		number(InputID(ch, "input", "offset"), in.Offset)
	}
	return out
}

// setInput makes one input-section control of input channel ch match
// want.
func (l *Live) setInput(t *Turn, id string, loc where, ch int, section, param string, want any) (string, error) {
	in := l.layout.Panel.Input
	if !in.Present() || l.fieldFont == nil {
		return "", fmt.Errorf("the input section is not built for this console version: %w", ErrNoWrites)
	}
	if section == "input" && param == "guess" {
		if want != true {
			return "false", nil // GUESS is a one-shot: there is nothing to switch off
		}
		return l.gainGuess(t, id, loc, ch)
	}
	if b, ok := want.(bool); ok {
		var led [2]int
		switch section + "." + param {
		case "input.phantom":
			led = in.Phantom
		case "input.pad":
			led = in.Pad
		case "input.phase":
			led = in.Phase
		case "direct.on":
			led = in.Direct
		case "bus.lr":
			led = in.LR
		case "bus.cmono":
			led = in.CMono
		case "bus.stereo":
			led = in.StereoPan
		case "delay.on":
			// The IN button is lit across its face; click its middle.
			return l.setPanelSwitch(t, id, loc, ch, image.Pt(in.DelayIn[0]+2, in.DelayIn[1]), "delay IN of "+id, b, "the panel does not show the delay")
		default:
			n, err := strconv.Atoi(param)
			if section != "bus" || err != nil || n < 1 || n > 8 {
				return "", fmt.Errorf("%s cannot be changed on the console: %w", id, ErrNoWrites)
			}
			led = in.Groups[n-1]
		}
		return l.setPanelSwitch(t, id, loc, ch, strip.Click(led), param+" switch of "+id, b,
			"the panel does not show this switch (a line input has no 48V or PAD)")
	}
	v := want.(float64)
	dB := func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) }
	dBNear := func(want, got float64) bool { return math.Abs(want-got) < 0.051 }
	switch section + "." + param {
	case "input.gain":
		return l.setPanelNumber(t, id, loc, ch, panelField{
			rect: func(cur map[string]any) image.Rectangle {
				return in.GainRect(cur[InputID(ch, "input", "stereo")] == true)
			},
			what: "gain", text: dB, shown: formatDB, near: dBNear,
			missing: "the panel does not show the gain",
		}, v)
	case "input.offset":
		return l.setPanelNumber(t, id, loc, ch, panelField{
			rect: func(cur map[string]any) image.Rectangle {
				if cur[InputID(ch, "input", "stereo")] != true {
					return image.Rectangle{}
				}
				return in.Fields()[2]
			},
			what: "right offset", text: dB, shown: formatDB, near: dBNear,
			missing: "only a stereo channel has a right offset",
		}, v)
	case "delay.ms":
		// The field takes and shows feet, to 0.1 ft.
		return l.setPanelNumber(t, id, loc, ch, panelField{
			rect: func(map[string]any) image.Rectangle { return in.Fields()[3] },
			what: "delay",
			text: func(ms float64) string { return strconv.FormatFloat(strip.MsToFeet(ms), 'f', 1, 64) },
			shown: func(ms float64) string {
				return strconv.FormatFloat(ms, 'f', 1, 64) + " ms (" + strconv.FormatFloat(strip.MsToFeet(ms), 'f', 1, 64) + " ft)"
			},
			near:    func(want, got float64) bool { return math.Abs(strip.MsToFeet(want)-strip.MsToFeet(got)) < 0.051 },
			missing: "the panel does not show the delay",
		}, v)
	case "input.width":
		return l.setPanelNumber(t, id, loc, ch, panelField{
			rect: func(cur map[string]any) image.Rectangle {
				if cur[InputID(ch, "input", "stereo")] != true {
					return image.Rectangle{}
				}
				return in.WidthBox()
			},
			what: "width", text: whole, shown: whole, near: wholeNear,
			missing: "only a stereo channel has a width",
		}, v)
	}
	return "", fmt.Errorf("%s cannot be changed on the console yet: %w", id, ErrNoWrites)
}

// whole formats pan and width as typed: "-35", "0", "100".
func whole(v float64) string { return strconv.Itoa(int(math.Round(v))) }

func wholeNear(want, got float64) bool { return math.Abs(want-got) < 0.5 }

// setPan types an input channel's pan (its balance, on a stereo
// channel) into the box under the Pan knob.
func (l *Live) setPan(t *Turn, id string, loc where, ch int, want float64) (string, error) {
	in := l.layout.Panel.Input
	if !in.Present() || l.fieldFont == nil {
		return "", fmt.Errorf("pan is not built for this console version: %w", ErrNoWrites)
	}
	return l.setPanelNumber(t, id, loc, ch, panelField{
		rect: func(cur map[string]any) image.Rectangle {
			return in.PanBox(cur[InputID(ch, "input", "stereo")] == true)
		},
		what: "pan", text: whole, shown: whole, near: wholeNear,
		missing: "the panel does not show the pan",
	}, want)
}

// gainGuess clicks GUESS once on channel ch. The console sets gain (and
// pad) at once; the reading that follows publishes what it chose.
func (l *Live) gainGuess(t *Turn, id string, loc where, ch int) (string, error) {
	cur, _, err := l.eqPanel(t, loc, StripID("in", ch), ch)
	if err != nil {
		return "", err
	}
	if _, ok := cur[InputID(ch, "input", "gain")]; !ok {
		return "", fmt.Errorf("the panel does not show the gain")
	}
	g := l.layout.Panel.Input.Guess
	if err := t.Screen().ClickAtWith("GUESS of "+id, image.Pt(g[0], g[1]), vnc.HoldFast); err != nil {
		return "", err
	}
	t.Session().PointerMove(l.layout.Panel.EQ.Park())
	l.tr.step("click")
	// Let the console apply it, then publish the panel as it now reads.
	select {
	case <-time.After(l.times.cell):
	case <-t.Context().Done():
		return "", t.Context().Err()
	}
	img, err := t.Refresh()
	if err != nil {
		return "", err
	}
	for cid, v := range l.panelReading(ch, img) {
		t.Set(cid, v, FromConsole)
	}
	t.Set(id, false, FromConsole)
	return "guessed", nil
}
