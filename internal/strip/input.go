package strip

import (
	"image"
	"strings"

	"github.com/onkis/venue-remote-control/internal/text"
)

// FeetPerMs is the console's delay unit: it shows delay in feet (a
// console-wide setting on the reference console), 250 ms as "282.5 f".
const FeetPerMs = 1.13

// InputLayout locates the Input, Bus Assign and Direct Out blocks of an
// input channel's panel (spec 48). Fields are [x0, y0, x1, y1], placed
// around their text as the EQ fields are. Switches are given by a point
// on their LED, at the left of the button: grey while off, coloured
// (red, green or orange) while on.
type InputLayout struct {
	// Gain is the gain field of a mono channel; StereoGain that of a
	// stereo channel, which moves it right of its knob to make room for
	// RIGHT OFFSET.
	Gain       [4]int `json:"gain"`
	StereoGain [4]int `json:"stereo_gain"`
	Offset     [4]int `json:"offset"`
	// Delay shows feet ("282.5 f").
	Delay [4]int `json:"delay"`
	// StereoMark is a point inside the RIGHT OFFSET field: dark navy on
	// a stereo channel, the panel's slate where a mono channel has none.
	StereoMark [2]int `json:"stereo_mark"`
	// Phantom is the 48V LED. Where the channel has no 48V (a line
	// input) the point shows the panel's slate.
	Phantom [2]int `json:"phantom"`
	Pad     [2]int `json:"pad"`
	// Guess is a point on the GUESS button, a one-shot with no light.
	Guess [2]int `json:"guess"`
	Phase [2]int `json:"phase"`
	// DelayIn is a point on the delay IN button's face: near white
	// while the delay is in.
	DelayIn [2]int    `json:"delay_in"`
	Direct  [2]int    `json:"direct"`
	LR      [2]int    `json:"lr"`
	CMono   [2]int    `json:"cmono"`
	Groups  [8][2]int `json:"groups"`
	// StereoPan is the STEREO PAN LED, orange while on.
	StereoPan [2]int `json:"stereo_pan"`
	// Pan is the box under a mono channel's Pan knob ("<0>", "<100",
	// "100>"); Balance the same box on a stereo channel, which moves
	// left to make room for Width ("Mono", "Stereo", "RvrStr", "+50").
	Pan     [4]int `json:"pan"`
	Balance [4]int `json:"balance"`
	Width   [4]int `json:"width"`
}

// Input is the input section of the panel as read.
type Input struct {
	// Stereo is a stereo channel; HasPhantom one with 48V and PAD (an
	// analog stage input).
	Stereo, HasPhantom bool
	// Gain and Offset in dB; Delay in ms (the console shows feet).
	Gain, Offset, Delay                  Number
	Phantom, Pad, Phase, DelayIn, Direct bool
	LR, CMono, StereoPan                 bool
	Groups                               [8]bool
	// Pan runs from -100 (left) to 100 (right); on a stereo channel it
	// is the balance. Width (stereo) runs from -100 (RvrStr) through 0
	// (Mono) to 100 (Stereo).
	Pan, Width Number
}

// Present reports whether the layout has an input section.
func (l InputLayout) Present() bool { return l.Gain != [4]int{} }

// ledOn reports whether a switch's LED is lit: a strongly coloured
// pixel. Unlit LEDs are grey (all channels within a few levels).
func ledOn(img *image.RGBA, p [2]int) bool {
	c := img.RGBAAt(p[0], p[1])
	hi := max(c.R, c.G, c.B)
	lo := min(c.R, c.G, c.B)
	return int(hi)-int(lo) > 90
}

// slate reports whether p shows the panel's own blue-grey background,
// not a button.
func slate(img *image.RGBA, p [2]int) bool {
	c := img.RGBAAt(p[0], p[1])
	return int(c.B)-int(c.R) > 18 && luminance(img, p) > 120
}

// IsStereo reports whether the panel shows a stereo channel.
func (l InputLayout) IsStereo(img *image.RGBA) bool {
	return luminance(img, l.StereoMark) < 80
}

// GainRect is the gain field, which sits in a different place on a
// stereo channel.
func (l InputLayout) GainRect(stereo bool) image.Rectangle {
	if stereo {
		return rect(l.StereoGain)
	}
	return rect(l.Gain)
}

