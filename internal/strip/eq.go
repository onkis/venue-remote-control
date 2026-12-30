package strip

import (
	"image"
	"strconv"
	"strings"

	"github.com/onkis/venue-remote-control/internal/text"
)

// EQLayout locates the EQ block of an input channel's panel (spec 43).
// Every number field is given as [x0, y0, x1, y1], all the same height
// and all placed the same way around their text, as the field font was
// learned. Every switch is given as a point on its face that shows its
// state and that can be clicked.
type EQLayout struct {
	// On is a point of the EQ IN switch that is red while the EQ is in;
	// Analog a point of the ANALOG switch that is green while it is on.
	On     [2]int `json:"on"`
	Analog [2]int `json:"analog"`
	// Bands are keyed hi, himid, lomid and lo.
	Bands map[string]EQBandLayout `json:"bands"`
}

// EQBandLayout locates one band of the EQ block.
type EQBandLayout struct {
	Gain [4]int `json:"gain"`
	Q    [4]int `json:"q"`
	Freq [4]int `json:"freq"`
	// In is a point on the face of the band's IN button, clear of its
	// lettering: near white while the band is in.
	In [2]int `json:"in"`
	// Bell is a point on the face of the bell/shelf button of the Hi
	// and Lo bands, clear of its drawing: near white while the band is
	// a bell. It is absent ([0, 0]) on the two middle bands.
	Bell [2]int `json:"bell"`
}

// HPFLayout locates the high-pass filter in the panel's Input block.
type HPFLayout struct {
	Freq [4]int `json:"freq"`
	In   [2]int `json:"in"`
}

// Number is one number field as read.
type Number struct {
	Value float64
	// OK is false if the field could not be read: covered, open for
	// typing, not drawn, or showing something the font does not know.
	OK bool
}

// EQBand is one band as the panel shows it.
type EQBand struct {
	Gain, Q, Freq Number
	On            bool
	// Shelf is true if the band is a shelf; ShelfOK is false where the
	// panel shows no bell/shelf button.
	Shelf, ShelfOK bool
}

// EQ is the EQ block as the panel shows it.
type EQ struct {
	On, Analog bool
	Bands      map[string]EQBand
}

// HPF is the high-pass filter as the panel shows it.
type HPF struct {
	On   bool
	Freq Number
}

func rect(r [4]int) image.Rectangle { return image.Rect(r[0], r[1], r[2], r[3]) }

func luminance(img *image.RGBA, p [2]int) int {
	c := img.RGBAAt(p[0], p[1])
	return (299*int(c.R) + 587*int(c.G) + 114*int(c.B)) / 1000
}

// lit reports whether a button face is near white. An unlit face is
// slate (luminance about 140 to 160), a lit one about 210.
func lit(img *image.RGBA, p [2]int) bool { return luminance(img, p) > 185 }

// Present reports whether the layout has an EQ block.
func (l EQLayout) Present() bool { return len(l.Bands) > 0 }

// Read returns the EQ block of the panel in img.
func (l EQLayout) Read(img *image.RGBA, font *text.Font) EQ {
	on := img.RGBAAt(l.On[0], l.On[1])
	eq := EQ{
		On:     int(on.R)-(int(on.G)+int(on.B))/2 > 80,
		Analog: greenness(img.RGBAAt(l.Analog[0], l.Analog[1])) > 60,
		Bands:  map[string]EQBand{},
	}
	for name, b := range l.Bands {
		v := EQBand{On: lit(img, b.In)}
		v.Gain = readNumber(img, font, rect(b.Gain), gainText)
		v.Q = readNumber(img, font, rect(b.Q), qText)
		v.Freq = readNumber(img, font, rect(b.Freq), freqText)
		// In analog mode the Hi and Lo bands are shelves with no Q and
		// no bell/shelf button.
		if b.Bell != [2]int{} && !eq.Analog {
			v.Shelf, v.ShelfOK = !lit(img, b.Bell), true
		}
		eq.Bands[name] = v
	}
	return eq
}

// Read returns the high-pass filter of the panel in img.
func (l HPFLayout) Read(img *image.RGBA, font *text.Font) HPF {
	return HPF{On: lit(img, l.In), Freq: readNumber(img, font, rect(l.Freq), freqText)}
}

