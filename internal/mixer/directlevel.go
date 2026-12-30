package mixer

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/onkis/venue-remote-control/internal/strip"
)

// PagePatchbay is the console page with the patching grid. Down its
// left is the selected channel's strip, the only place the console
// shows a channel's direct out level (spec 51).
const PagePatchbay = "patchbay"

// patchbayWait is how long the Patchbay strip may take to show the
// channel after the page appears.
var patchbayWait = pageWait

// readsDirect reports whether this console version's Patchbay strip is
// known, so the direct out level can be read and set.
func (l *Live) readsDirect() bool {
	return l.layout.Patchbay.Present() && l.fieldFont != nil && l.nameFont != nil
}

// directLevel is the level field's value in frame img, as a fader's:
// -INF is FaderOff.
func (l *Live) directLevel(img *image.RGBA) (float64, bool) {
	n := l.layout.Patchbay.ReadLevel(img, l.fieldFont)
	if !n.OK {
		return 0, false
	}
	if math.IsInf(n.Value, -1) {
		return FaderOff, true
	}
	return n.Value, true
}

// sameName reports whether the Patchbay strip's name box, shown, names
// the channel whose name is stored. The box is narrower than the
// Inputs page's, so a long name may be cut short there.
func (l *Live) sameName(stored, shown string) bool {
	if stored == "" || shown == "" || strings.Contains(shown, "?") {
		return false
	}
	if l.nameFont.Equal(stored, shown) {
		return true
	}
	return len(shown) >= 6 && strings.HasPrefix(stored, shown)
}

// readPatchbay publishes the direct out level whenever the console is
// left on the Patchbay page, for the one channel whose name the strip
// shows. A name two channels share tells nothing.
func (l *Live) readPatchbay(t *Turn, img *image.RGBA) {
	if !l.readsDirect() {
		return
	}
	pb := l.layout.Patchbay
	shown := l.nameFont.ReadRow(img, pb.NameRect())
	v, ok := l.directLevel(img)
	key := fmt.Sprintf("%s|%v|%v", shown, v, ok)
	if key != l.patchbaySeen {
		l.patchbaySeen = key // believed once it has held for two frames
		t.Revisit()
		return
	}
	if !ok {
		return
	}
	found := ""
	for id, name := range l.name.names {
		if strings.HasPrefix(id, "in.") && l.sameName(name, shown) {
			if found != "" {
				return
			}
			found = id
		}
	}
	if found != "" {
		t.Set(found+".direct.level", v, FromConsole)
	}
}

// onPatchbay selects channel ch on the Inputs page, shows the Patchbay
// page, waits for its strip to show the channel, runs fn, and goes back
// to the Inputs page.
func (l *Live) onPatchbay(t *Turn, loc where, ch int, fn func(img *image.RGBA) error) error {
	stripID := StripID("in", ch)
	if _, _, err := l.eqPanel(t, loc, stripID, ch); err != nil {
		return err
	}
	name := l.name.names[stripID]
	if name == "" {
		return fmt.Errorf("the name of %s has not been read yet", stripID)
	}
	err := t.Visit(PagePatchbay, func() error {
		l.tr.step("page")
		img, err := l.patchbayStrip(t, name)
		if err != nil {
			return err
		}
		return fn(img)
	})
	l.tr.step("back")
	l.pageAt = time.Now() // the frame reader waits for the page too
	l.bandDrawn(t, loc)
	return err
}

// bandDrawn waits, after a hop to another page and back, for the band
// to be drawn in full. The console redraws a page in pieces, and the
// next command reads the band at once: before this wait, every other
// set in a quick run found its strip missing, "the show does not use
// this strip" (Mike on channel 9, 2026-12-30).
func (l *Live) bandDrawn(t *Turn, loc where) {
	band := l.layout.Bands[loc.page]
	start := time.Now()
	var last []bool
	for deadline := start.Add(pageWait); time.Now().Before(deadline) && t.Context().Err() == nil; {
		img, err := t.Refresh()
		if err != nil || l.layout.Page(img) != loc.page {
			continue
		}
		parsed := band.Parse(img)
		shown := make([]bool, len(parsed))
		for i, s := range parsed {
			shown[i] = s.Present
		}
		if time.Since(start) >= l.settle && l.bandMatches(loc.page, parsed, img) && loc.n <= len(parsed) &&
			parsed[loc.n-1].Present && slices.Equal(shown, last) {
			return
		}
		last = shown
	}
}

