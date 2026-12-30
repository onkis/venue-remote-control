package strip

import (
	"image"
	"strings"

	"github.com/onkis/venue-remote-control/internal/text"
)

// The Comp/Lim and Exp/Gate blocks of an input channel's panel and the
// side-chain block beside them (specs 49 and 50, captured 2026-12-30).
//
// Each block has an IN switch (an LED, green when in), a segment meter
// and six number fields. A block that is out shows its fields dimmer;
// the font reads both. The side-chain block is tabbed: C/L Sidechain
// or E/G Sidechain is in front, never both, and a processor's key is
// read only while its tab is in front. The two tabs lay out their
// filters, LISTEN (not read: spec 49) and KEY IN alike; the E/G tab adds the key source
// and pickoff menus (dark text on a light box, not read).

// DynLayout locates the dynamics blocks.
type DynLayout struct {
	Comp DynBlockLayout `json:"comp"`
	Gate DynBlockLayout `json:"gate"`
	// CompKey is the C/L Sidechain tab and GateKey the E/G one.
	CompKey KeyLayout `json:"comp_key"`
	GateKey KeyLayout `json:"gate_key"`
}

// DynBlockLayout locates one processor's block.
type DynBlockLayout struct {
	On [2]int `json:"on"` // the IN switch's LED
	// Fields are the number fields by parameter: threshold, attack,
	// release, ratio, then knee and gain (comp) or hold and range (gate).
	Fields map[string][4]int `json:"fields"`
	// Meter is the rightmost (0 dB) segment of the meter's row; the
	// others are MeterPitch pixels apart to its left.
	Meter [2]int `json:"meter"`
	// Scale is the meter's reading, in dB of gain reduction, at each
	// count of lit segments, between which it is interpolated.
	Scale [][2]float64 `json:"scale"`
}

// KeyLayout locates one tab of the side-chain block.
type KeyLayout struct {
	// Tab is a point on this tab's label and Other one on the other
	// tab's: the tab in front shows the panel's slate, the one behind
	// is dark.
	Tab   [2]int `json:"tab"`
	Other [2]int `json:"other"`
	LPF   [4]int `json:"lpf"`
	HPF   [4]int `json:"hpf"`
	// LPFIn and HPFIn are points on the faces of the filters' IN
	// buttons, which light up when in; KeyIn is the KEY IN LED.
	LPFIn [2]int `json:"lpf_in"`
	HPFIn [2]int `json:"hpf_in"`
	KeyIn [2]int `json:"key_in"`
}

// MeterPitch is the spacing of the dynamics meters' segments, and
// MeterSegments how many there are.
const (
	MeterPitch    = 3
	MeterSegments = 35
)

// Dyn is one processor's block as the panel shows it.
type Dyn struct {
	On     bool
	Params map[string]Number
	// GR is the meter's reading in dB, from the count of lit segments.
	GR float64
}

// Key is the side-chain tab of a processor.
type Key struct {
	Front        bool // the tab is in front; nothing else is read if not
	LPF, HPF     Number
	LPFOn, HPFOn bool
	KeyOn        bool
}

// Present reports whether the layout has the dynamics blocks.
func (l DynLayout) Present() bool { return len(l.Comp.Fields) > 0 }

// Read returns one processor's block.
func (b DynBlockLayout) Read(img *image.RGBA, font *text.Font) Dyn {
	d := Dyn{On: ledOn(img, b.On), Params: map[string]Number{}}
	for param, r := range b.Fields {
		d.Params[param] = readNumber(img, font, rect(r), dynParser(param))
	}
	d.GR = b.MeterDB(b.LitSegments(img))
	return d
}

// LitSegments counts the meter's lit segments. A lit segment is bright
// green, yellow or red; an unlit one a dim shade of the same.
func (b DynBlockLayout) LitSegments(img *image.RGBA) int {
	n := 0
	for k := range MeterSegments {
		c := img.RGBAAt(b.Meter[0]-k*MeterPitch, b.Meter[1])
		if max(c.R, c.G, c.B) > 150 {
			n++
		}
	}
	return n
}

