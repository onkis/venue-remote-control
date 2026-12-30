// Package strip reads the band of channel strips along the bottom of
// the console screen: meters, fader positions, mute, solo and the
// selected strip. It is pure pixel reading: image in, values out.
//
// The pixel rules come from spike 20 (docs/spikes/20-mixer-report.md).
package strip

import (
	"image"
	"math"
)

// Bank is a group of adjacent strips, such as channels 1–8.
type Bank struct {
	Name  string `json:"name"`  // "in", "fx", "aux", "vca", ...
	First int    `json:"first"` // number of its first strip within Name, from 1
	Count int    `json:"count"`
	X     int    `json:"x"` // left edge of its first strip
}

// TaperPoint ties a fader cap row to a level.
type TaperPoint struct {
	Row int     `json:"row"` // top row of the fader cap
	DB  float64 `json:"db"`
}

// Band is the geometry of one page's strip band.
type Band struct {
	// Rect is the part of the screen the band occupies. Asking the
	// console for changes to this rectangle alone is much faster after
	// a selection than asking for the whole screen: see mixer.ScreenConsole.
	Rect  [4]int `json:"rect"`
	Banks []Bank `json:"banks"`
	Pitch int    `json:"pitch"` // distance between strips in a bank

	MeterTop    int `json:"meter_top"`    // first and last row of the meter
	MeterBottom int `json:"meter_bottom"` //
	SoloY       int `json:"solo_y"`
	MuteY       int `json:"mute_y"`
	SelectY     int `json:"select_y"` // row of the selected-strip marker
	FaderTop    int `json:"fader_top"`
	FaderBottom int `json:"fader_bottom"`
	ClickY      int `json:"click_y"` // a row where a click selects the strip

	// Taper lists cap rows from the top of the travel down. Rows below
	// the last point are minus infinity.
	Taper []TaperPoint `json:"taper"`
	// InfRow is the cap row at minus infinity.
	InfRow int `json:"inf_row"`
}

// Layout is the strip geometry of one VENUE version.
type Layout struct {
	// Bands maps a page name to the band that page shows.
	Bands map[string]Band `json:"bands"`
	// Tabs maps a page name to a point on its tab. The tab of the page
	// on screen is blue there; the others are grey.
	Tabs map[string][2]int `json:"tabs"`
	// TabClickY is the row to click a tab at.
	TabClickY int `json:"tab_click_y"`
	// Panel describes the selected-channel panel on the Inputs page.
	Panel Panel `json:"panel"`
	// Snapshots describes the Snapshots page and the status bar.
	Snapshots Snapshots `json:"snapshots"`
	// Patchbay describes the channel strip on the Patchbay page.
	Patchbay PatchbayLayout `json:"patchbay"`
}

// Snapshots locates the controls that recall the previous and next
// snapshot. The zero value means they have not been measured.
type Snapshots struct {
	// Prev and Next are the (–) and (+) buttons above the Snapshots
	// list. One click targets and recalls, counted from the last
	// recalled snapshot.
	Prev [2]int `json:"prev"`
	Next [2]int `json:"next"`
	// MainTab is a point on the page's MAIN sub-tab that is light while
	// MAIN is showing and dark while RECALL SAFE is. MainTabClick is
	// where to click to show MAIN.
	MainTab      [2]int `json:"main_tab"`
	MainTabClick [2]int `json:"main_tab_click"`
	// Recalled is the status bar's row [x0, y0, x1, y1] that names the
	// last recalled snapshot. It is on every page.
	Recalled [4]int `json:"recalled"`
}

// MainShowing reports whether the Snapshots page in img shows its MAIN
// sub-tab, the one with the (–) and (+) buttons.
func (s Snapshots) MainShowing(img *image.RGBA) bool {
	c := img.RGBAAt(s.MainTab[0], s.MainTab[1])
	return (int(c.R)+int(c.G)+int(c.B))/3 >= 0xb0
}

// MainTabRect is a small region around MainTab.
func (s Snapshots) MainTabRect() image.Rectangle {
	return image.Rect(s.MainTab[0]-2, s.MainTab[1]-2, s.MainTab[0]+3, s.MainTab[1]+3)
}

