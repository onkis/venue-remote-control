package strip

import (
	"image"
	"math"
)

// Sends locates the Aux Sends block of the selected channel's panel: a
// grid of knobs, two to a row, numbered across then down. A stereo aux
// pair takes a whole row with one knob.
type Sends struct {
	// Origin is the point to press on the first knob; Pitch is the step
	// to the next column and the next row. Count is the number of auxes.
	Origin [2]int `json:"origin"`
	Pitch  [2]int `json:"pitch"`
	Count  int    `json:"count"`
	// LEDs are the ring's lights as offsets from the knob's point, in
	// the order they light. LEDFrom[i] is the lowest knob position at
	// which light i is on.
	LEDs    [][2]int `json:"leds"`
	LEDFrom []int    `json:"led_from"`
	// On is the offset of a spot on the ON button's face, above its
	// lettering. Pre and
	// PreStereo are the offsets of the spot of the PRE switch that
	// turns green, for a single aux and for a stereo pair.
	On        [2]int `json:"on"`
	Pre       [2]int `json:"pre"`
	PreStereo [2]int `json:"pre_stereo"`
	// ValueBox is the name field, [x0, y0, x1, y1] as offsets. It shows
	// the level in dB while the knob is held.
	ValueBox [4]int `json:"value_box"`
	// Taper lists the level in dB at each knob position: position 0 is
	// minus infinity (the entry is ignored) and each pixel the pointer
	// is dragged up is one position.
	Taper []float64 `json:"taper"`
}

// Send is one aux send as the panel shows it.
type Send struct {
	// Present is false where the panel has no knob: the second aux of
	// a stereo pair, whose send is the first's.
	Present bool
	// Stereo marks the first aux of a stereo pair.
	Stereo bool
	On     bool
	Pre    bool
	// Lit is how many of the ring's lights are on.
	Lit int
}

// Knob is the point to press for aux n's knob, counted from 1.
func (s Sends) Knob(n int) image.Point {
	i := n - 1
	return image.Pt(s.Origin[0]+s.Pitch[0]*(i%2), s.Origin[1]+s.Pitch[1]*(i/2))
}

// ValueRect is aux n's name field.
func (s Sends) ValueRect(n int) image.Rectangle {
	k := s.Knob(n)
	return image.Rect(k.X+s.ValueBox[0], k.Y+s.ValueBox[1], k.X+s.ValueBox[2], k.Y+s.ValueBox[3])
}

// Bounds is the screen rectangle Read inspects, or empty if Count is 0.
func (s Sends) Bounds() image.Rectangle {
	if s.Count <= 0 {
		return image.Rectangle{}
	}
	var r image.Rectangle
	include := func(x, y int) {
		pt := image.Rect(x, y, x+1, y+1)
		if r.Empty() {
			r = pt
		} else {
			r = r.Union(pt)
		}
	}
	for n := 1; n <= s.Count; n++ {
		k := s.Knob(n)
		include(k.X+s.On[0]-5, k.Y+s.On[1])
		include(k.X+s.On[0]+5, k.Y+s.On[1])
		include(k.X+s.Pre[0], k.Y+s.Pre[1])
		include(k.X+s.PreStereo[0], k.Y+s.PreStereo[1])
		for _, l := range s.LEDs {
			include(k.X+l[0], k.Y+l[1])
		}
	}
	return r.Inset(-4)
}

// button reports whether the ON button of the knob at k is drawn, and
// lit. Above its lettering the face is slate when off and near white
// when on; the panel behind a missing button is a paler blue.
func (s Sends) button(img *image.RGBA, k image.Point) (present, on bool) {
	var r, g, b, n int
	y := k.Y + s.On[1]
	for x := k.X + s.On[0] - 5; x <= k.X+s.On[0]+5; x++ {
		c := img.RGBAAt(x, y)
		r, g, b, n = r+int(c.R), g+int(c.G), b+int(c.B), n+1
	}
	r, g, b = r/n, g/n, b/n
	switch {
	case r > 200 && g > 200 && b > 190:
		return true, true
	case r > 95 && r < 123 && b > 125 && b < 153:
		return true, false
	}
	return false, false
}

func greenness(c interface{ RGBA() (r, g, b, a uint32) }) int {
	r, g, b, _ := c.RGBA()
	return int(g>>8) - (int(r>>8)+int(b>>8))/2
}

// Read returns every aux send of the panel in img, indexed from aux 1.
// It is empty if the layout has no sends block.
func (s Sends) Read(img *image.RGBA) []Send {
	out := make([]Send, s.Count)
	for n := 1; n <= s.Count; n++ {
		k := s.Knob(n)
		present, on := s.button(img, k)
		if !present {
			continue
		}
		v := Send{Present: true, On: on}
		pre := s.Pre
		if n%2 == 1 && n < s.Count {
			if other, _ := s.button(img, s.Knob(n+1)); !other {
				v.Stereo, pre = true, s.PreStereo
			}
		}
		v.Pre = greenness(img.RGBAAt(k.X+pre[0], k.Y+pre[1])) > 60
		for _, l := range s.LEDs {
			if greenness(img.RGBAAt(k.X+l[0], k.Y+l[1])) < 30 {
				break
			}
			v.Lit++
		}
		out[n-1] = v
	}
	return out
}

// Positions is the number of knob positions above minus infinity.
func (s Sends) Positions() int { return len(s.Taper) - 1 }

// DB is the level at knob position p; minus infinity at 0.
func (s Sends) DB(p int) float64 {
	if p <= 0 || len(s.Taper) == 0 {
		return math.Inf(-1)
	}
	return s.Taper[min(p, len(s.Taper)-1)]
}

// Position is the knob position nearest to a level.
func (s Sends) Position(db float64) int {
	best, bestGap := 0, math.Inf(1)
	for p := 1; p < len(s.Taper); p++ {
		if gap := math.Abs(s.Taper[p] - db); gap < bestGap {
			best, bestGap = p, gap
		}
	}
	// Below the lowest level, the nearer of it and minus infinity: the
	// console shows nothing between them.
	if len(s.Taper) > 1 && db < s.Taper[1]-20 {
		return 0
	}
	return best
}

// LitRange is the lowest and highest knob position that light exactly
// lit of the ring's lights.
func (s Sends) LitRange(lit int) (lo, hi int) {
	if lit > 0 && lit <= len(s.LEDFrom) {
		lo = s.LEDFrom[lit-1]
	}
	hi = s.Positions()
	if lit < len(s.LEDFrom) {
		hi = s.LEDFrom[lit] - 1
	}
	return lo, hi
}

// LitDB is the level the ring suggests: the middle of the positions
// that light that many lights. It is coarse, several dB either way.
func (s Sends) LitDB(lit int) float64 {
	if lit == 0 {
		return math.Inf(-1)
	}
	lo, hi := s.LitRange(lit)
	return s.DB((lo + hi + 1) / 2)
}