// patchbayStrip waits for the Patchbay strip to be drawn, hold still and
// show the channel named name.
func (l *Live) patchbayStrip(t *Turn, name string) (*image.RGBA, error) {
	pb := l.layout.Patchbay
	area := pb.NameRect().Union(pb.LevelRect().Inset(-6))
	last, shown := "", ""
	for deadline := time.Now().Add(patchbayWait); ; {
		img, err := t.RefreshRect(area)
		if err != nil {
			return nil, err
		}
		shown = l.nameFont.ReadRow(img, pb.NameRect())
		pix := string(boxPixels(img, area))
		if pix == last && l.sameName(name, shown) {
			return img, nil
		}
		last = pix
		if err := t.Context().Err(); err != nil {
			return nil, err
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("the Patchbay page shows %q, not %q", shown, name)
		}
	}
}

// setDirect reads or sets channel ch's direct out level on the Patchbay
// page.
func (l *Live) setDirect(t *Turn, id string, loc where, ch int, param string, want any) (string, error) {
	if !l.readsDirect() {
		return "", fmt.Errorf("the direct out level is not built for this console version: %w", ErrNoWrites)
	}
	levelID := InputID(ch, "direct", "level")
	pb := l.layout.Patchbay
	if param == "read" {
		if want != true {
			return "false", nil // a one-shot: nothing to switch off
		}
		reached := ""
		err := l.onPatchbay(t, loc, ch, func(img *image.RGBA) error {
			v, ok := l.directLevel(img)
			if !ok {
				t.Session().PointerMove(pb.ParkPoint()) // the pointer may hide it
				if img, err := t.RefreshRect(pb.LevelRect().Inset(-6)); err != nil {
					return err
				} else if v, ok = l.directLevel(img); !ok {
					return fmt.Errorf("the Patchbay page does not show the direct out level")
				}
			}
			t.Set(levelID, v, FromConsole)
			reached = formatDB(v)
			return nil
		})
		t.Set(id, false, FromConsole)
		return reached, err
	}
	v := want.(float64)
	reached := ""
	err := l.onPatchbay(t, loc, ch, func(first *image.RGBA) error {
		f := panelField{
			rect: func(map[string]any) image.Rectangle { return pb.LevelRect() },
			what: "direct out level",
			text: func(v float64) string {
				if v <= FaderOff {
					return strconv.Itoa(int(FaderOff)) // as typed into a fader box: -INF
				}
				return strconv.FormatFloat(v, 'f', 1, 64)
			},
			shown: formatDB,
			near: func(want, got float64) bool {
				if want <= FaderOff {
					return got <= FaderOff
				}
				return math.Abs(want-got) < 0.051
			},
			missing: "the Patchbay page does not show the direct out level",
		}
		img := first
		var err error
		reached, err = l.typeNumber(t, levelID, f, v, fieldTarget{
			look: func() (map[string]any, *image.RGBA, error) {
				if img == nil {
					if img, err = t.RefreshRect(pb.NameRect().Union(pb.LevelRect().Inset(-6))); err != nil {
						return nil, nil, err
					}
				}
				cur := map[string]any{}
				if v, ok := l.directLevel(img); ok {
					cur[levelID] = v
				}
				shown := img
				img = nil // the next look refreshes
				return cur, shown, nil
			},
			rect:    f.rect,
			anyOpen: func(img *image.RGBA) bool { return strip.FieldOpen(img, pb.LevelRect()) },
			read:    l.directLevel,
			still:   func(*image.RGBA) bool { return true }, // the strip was checked a moment ago
			park:    pb.ParkPoint(),
		})
		return err
	})
	return reached, err
}
