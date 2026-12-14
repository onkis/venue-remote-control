// Package text reads names in VENUE's on-screen lists using a font
// learned from the console's own screenshots (see docs/specs/01b).
package text

import "image"

// minContrast is the luminance gap between a region's background and its
// brightest pixel below which the region is treated as having no text.
const minContrast = 60

// Mask marks the text pixels of one screen region.
type Mask struct {
	Rect image.Rectangle
	bits []bool
}

// NewMask marks the text pixels of region r of img. The cutoff is halfway
// between the region's background (median luminance) and its brightest
// pixel. A fixed cutoff makes ClearType text about 1 px fatter on the
// green selected-row background than on a black row, which merges
// touching letters; the halfway cutoff splits both the same way.
func NewMask(img *image.RGBA, r image.Rectangle) *Mask {
	r = r.Intersect(img.Bounds())
	m := &Mask{Rect: r, bits: make([]bool, r.Dx()*r.Dy())}
	lums := make([]int, len(m.bits))
	var hist [256]int
	maxLum := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := img.RGBAAt(x, y)
			lum := (299*int(c.R) + 587*int(c.G) + 114*int(c.B)) / 1000
			lums[(y-r.Min.Y)*r.Dx()+(x-r.Min.X)] = lum
			hist[lum]++
			maxLum = max(maxLum, lum)
		}
	}
	median, seen := 0, 0
	for l, n := range hist {
		seen += n
		if seen*2 >= len(lums) {
			median = l
			break
		}
	}
	if maxLum-median < minContrast {
		return m
	}
	cutoff := median + (maxLum-median)/2
	for i, l := range lums {
		m.bits[i] = l >= cutoff
	}
	return m
}

// At reports whether the pixel at screen point (x, y) is text.
func (m *Mask) At(x, y int) bool {
	if !(image.Point{x, y}).In(m.Rect) {
		return false
	}
	return m.bits[(y-m.Rect.Min.Y)*m.Rect.Dx()+(x-m.Rect.Min.X)]
}

// Segment is a run of columns containing text, in screen coordinates
// (X1 inclusive).
type Segment struct{ X0, X1 int }

func (s Segment) Width() int { return s.X1 - s.X0 + 1 }

// Segments splits m at columns with no text pixels.
func Segments(m *Mask) []Segment {
	var segs []Segment
	start := -1
	for x := m.Rect.Min.X; x <= m.Rect.Max.X; x++ {
		inked := false
		if x < m.Rect.Max.X {
			for y := m.Rect.Min.Y; y < m.Rect.Max.Y; y++ {
				if m.At(x, y) {
					inked = true
					break
				}
			}
		}
		switch {
		case inked && start < 0:
			start = x
		case !inked && start >= 0:
			segs = append(segs, Segment{start, x - 1})
			start = -1
		}
	}
	return segs
}