func readNumber(img *image.RGBA, font *text.Font, r image.Rectangle, parse func(string) (float64, bool)) Number {
	if font == nil || r.Empty() {
		return Number{}
	}
	// The gap before the unit is narrow after some digits: drop spaces.
	v, ok := parse(strings.ReplaceAll(font.ReadTight(img, r), " ", ""))
	return Number{Value: v, OK: ok}
}

// decimal parses digits with exactly places digits after the point (no
// point at all for 0), and nothing else.
func decimal(s string, places int) (float64, bool) {
	whole, frac, point := strings.Cut(s, ".")
	if whole == "" || point != (places > 0) || len(frac) != places {
		return 0, false
	}
	for _, c := range whole + frac {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil
}

// gainText parses a gain field: "+0.4 dB", "-18.0 dB", "0.0 dB".
func gainText(s string) (float64, bool) {
	s, found := strings.CutSuffix(s, "dB")
	if !found || s == "" {
		return 0, false
	}
	sign := 1.0
	switch s[0] {
	case '+':
		s = s[1:]
	case '-':
		sign, s = -1, s[1:]
	default:
		if s != "0.0" {
			return 0, false
		}
	}
	v, ok := decimal(s, 1)
	return sign * v, ok
}

// qText parses a Q field: "0.85", "10.00".
func qText(s string) (float64, bool) { return decimal(s, 2) }

// freqText parses a frequency field, in Hz: "606 Hz", "5.81 kHz".
func freqText(s string) (float64, bool) {
	if k, found := strings.CutSuffix(s, "kHz"); found {
		v, ok := decimal(k, 2)
		return v * 1000, ok
	}
	if h, found := strings.CutSuffix(s, "Hz"); found {
		return decimal(h, 0)
	}
	return 0, false
}

// FieldOpen reports whether the number field r is open for typing. Its
// border, black while it is closed, is then white, and its number is
// selected. The left border is three columns left of the text
// rectangle. Where a knob covers it (the dynamics blocks), the right
// border is looked at instead: two columns right of the rectangle, and
// a little less white.
func FieldOpen(img *image.RGBA, r image.Rectangle) bool {
	if r.Empty() {
		return false
	}
	white := func(x, lum int) bool {
		if x < img.Bounds().Min.X || x >= img.Bounds().Max.X {
			return false
		}
		w, n := 0, 0
		for y := r.Min.Y + 2; y < r.Max.Y-2; y++ {
			n++
			if luminance(img, [2]int{x, y}) > lum {
				w++
			}
		}
		return w*5 >= n*4
	}
	return white(r.Min.X-3, 235) || white(r.Max.X+2, 210)
}

// Fields lists every number field of the block.
func (l EQLayout) Fields() []image.Rectangle {
	var out []image.Rectangle
	for _, b := range l.Bands {
		out = append(out, rect(b.Gain), rect(b.Q), rect(b.Freq))
	}
	return out
}

// Field is the number field of one band: param is gain, q or freq.
func (l EQLayout) Field(band, param string) image.Rectangle {
	b := l.Bands[band]
	switch param {
	case "gain":
		return rect(b.Gain)
	case "q":
		return rect(b.Q)
	case "freq":
		return rect(b.Freq)
	}
	return image.Rectangle{}
}

// The points to click for each switch: the middle of its face.

func (l EQLayout) OnClick() image.Point     { return image.Pt(l.On[0]+6, l.On[1]) }
func (l EQLayout) AnalogClick() image.Point { return image.Pt(l.Analog[0]+8, l.Analog[1]) }
func (b EQBandLayout) InClick() image.Point { return image.Pt(b.In[0]+8, b.In[1]) }
func (b EQBandLayout) BellClick() image.Point {
	return image.Pt(b.Bell[0]+6, b.Bell[1]+4)
}
func (l HPFLayout) InClick() image.Point { return image.Pt(l.In[0]+8, l.In[1]+2) }

// Park is a point on the block's title, off every knob, field and
// switch, to leave the pointer on.
func (l EQLayout) Park() image.Point { return image.Pt(l.On[0]+53, l.On[1]-4) }

// FreqRect is the filter's frequency field.
func (l HPFLayout) FreqRect() image.Rectangle { return rect(l.Freq) }