// RecalledRect is Recalled as a rectangle.
func (s Snapshots) RecalledRect() image.Rectangle {
	return image.Rect(s.Recalled[0], s.Recalled[1], s.Recalled[2], s.Recalled[3])
}

// Panel locates controls of the selected channel's panel.
type Panel struct {
	// FaderBox is a point inside the fader's value box. Clicking it
	// opens the box for typing with its text selected.
	FaderBox [2]int `json:"fader_box"`
	// FaderBoxEdge is a point on the box's left border: black when the
	// box is closed, white while it is open for typing.
	FaderBoxEdge [2]int `json:"fader_box_edge"`
	// NameBox is the region [x0, y0, x1, y1] holding the selected
	// strip's name, on both strip pages.
	NameBox [4]int `json:"name_box"`
	// Fader is the panel's large fader, which follows the pointer pixel
	// for pixel when dragged.
	Fader PanelFader `json:"fader"`
	// Sends is the Aux Sends block of an input channel's panel.
	Sends Sends `json:"sends"`
	// EQ is the EQ block, and HPF the high-pass filter, of an input
	// channel's panel.
	EQ  EQLayout  `json:"eq"`
	HPF HPFLayout `json:"hpf"`
	// Input is the Input, Bus Assign and Direct Out blocks (spec 48).
	Input InputLayout `json:"input"`
	// Dyn is the Comp/Lim and Exp/Gate blocks and the side-chain (specs
	// 49 and 50).
	Dyn DynLayout `json:"dyn"`
}

// PanelFader locates the selected channel's large fader.
type PanelFader struct {
	// X is a column through the middle of the cap and the track.
	X int `json:"x"`
	// Top and Bottom bound the rows searched for the cap's top edge.
	Top    int `json:"top"`
	Bottom int `json:"bottom"`
	// Grab is how far below the cap's top row to press.
	Grab int `json:"grab"`
	// Taper lists the cap's top row at known levels, as for a Band.
	Taper []TaperPoint `json:"taper"`
	// InfRow is the cap's top row at minus infinity.
	InfRow int `json:"inf_row"`
}

// CapRow finds the top row of the large fader's cap: a near-white row
// directly under a black one (the track above it, or the cap's outline).
func (f PanelFader) CapRow(img *image.RGBA) (int, bool) {
	if f.X == 0 {
		return 0, false
	}
	for y := f.Top; y <= f.Bottom; y++ {
		c, above := img.RGBAAt(f.X, y), img.RGBAAt(f.X, y-1)
		if c.R > 0xd8 && c.G > 0xd8 && c.B > 0xd8 && above.R < 0x20 && above.G < 0x20 && above.B < 0x20 {
			return y, true
		}
	}
	return 0, false
}

// Bounds is the small screen rectangle CapRow inspects, or empty if the
// layout has no large fader.
func (f PanelFader) Bounds() image.Rectangle {
	if f.X == 0 {
		return image.Rectangle{}
	}
	return image.Rect(f.X-1, f.Top-2, f.X+2, f.Bottom+2)
}

// DB converts a cap row of the large fader to a level.
func (f PanelFader) DB(row int) float64 { return Band{Taper: f.Taper, InfRow: f.InfRow}.DB(row) }

// Row converts a level to the nearest cap row of the large fader.
func (f PanelFader) Row(db float64) int { return Band{Taper: f.Taper, InfRow: f.InfRow}.Row(db) }

// NameRect is NameBox as a rectangle; empty if the layout has none.
func (p Panel) NameRect() image.Rectangle {
	return image.Rect(p.NameBox[0], p.NameBox[1], p.NameBox[2], p.NameBox[3])
}

// FaderBounds is the small rectangle covering the large fader column
// and the fader value box's border, or empty if the layout has no large
// fader.
func (p Panel) FaderBounds() image.Rectangle {
	r := p.Fader.Bounds()
	if r.Empty() {
		return r
	}
	if p.FaderBox != [2]int{} {
		e := p.FaderBoxEdge
		r = r.Union(image.Rect(e[0]-1, e[1]-1, e[0]+6, e[1]+2))
	}
	return r
}

// FaderBoxState reads the fader value box.
type FaderBoxState int

const (
	BoxMissing FaderBoxState = iota // the panel does not show the box here
	BoxClosed
	BoxOpen // waiting for typing
)

