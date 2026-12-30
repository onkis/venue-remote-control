package strip

import (
	"image"
	"math"
	"strings"

	"github.com/onkis/venue-remote-control/internal/text"
)

// PatchbayLayout is the selected channel's strip down the left of the
// Patchbay page, on every one of its tabs (spec 51). It is the only
// place the console shows a channel's direct out level.
type PatchbayLayout struct {
	// Name is the channel's name box. Its text is the Inputs page's, in
	// the same font, so the box is as tall as that one (34 px) with the
	// text as far below its top: the name font matches whole columns.
	Name [4]int `json:"name"`
	// Level is the text of the Direct Out level field, inside its
	// border. The knob covers the field's right end.
	Level [4]int `json:"level"`
	// Park is a blank spot below the strip for the pointer to rest on.
	Park [2]int `json:"park"`
}

// Present reports whether the layout describes the strip.
func (p PatchbayLayout) Present() bool { return !p.LevelRect().Empty() }

// NameRect is the name box.
func (p PatchbayLayout) NameRect() image.Rectangle {
	return image.Rect(p.Name[0], p.Name[1], p.Name[2], p.Name[3])
}

// ParkPoint is Park as a point.
func (p PatchbayLayout) ParkPoint() image.Point { return image.Pt(p.Park[0], p.Park[1]) }

// LevelRect is the level field.
func (p PatchbayLayout) LevelRect() image.Rectangle {
	return image.Rect(p.Level[0], p.Level[1], p.Level[2], p.Level[3])
}

// ReadLevel reads the level field: "+6.0 dB", or "-INF", which reads
// as minus infinity.
func (p PatchbayLayout) ReadLevel(img *image.RGBA, font *text.Font) Number {
	return readNumber(img, font, p.LevelRect(), func(s string) (float64, bool) {
		if s == "-INF" {
			return math.Inf(-1), true
		}
		if !strings.HasSuffix(s, "dB") {
			return 0, false
		}
		return gainText(s)
	})
}