// MeterDB is the meter's reading for n lit segments.
func (b DynBlockLayout) MeterDB(n int) float64 {
	s := b.Scale
	if len(s) == 0 || float64(n) <= s[0][0] {
		return 0
	}
	for i := 1; i < len(s); i++ {
		if float64(n) <= s[i][0] {
			f := (float64(n) - s[i-1][0]) / (s[i][0] - s[i-1][0])
			return s[i-1][1] + f*(s[i][1]-s[i-1][1])
		}
	}
	return s[len(s)-1][1]
}

// Field is the rectangle of one parameter's field ("" if none).
func (b DynBlockLayout) Field(param string) image.Rectangle {
	r, ok := b.Fields[param]
	if !ok {
		return image.Rectangle{}
	}
	return rect(r)
}

// OnClick is where to click the IN switch: on the button, right of its
// LED.
func (b DynBlockLayout) OnClick() image.Point { return image.Pt(b.On[0]+8, b.On[1]) }

// InFront reports whether this side-chain tab is in front.
// The tabs are shaded top to bottom (luminance 114 to 123 in front,
// about 25 behind). Each is looked at in two places 20 pixels apart,
// so the mouse pointer resting on one does not hide the tab.
func (k KeyLayout) InFront(img *image.RGBA) bool {
	front := func(p [2]int) bool {
		c := img.RGBAAt(p[0], p[1])
		return int(c.B)-int(c.R) > 18 && luminance(img, p) > 90
	}
	behind := func(p [2]int) bool { return luminance(img, p) < 60 }
	up := func(p [2]int) [2]int { return [2]int{p[0], p[1] - 20} }
	return (front(k.Tab) || front(up(k.Tab))) && (behind(k.Other) || behind(up(k.Other)))
}

// Read returns the side-chain tab; only Front is set if it is behind.
func (k KeyLayout) Read(img *image.RGBA, font *text.Font) Key {
	if !k.InFront(img) {
		return Key{}
	}
	return Key{
		Front: true,
		LPF:   readNumber(img, font, rect(k.LPF), freqText),
		HPF:   readNumber(img, font, rect(k.HPF), freqText),
		LPFOn: lit(img, k.LPFIn),
		HPFOn: lit(img, k.HPFIn),
		KeyOn: ledOn(img, k.KeyIn),
	}
}

// Fields lists every number field of the blocks and the side-chain
// (both tabs put theirs in the same places).
func (l DynLayout) Fields() []image.Rectangle {
	var out []image.Rectangle
	for _, b := range []DynBlockLayout{l.Comp, l.Gate} {
		for _, r := range b.Fields {
			out = append(out, rect(r))
		}
	}
	return append(out, rect(l.CompKey.LPF), rect(l.CompKey.HPF))
}

// dynParser is the parser of a parameter's field.
func dynParser(param string) func(string) (float64, bool) {
	switch param {
	case "threshold", "gain", "range":
		return gainText
	case "ratio":
		return ratioText
	case "knee":
		return func(s string) (float64, bool) { return decimal(s, 0) }
	}
	return timeText // attack, release, hold
}

// timeText parses a time field, in ms: "100 us", "41.0 us", "5.00 ms",
// "500 ms", "4.00 s". The console shows three figures.
func timeText(s string) (float64, bool) {
	for _, u := range []struct {
		suffix string
		scale  float64
	}{{"us", 0.001}, {"ms", 1}, {"s", 1000}} {
		if n, found := strings.CutSuffix(s, u.suffix); found {
			v, ok := figures(n)
			return v * u.scale, ok
		}
	}
	return 0, false
}

// ratioText parses a ratio field: "2.50:1", "12.6:1", "100:1".
func ratioText(s string) (float64, bool) {
	n, found := strings.CutSuffix(s, ":1")
	if !found {
		return 0, false
	}
	return figures(n)
}

// figures parses a number with no more than two places: "4.00", "41.0",
// "100".
func figures(s string) (float64, bool) {
	for places := range 3 {
		if v, ok := decimal(s, places); ok {
			return v, true
		}
	}
	return 0, false
}
