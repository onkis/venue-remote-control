package mixer

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Input-section controls of an input channel (draft for specs 34/35):
//
//	in.N.input.gain                dB
//	in.N.input.phantom             bool: 48V
//	in.N.input.pad                 bool
//	in.N.input.phase               bool: polarity inverted (the left side only, on a stereo channel)
//	in.N.input.guess               bool: Gain Guess; setting it true sets gain (and pad) at once, then it reads false
//	in.N.input.source              read-only: the input it is patched from, "Stage 35"
//	in.N.input.stereo              read-only bool: a stereo channel
//	in.N.input.offset              dB: a stereo channel's RIGHT OFFSET
//	in.N.input.width               a stereo channel's width: 0 is Mono
//	in.N.delay.ms                  ms
//	in.N.delay.on                  bool
//	in.N.direct.on                 bool
//	in.N.direct.patch              read-only: the output it is patched to, "S 24"
//	in.N.direct.level              dB, as a fader (spec 51)
//	in.N.direct.read               bool: a one-shot; true reads the level off the console, then it reads false
//	in.N.bus.lr, in.N.bus.cmono    bool
//	in.N.bus.1 … in.N.bus.8        bool: the groups
//	in.N.bus.stereo                bool: STEREO PAN (the groups follow the pan)
//
// A stereo channel has offset and width, and its pan control is the
// balance. 48V and PAD exist only on an analog stage input, a
// microphone preamp: a line input in the FOH rack has neither, mono or
// stereo.
//
// The ranges are the VENUE Profile Guide's (chapter 7): mic inputs have
// +10 to +60 dB of gain, analog line and digital inputs -20 to +18 dB;
// Right Offset is -20 to +20 dB; delay is 0 to 250 ms. A value is
// checked here against the widest range; the console keeps each input
// to its own. Width runs from full L-R through mono (the centre) to
// full reversed L-R; its numbers here, -100 to 100, are this program's,
// since the console shows only its pointer and "Mono".
//
// Only the demo has them for now: the console's fields are not read
// yet, so the live console refuses them.
const (
	MicGainMin   = 10.0
	LineGainMax  = 18.0
	InputGainMin = -20.0
	InputGainMax = 60.0
	DelayMax     = 250.0
	OffsetMax    = 20.0
	WidthMin     = -100.0
	WidthMax     = 100.0
)

// InputID builds an input-section control id: InputID(6, "bus", "lr")
// is "in.6.bus.lr".
func InputID(ch int, section, param string) string {
	return "in." + strconv.Itoa(ch) + "." + section + "." + param
}

// ParseInput splits an input-section control id. ok is false for any
// other id.
func ParseInput(id string) (ch int, section, param string, ok bool) {
	p := strings.Split(id, ".")
	if len(p) != 4 || p[0] != "in" {
		return 0, "", "", false
	}
	ch, err := strconv.Atoi(p[1])
	if err != nil || ch < 1 || ch > Groups["in"] || strconv.Itoa(ch) != p[1] {
		return 0, "", "", false
	}
	section, param = p[2], p[3]
	known := false
	switch section {
	case "input":
		switch param {
		case "gain", "phantom", "pad", "phase", "guess", "source", "stereo", "offset", "width":
			known = true
		}
	case "delay":
		known = param == "ms" || param == "on"
	case "direct":
		known = param == "on" || param == "patch" || param == "level" || param == "read"
	case "bus":
		if param == "lr" || param == "cmono" || param == "stereo" {
			known = true
		} else if n, err := strconv.Atoi(param); err == nil && n >= 1 && n <= Groups["group"] && strconv.Itoa(n) == param {
			known = true
		}
	}
	if !known {
		return 0, "", "", false
	}
	return ch, section, param, true
}