// Read returns the input section of the panel in img.
func (l InputLayout) Read(img *image.RGBA, font *text.Font) Input {
	in := Input{Stereo: l.IsStereo(img)}
	in.HasPhantom = !in.Stereo && !slate(img, l.Phantom)
	in.Gain = readNumber(img, font, l.GainRect(in.Stereo), gainText)
	if in.Stereo {
		in.Offset = readNumber(img, font, rect(l.Offset), gainText)
	}
	in.Delay = readNumber(img, font, rect(l.Delay), feetText)
	if in.Delay.OK {
		in.Delay.Value = FeetToMs(in.Delay.Value)
	}
	if in.HasPhantom {
		in.Phantom, in.Pad = ledOn(img, l.Phantom), ledOn(img, l.Pad)
	}
	in.Phase = ledOn(img, l.Phase)
	in.DelayIn = lit(img, l.DelayIn)
	in.Direct = ledOn(img, l.Direct)
	in.LR, in.CMono, in.StereoPan = ledOn(img, l.LR), ledOn(img, l.CMono), ledOn(img, l.StereoPan)
	for i, p := range l.Groups {
		in.Groups[i] = ledOn(img, p)
	}
	in.Pan = readNumber(img, font, l.PanRect(in.Stereo), panText)
	if in.Stereo {
		in.Width = readNumber(img, font, rect(l.Width), widthText)
	}
	return in
}

// PanRect is the pan box, or the balance box on a stereo channel.
func (l InputLayout) PanRect(stereo bool) image.Rectangle {
	if stereo {
		return rect(l.Balance)
	}
	return rect(l.Pan)
}

// PanBox and WidthBox are the pan (or balance) and width boxes as a
// box to click and type into. FieldOpen looks three columns left of
// the rectangle for the white border of an open box: the width box's
// border is four columns left of its text rectangle, the balance box's
// two, so each is moved by one.
func (l InputLayout) PanBox(stereo bool) image.Rectangle {
	if stereo {
		r := rect(l.Balance)
		r.Min.X++
		return r
	}
	return rect(l.Pan)
}

func (l InputLayout) WidthBox() image.Rectangle {
	r := rect(l.Width)
	r.Min.X--
	return r
}

// panText parses the pan box: "<0>" is centre, "<35" left, "35>" right.
func panText(s string) (float64, bool) {
	if s == "<0>" {
		return 0, true
	}
	sign := 1.0
	if n, ok := strings.CutPrefix(s, "<"); ok {
		s, sign = n, -1
	} else if n, ok := strings.CutSuffix(s, ">"); ok {
		s = n
	} else {
		return 0, false
	}
	v, ok := decimal(s, 0)
	if !ok || v == 0 || v > 100 {
		return 0, false
	}
	return sign * v, true
}

// widthText parses the width box: "Mono", "Stereo", "RvrStr", "+50",
// "-50".
func widthText(s string) (float64, bool) {
	switch s {
	case "Mono":
		return 0, true
	case "Stereo":
		return 100, true
	case "RvrStr":
		return -100, true
	}
	if s == "" {
		return 0, false
	}
	sign := 1.0
	switch s[0] {
	case '+':
	case '-':
		sign = -1
	default:
		return 0, false
	}
	v, ok := decimal(s[1:], 0)
	return sign * v, ok && v > 0 && v < 100
}

// FeetToMs converts the delay field's feet to ms, to 0.01 ms.
func FeetToMs(ft float64) float64 { return float64(int(ft/FeetPerMs*100+0.5)) / 100 }

// MsToFeet converts ms to the feet the delay field takes, to 0.1 ft.
func MsToFeet(ms float64) float64 { return float64(int(ms*FeetPerMs*10+0.5)) / 10 }

// feetText parses the delay field: "0.0 f", "282.5 f".
func feetText(s string) (float64, bool) {
	s, found := strings.CutSuffix(s, "f")
	if !found {
		return 0, false
	}
	return decimal(s, 1)
}

// Fields lists every number field of the section.
func (l InputLayout) Fields() []image.Rectangle {
	return []image.Rectangle{rect(l.Gain), rect(l.StereoGain), rect(l.Offset), rect(l.Delay), rect(l.Pan), l.PanBox(true), l.WidthBox()}
}

// Click is the point to click on a switch given by its LED point: the
// middle of the button.
func Click(led [2]int) image.Point { return image.Pt(led[0]+8, led[1]) }