// BoxState reports the state of the selected channel's fader value box.
func (p Panel) BoxState(img *image.RGBA) FaderBoxState {
	if p.FaderBox == [2]int{} {
		return BoxMissing
	}
	edge := img.RGBAAt(p.FaderBoxEdge[0], p.FaderBoxEdge[1])
	// Two pixels in from the border, on the edge's row: the box's
	// background, clear of the digits.
	in := img.RGBAAt(p.FaderBoxEdge[0]+4, p.FaderBoxEdge[1])
	switch {
	case edge.R > 0xd0 && edge.G > 0xd0 && edge.B > 0xd0:
		return BoxOpen
	case edge.R < 0x30 && edge.G < 0x30 && edge.B < 0x30 && in.B > in.R && in.R < 0x40:
		return BoxClosed // black border, dark navy inside
	}
	return BoxMissing
}

// Strip is what one strip shows.
type Strip struct {
	N    int    // position in the band, from 1
	Bank string // the bank's name
	Num  int    // number within the bank's name: channel 28 is in/28

	// Present is false where the band draws no strip, as for channels
	// the show does not use. The other fields are then zero.
	Present bool
	// HasMeter is false for strips drawn without a meter, such as VCAs.
	HasMeter bool

	// Level is the meter bar from 0 (empty) to 1 (full). For a stereo
	// strip it is the louder side; LevelL and LevelR hold both.
	Level, LevelL, LevelR float64
	// Peak is the highest lit segment, bar or peak-hold line, 0 to 1.
	Peak   float64
	Stereo bool
	// Clip is true while the console draws the meter red, which it
	// does for the whole bar and the peak line when the channel clips.
	// A peak line at the very top that is still yellow is not a clip.
	//
	// The meter is the panel's large meter shrunk: Level and Peak run
	// evenly over its printed scale, 0 at -60 dB, 0.70 at 0 dB and 1 at
	// +15 dB (meterScale in the web UI's meters.js has the whole table).
	Clip bool

	// HasFader is false if no fader cap was found.
	HasFader bool
	// FaderDB is the fader level. Minus infinity is math.Inf(-1).
	FaderDB float64
	// FaderStep is how many dB one pixel of cap travel is worth at this
	// position: a change smaller than this cannot be seen in the band.
	FaderStep float64
	// Touched is true when the cap is drawn in its held colour, as when
	// someone holds the fader on the surface or drags it on screen.
	Touched bool

	Mute, Solo, Selected bool
}

// Bounds returns Rect as an image.Rectangle.
func (b Band) Bounds() image.Rectangle {
	return image.Rect(b.Rect[0], b.Rect[1], b.Rect[2], b.Rect[3])
}

// Strips returns how many strips the band has.
func (b Band) Strips() int {
	n := 0
	for _, bank := range b.Banks {
		n += bank.Count
	}
	return n
}

// X returns the left edge of strip n (from 1), and false if there is no
// such strip.
func (b Band) X(n int) (int, bool) {
	x, _, _, ok := b.locate(n)
	return x, ok
}

// Find returns the band position of strip num in the named bank group,
// such as ("in", 28), and false if the band has no such strip.
func (b Band) Find(name string, num int) (int, bool) {
	n := 0
	for _, bank := range b.Banks {
		if bank.Name == name && num >= bank.First && num < bank.First+bank.Count {
			return n + num - bank.First + 1, true
		}
		n += bank.Count
	}
	return 0, false
}

func (b Band) locate(n int) (x int, name string, num int, ok bool) {
	i := n - 1
	if i < 0 {
		return 0, "", 0, false
	}
	for _, bank := range b.Banks {
		if i < bank.Count {
			return bank.X + i*b.Pitch, bank.Name, bank.First + i, true
		}
		i -= bank.Count
	}
	return 0, "", 0, false
}

// ClickPoint returns where to click to select strip n.
func (b Band) ClickPoint(n int) (image.Point, bool) {
	x, ok := b.X(n)
	return image.Pt(x+centre, b.ClickY), ok
}

// Offsets within a strip, from its left edge.
const (
	border   = 2 // the meter's black border
	meterL   = 3 // a column inside a mono meter, or a stereo meter's left bar
	meterR   = 9 // a column inside a mono meter, or a stereo meter's right bar
	centre   = 6 // cells, the fader slot, and the gap between stereo bars
	capRows  = 24
	grooveAt = 11 // the cap's black groove, in rows below its top
)