// checkInput checks a value for an input-section control, and rounds a
// number as the console shows it.
func checkInput(id string, ch int, section, param string, value any) (any, error) {
	if param == "patch" || param == "source" || (section == "input" && param == "stereo") {
		return nil, fmt.Errorf("%s: %w", id, ErrReadOnly)
	}
	if section == "direct" && param == "level" {
		// As a fader: -inf to +12 dB (spec 51).
		return CheckValue(StripID("in", ch)+".fader", value)
	}
	if !(param == "gain" || param == "ms" || param == "offset" || param == "width") {
		b, ok := value.(bool)
		if !ok {
			return nil, fmt.Errorf("%s: want true or false, got %v", id, value)
		}
		return b, nil
	}
	f, ok := number(value)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil, fmt.Errorf("%s: want a number, got %v", id, value)
	}
	if param == "gain" {
		if f < InputGainMin || f > InputGainMax {
			return nil, fmt.Errorf("%s: %v dB is outside +%v to +%v", id, f, InputGainMin, InputGainMax)
		}
		return math.Round(f*10) / 10, nil
	}
	switch param {
	case "offset":
		if f < -OffsetMax || f > OffsetMax {
			return nil, fmt.Errorf("%s: %v dB is outside -%v to +%v", id, f, OffsetMax, OffsetMax)
		}
		return math.Round(f*10) / 10, nil
	case "width":
		if f < WidthMin || f > WidthMax {
			return nil, fmt.Errorf("%s: width %v is outside %v to %v", id, f, WidthMin, WidthMax)
		}
		return math.Round(f), nil
	}
	if f < 0 || f > DelayMax {
		return nil, fmt.Errorf("%s: %v ms is outside 0 to %v", id, f, DelayMax)
	}
	return math.Round(f*10) / 10, nil
}

// demoStereo are the pretend show's stereo channels, both line inputs in
// the FOH rack, as Ipod is on the reference console.
var demoStereo = map[int]string{16: "FOHAnalg1-2", 28: "FOHAnalg5-6"}

// demoInput is the pretend show's input section for channel ch.
func demoInput(ch int) map[string]any {
	gain := 20 + float64((ch*7)%30)
	src, stereo := demoStereo[ch]
	if !stereo {
		src = "Stage " + strconv.Itoa(ch)
	}
	out := map[string]any{
		InputID(ch, "input", "gain"):   gain,
		InputID(ch, "input", "phase"):  ch == 2,
		InputID(ch, "input", "guess"):  false,
		InputID(ch, "input", "source"): src,
		InputID(ch, "input", "stereo"): stereo,
		InputID(ch, "delay", "ms"):     0.0,
		InputID(ch, "delay", "on"):     false,
		InputID(ch, "direct", "on"):    ch <= 24,
		InputID(ch, "direct", "patch"): "S " + strconv.Itoa(ch),
		InputID(ch, "direct", "level"): 0.0,
		InputID(ch, "direct", "read"):  false,
		InputID(ch, "bus", "lr"):       ch < 33 || ch > 35,
		InputID(ch, "bus", "cmono"):    false,
		InputID(ch, "bus", "stereo"):   false,
	}
	if stereo {
		out[InputID(ch, "input", "gain")] = 5.4 // as Ipod on the reference console
		out[InputID(ch, "input", "offset")] = 0.0
		out[InputID(ch, "input", "width")] = 0.0 // summed to mono, as Ipod is
		out[InputID(ch, "direct", "patch")] = "" // not patched: the console shows "-"
	} else {
		out[InputID(ch, "input", "phantom")] = ch%8 == 3 || ch%8 == 6 || ch%8 == 7 // condensers
		out[InputID(ch, "input", "pad")] = ch >= 36
	}
	if ch == 9 {
		out[InputID(ch, "delay", "ms")], out[InputID(ch, "delay", "on")] = 4.2, true
	}
	for g := 1; g <= Groups["group"]; g++ {
		out[InputID(ch, "bus", strconv.Itoa(g))] = (ch <= 8 && g == 1) || (ch >= 9 && ch <= 10 && g == 2) || (ch >= 17 && ch <= 24 && g == 5)
	}
	return out
}

// gainGuess is the demo's Gain Guess on channel ch: a mic input lands
// on +32 dB without the pad, a line input on +4 dB. GUESS is a
// one-shot on the console, so it goes back off.
func (d *Demo) gainGuess(ch int) {
	gain := 32.0
	if _, mic := d.get(InputID(ch, "input", "phantom")); mic {
		d.set(InputID(ch, "input", "pad"), false, FromConsole)
	} else {
		gain = 4.0
	}
	d.set(InputID(ch, "input", "gain"), gain, FromConsole)
	d.set(InputID(ch, "input", "guess"), false, FromConsole)
}