// Parse reads every strip of the band from a full-screen image.
func (b Band) Parse(img *image.RGBA) []Strip {
	out := make([]Strip, 0, b.Strips())
	n := 0
	for _, bank := range b.Banks {
		for i := 0; i < bank.Count; i++ {
			n++
			s := Strip{N: n, Bank: bank.Name, Num: bank.First + i}
			b.read(img, bank.X+i*b.Pitch, &s)
			out = append(out, s)
		}
	}
	return out
}

// Selected returns the position of the selected strip. It returns 0 if
// no strip is marked, or if more than one is. Two markers have not been
// seen on the console, but screen updates arrive in pieces, so a frame
// with the new marker drawn and the old one not yet cleared is possible.
func (b Band) Selected(img *image.RGBA) int {
	n, found := 0, 0
	for _, bank := range b.Banks {
		for i := 0; i < bank.Count; i++ {
			n++
			if isSelected(img.RGBAAt(bank.X+i*b.Pitch+centre, b.SelectY)) {
				if found != 0 {
					return 0
				}
				found = n
			}
		}
	}
	return found
}

// IsSelected reports whether strip n carries the selection marker,
// whatever the other strips show.
func (b Band) IsSelected(img *image.RGBA, n int) bool {
	x, ok := b.X(n)
	return ok && isSelected(img.RGBAAt(x+centre, b.SelectY))
}

func (b Band) read(img *image.RGBA, x int, s *Strip) {
	// Every strip has a mute cell with a black frame; the bare panel
	// is grey there.
	if !isBlack(img.RGBAAt(x, b.MuteY)) {
		return
	}
	s.Present = true
	s.Selected = isSelected(img.RGBAAt(x+centre, b.SelectY))
	s.Mute = isRed(img.RGBAAt(x+centre, b.MuteY))
	s.Solo = isYellow(img.RGBAAt(x+centre, b.SoloY))

	// A mono meter is one wide bar; a stereo meter is two thin bars
	// with strip background showing between them.
	mid := (b.MeterTop + b.MeterBottom) / 2
	if s.HasMeter = isBlack(img.RGBAAt(x+border, mid)); s.HasMeter {
		gap := img.RGBAAt(x+centre, mid)
		s.Stereo = gap.B > 0x40
		var peakL, peakR float64
		var redL, redR bool
		s.LevelL, peakL, redL = b.meter(img, x+meterL)
		s.LevelR, peakR, redR = b.meter(img, x+meterR)
		s.Level, s.Peak = max(s.LevelL, s.LevelR), max(peakL, peakR)
		s.Clip = redL || redR
	}

	if row, touched, ok := b.capRow(img, x+centre); ok {
		s.HasFader, s.Touched = true, touched
		s.FaderDB = b.DB(row)
		s.FaderStep = b.Step(row)
	}
}

// meter returns the height of the bar rising from the bottom of column
// x and the height of the highest lit row, both from 0 to 1, and
// whether any lit row is red.
func (b Band) meter(img *image.RGBA, x int) (level, peak float64, red bool) {
	rows := b.MeterBottom - b.MeterTop + 1
	bar, top, inBar := 0, 0, true
	for i := 0; i < rows; i++ {
		if c := img.RGBAAt(x, b.MeterBottom-i); isLit(c) {
			if c.R > 0xc0 && c.G < 0x60 {
				red = true
			}
			top = i + 1
			if inBar {
				bar = i + 1
			}
		} else {
			inBar = false
		}
	}
	return float64(bar) / float64(rows), float64(top) / float64(rows), red
}

// capRow finds the top row of the fader cap in column x: the first
// near-white row in the slot, with the cap's black groove below it.
func (b Band) capRow(img *image.RGBA, x int) (row int, touched, ok bool) {
	for y := b.FaderTop; y <= b.FaderBottom-capRows+1; y++ {
		c := img.RGBAAt(x, y)
		if min(c.R, c.G, c.B) < 0xd0 {
			continue
		}
		if !isBlack(img.RGBAAt(x, y+grooveAt)) && !isBlack(img.RGBAAt(x, y+grooveAt+1)) {
			continue
		}
		// A resting cap starts pure white. A held one is tinted blue.
		return y, int(c.B)-int(c.R) > 6, true
	}
	return 0, false, false
}

// CapRow finds the top row of strip n's small fader cap, and whether it
// is drawn in its held colour.
func (b Band) CapRow(img *image.RGBA, n int) (row int, touched, ok bool) {
	x, found := b.X(n)
	if !found {
		return 0, false, false
	}
	return b.capRow(img, x+centre)
}

// FaderPoint is where to press on strip n's small fader when its cap's
// top row is capRow: the middle of the cap.
func (b Band) FaderPoint(n, capRow int) image.Point {
	x, _ := b.X(n)
	return image.Pt(x+centre, capRow+grooveAt)
}

// DB converts a cap row to a level, interpolating between taper points.
func (b Band) DB(row int) float64 {
	t := b.Taper
	if len(t) == 0 {
		return math.NaN()
	}
	if row <= t[0].Row {
		return t[0].DB
	}
	for i := 1; i < len(t); i++ {
		if row <= t[i].Row {
			f := float64(row-t[i-1].Row) / float64(t[i].Row-t[i-1].Row)
			return t[i-1].DB + f*(t[i].DB-t[i-1].DB)
		}
	}
	if row >= b.InfRow {
		return math.Inf(-1)
	}
	// Between the last measured point and minus infinity nothing was
	// measured; report the last point.
	return t[len(t)-1].DB
}

// Row converts a level to the nearest cap row.
func (b Band) Row(db float64) int {
	t := b.Taper
	if len(t) == 0 || math.IsInf(db, -1) || db < t[len(t)-1].DB {
		return b.InfRow
	}
	if db >= t[0].DB {
		return t[0].Row
	}
	for i := 1; i < len(t); i++ {
		if db >= t[i].DB {
			f := (t[i-1].DB - db) / (t[i-1].DB - t[i].DB)
			return t[i-1].Row + int(math.Round(f*float64(t[i].Row-t[i-1].Row)))
		}
	}
	return b.InfRow
}

// Step returns the larger of the level changes one pixel up and one
// pixel down from row. It is +Inf next to minus infinity.
func (b Band) Step(row int) float64 {
	here := b.DB(row)
	if math.IsInf(here, -1) {
		return math.Inf(1)
	}
	return max(math.Abs(b.DB(row-1)-here), math.Abs(here-b.DB(row+1)))
}

// Page returns the name of the page whose tab is lit, or "".
func (l Layout) Page(img *image.RGBA) string {
	found := ""
	for name, p := range l.Tabs {
		if !image.Pt(p[0], p[1]).In(img.Rect) {
			return ""
		}
		c := img.RGBAAt(p[0], p[1])
		if int(c.B)-int(c.R) > 40 {
			if found != "" {
				return "" // two lit tabs: not a screen we know
			}
			found = name
		}
	}
	return found
}

// TabsRect is a thin strip of the screen holding every point Page looks
// at. Asking the console for changes to it alone shows a page change
// without waiting for the whole new page, about 3 MB of pixels.
func (l Layout) TabsRect() image.Rectangle {
	var r image.Rectangle
	for _, p := range l.Tabs {
		r = r.Union(image.Rect(p[0]-2, p[1]-2, p[0]+3, p[1]+3))
	}
	return r
}

// TabPoint returns where to click to show page.
func (l Layout) TabPoint(page string) (image.Point, bool) {
	p, ok := l.Tabs[page]
	return image.Pt(p[0], l.TabClickY), ok
}

func isBlack(c colorRGBA) bool { return c.R < 0x10 && c.G < 0x10 && c.B < 0x10 }

// isLit tells a lit meter segment (bright green, and presumably yellow
// and red higher up) from the dark green of an unlit one.
func isLit(c colorRGBA) bool { return max(c.R, c.G) >= 0x70 }

// isRed accepts the mute cell's red and its orange tint under the
// pointer, and rejects the dull red of an unlit cell under the pointer.
func isRed(c colorRGBA) bool { return c.R > 0xb4 && c.B < 0x5a && c.G < 0xc0 }

func isYellow(c colorRGBA) bool { return c.R > 0xb4 && c.G > 0xb4 && c.B < 0x64 }

func isSelected(c colorRGBA) bool { return c.B > 0xb4 && c.R < 0x6e }
