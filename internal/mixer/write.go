package mixer

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"strconv"
	"time"

	"github.com/onkis/venue-remote-control/internal/strip"
	"github.com/onkis/venue-remote-control/internal/vnc"
)

// Errors a write can end with besides a plain failure.
var (
	// ErrHeld means someone is holding the fader on the console. A
	// value written under a held fader sounds for about half a second
	// before the surface takes it back (spike 20), so nothing is written.
	ErrHeld = errors.New("someone is holding this fader on the console")
	// ErrOperatorMoved means the control changed on the console after
	// the request was made, and not by this program. The operator's
	// move wins and the request is dropped.
	ErrOperatorMoved = errors.New("the fader was moved on the console, so your change was dropped")
)

// writeTimes are how long a write waits for the screen. The defaults
// are several times what spike 20 measured.
type writeTimes struct {
	cell      time.Duration // a mute or solo cell to change after a click (measured 50–130 ms)
	gripIdle  time.Duration // a held fader with no new value before it is let go
	drag      time.Duration // the large fader to show where a drag left it
	dragHold  time.Duration // between the pointer events of a drag
	boxRest   time.Duration // the pointer to rest on the fader box before the click
	boxOpen   time.Duration // the fader box to open after a click
	fieldRest time.Duration // the pointer to rest on an EQ number field before the click (none is needed)
	fader     time.Duration // the fader to move after Enter (measured about 300 ms from the click)
	settle    time.Duration // the band to match its page
	attempts  int
}

var defaultWriteTimes = writeTimes{gripIdle: 400 * time.Millisecond, drag: 600 * time.Millisecond, dragHold: 5 * time.Millisecond, boxRest: 400 * time.Millisecond, cell: 700 * time.Millisecond, boxOpen: 700 * time.Millisecond, fader: 1200 * time.Millisecond, settle: 3 * time.Second, attempts: 3}

// ownMark is how long after this program releases a fader a touched
// mark on it is taken for its own. The console was seen still drawing
// the mark 18–34 ms after a release (16 Dec 2026); Mike chose 200 ms.
const ownMark = 200 * time.Millisecond

// where finds a strip in a band.
type where struct {
	page string
	n    int // position in the band, from 1
}

// Writable lists the strip groups Set can change: every strip the two
// bands show with a fader. The main fader is not in a band.
func (l *Live) Writable() []string {
	return []string{"in", "fx", "aux", "pq", "matrix", "group", "vca"}
}

// set is Set for everything but PageControl.
func (l *Live) set(ctx context.Context, id string, value any) error {
	v, err := CheckValue(id, value)
	if err != nil {
		return err
	}
	var run func(t *Turn) (reached string, err error)
	if ch, aux, part, ok := ParseSend(id); ok {
		loc, ok := l.where[StripID("in", ch)]
		if !ok || l.layout.Panel.Sends.Count < aux {
			return fmt.Errorf("%s: this console layout has no such send: %w", id, ErrNoWrites)
		}
		if part == "level" {
			run = func(t *Turn) (string, error) { return l.setSendLevel(t, id, loc, ch, aux, v.(float64)) }
		} else {
			run = func(t *Turn) (string, error) { return l.setSendSwitch(t, id, loc, ch, aux, part, v.(bool)) }
		}
	} else if ch, proc, param, ok := ParseDyn(id); ok {
		loc, ok := l.where[StripID("in", ch)]
		if !ok {
			return fmt.Errorf("%s: this console layout has no such channel: %w", id, ErrNoWrites)
		}
		run = func(t *Turn) (string, error) { return l.setDyn(t, id, loc, ch, proc, param, v) }
	} else if ch, section, param, ok := ParseInput(id); ok {
		loc, ok := l.where[StripID("in", ch)]
		if !ok {
			return fmt.Errorf("%s: this console layout has no such channel: %w", id, ErrNoWrites)
		}
		if section == "direct" && (param == "level" || param == "read") {
			run = func(t *Turn) (string, error) { return l.setDirect(t, id, loc, ch, param, v) }
		} else {
			run = func(t *Turn) (string, error) { return l.setInput(t, id, loc, ch, section, param, v) }
		}
	} else if ch, section, band, param, ok := ParseEQ(id); ok {
		loc, ok := l.where[StripID("in", ch)]
		if !ok {
			return fmt.Errorf("%s: this console layout has no such channel: %w", id, ErrNoWrites)
		}
		run = func(t *Turn) (string, error) { return l.setEQ(t, id, loc, ch, section, band, param, v) }
	} else {
		group, num, param, err := ParseID(id)
		if err != nil {
			return err
		}
		loc, ok := l.where[StripID(group, num)]
		if !ok {
			return fmt.Errorf("%s: changing this strip is not built yet: %w", id, ErrNoWrites)
		}
		before, known := l.get(id)
		switch param {
		case "mute", "solo":
			run = func(t *Turn) (string, error) { return l.setCell(t, id, loc, param, v.(bool)) }
		case "fader":
			run = func(t *Turn) (string, error) {
				if l.typeFaders {
					return l.setFader(t, id, loc, v.(float64), before, known)
				}
				return l.dragFader(t, id, loc, v.(float64), before, known)
			}
		case "pan":
			if group != "in" {
				return fmt.Errorf("%s: changing pan is built for input channels only: %w", id, ErrNoWrites)
			}
			// Typed into the box under the selected channel's Pan knob
			// (spec 48); the channel is selected first.
			run = func(t *Turn) (string, error) { return l.setPan(t, id, loc, num, v.(float64)) }
		default:
			return fmt.Errorf("%s: changing %s is not built yet: %w", id, param, ErrNoWrites)
		}
	}
	requested := fmt.Sprint(v)
	tr := traceFrom(ctx)
	tr.enqueue()
	return l.Do(ctx, Command{Name: fmt.Sprintf("set %s to %s", id, requested), Key: id, Priority: Write, Run: func(t *Turn) error {
		tr.start()
		l.lastWrite = time.Now()
		l.tr = tr
		defer func() { l.tr = nil; tr.finish() }()
		if g := l.grip; g != nil && !(g.id == id && l.holdFaders && (g.send || !l.typeFaders)) {
			l.letGo(t) // the pointer is needed elsewhere
		}
		l.heldShot = nil
		reached, err := run(t)
		var shot image.Image
		if l.heldShot != nil {
			shot, l.heldShot = l.heldShot, nil // the frame the touched mark was read from
		}
		if err != nil && !errors.Is(err, ErrHeld) && !errors.Is(err, ErrOperatorMoved) {
			if img, rerr := t.Refresh(); rerr == nil {
				shot = img // what the console showed when the write failed
			}
		}
		l.log.RecordWrite(id, requested, reached, err, shot)
		if err != nil {
			return fmt.Errorf("%s: %w", id, err)
		}
		return nil
	}})
}

// read shows the strip's page if needed and returns the strip as the
// band shows it now. It waits out a half-drawn page.
func (l *Live) read(t *Turn, loc where) (strip.Strip, *image.RGBA, error) {
	if err := t.ShowPage(loc.page); err != nil {
		return strip.Strip{}, nil, err
	}
	band := l.layout.Bands[loc.page]
	first := true
	for deadline := time.Now().Add(l.times.settle); ; {
		var img *image.RGBA
		if first && t.fresh && t.Frame() != nil {
			img = t.Frame()
		} else {
			var err error
			if img, err = t.Refresh(); err != nil {
				return strip.Strip{}, nil, err
			}
		}
		first = false
		if l.layout.Page(img) == loc.page {
			parsed := band.Parse(img)
			if l.bandMatches(loc.page, parsed, img) {
				s := parsed[loc.n-1]
				if !s.Present {
					return s, img, errors.New("the show does not use this strip")
				}
				return s, img, nil
			}
		}
		if err := t.Context().Err(); err != nil {
			return strip.Strip{}, nil, err
		}
		if time.Now().After(deadline) {
			return strip.Strip{}, nil, fmt.Errorf("the console did not settle on the %s page", loc.page)
		}
	}
}

// watch polls region (empty means whole screen) until ok says the strip
// is as wanted, or wait passes. It returns the last reading.
func (l *Live) watch(t *Turn, loc where, region image.Rectangle, wait time.Duration, ok func(strip.Strip, *image.RGBA) bool) (strip.Strip, bool, error) {
	band := l.layout.Bands[loc.page]
	var s strip.Strip
	for deadline := time.Now().Add(wait); ; {
		img, err := t.RefreshRect(region)
		if err != nil {
			return s, false, err
		}
		s = band.Parse(img)[loc.n-1]
		if ok(s, img) {
			return s, true, nil
		}
		if err := t.Context().Err(); err != nil {
			return s, false, err
		}
		if time.Now().After(deadline) {
			return s, false, nil
		}
	}
}

// park moves the pointer off the strip's cells: the console tints the
// cell under the pointer, which could make a lit solo read as unlit.
func (l *Live) park(t *Turn, loc where) {
	if p, ok := l.layout.Bands[loc.page].ClickPoint(loc.n); ok {
		t.Session().PointerMove(image.Pt(p.X, p.Y-60)) // above the band; a move selects nothing
	}
}

// setCell makes a mute or solo cell match want. The console only has a
// toggle, so the cell is read before every click: a click is sent only
// when a fresh reading shows the wrong state. A swallowed click is then
// retried, and a click that worked but showed late cannot be doubled
// unless the screen took longer than times.cell to change.
func (l *Live) setCell(t *Turn, id string, loc where, param string, want bool) (string, error) {
	band := l.layout.Bands[loc.page]
	is := func(s strip.Strip) bool {
		if param == "solo" {
			return s.Solo
		}
		return s.Mute
	}
	x, _ := band.X(loc.n)
	y := band.MuteY
	if param == "solo" {
		y = band.SoloY
	}
	clicked := false
	for attempt := 0; attempt < l.times.attempts; attempt++ {
		s, _, err := l.read(t, loc)
		if err != nil {
			return "", err
		}
		l.tr.step("read")
		if is(s) == want {
			if clicked {
				t.Set(id, want, FromClient)
			} else {
				t.Set(id, want, FromConsole) // it was already so
			}
			return fmt.Sprint(want), nil
		}
		if err := t.Screen().ClickAtWith(param+" cell of "+id, image.Pt(x+6, y), vnc.HoldFast); err != nil {
			return "", err
		}
		clicked = true
		l.park(t, loc)
		l.tr.step("click")
		s, ok, err := l.watch(t, loc, band.Bounds(), l.times.cell, func(s strip.Strip, _ *image.RGBA) bool { return is(s) == want })
		if err != nil {
			return "", err
		}
		l.tr.step("verify")
		if ok {
			t.Set(id, want, FromClient)
			return fmt.Sprint(is(s)), nil
		}
	}
	return fmt.Sprint(!want), fmt.Errorf("%s did not change after %d clicks", param, l.times.attempts)
}

// faderText is what to type into the fader box for a value. Only a
// number goes out: text the console cannot parse sets the fader to
// 0 dB (spike 20).
func faderText(v float64) (string, error) {
	if v == FaderOff {
		return "-150", nil // the console shows -INF
	}
	if math.IsNaN(v) || v < FaderMin || v > FaderMax {
		return "", fmt.Errorf("%v dB is not a fader value", v)
	}
	return strconv.FormatFloat(v, 'f', 1, 64), nil
}

// sameSpot reports whether the band, showing a fader at shown dB,
// agrees with value: the cap is within a pixel of where value puts it.
func sameSpot(band strip.Band, value, shown float64) bool {
	row := func(v float64) int {
		if v <= FaderOff {
			return band.Row(math.Inf(-1))
		}
		return band.Row(v)
	}
	d := row(value) - row(shown)
	return d >= -1 && d <= 1
}

// track is a fader on the screen that can be dragged: the selected
// channel's large fader in the panel, or a strip's small one in the band.
type track struct {
	needsSelect bool                              // the strip must be selected first
	capRow      func(img *image.RGBA) (int, bool) // the cap's top row
	point       func(row int) image.Point         // where the pointer holds a cap at row
	row         func(db float64) int
	db          func(row int) float64
	infRow      int             // the cap's top row at minus infinity
	bounds      image.Rectangle // what to watch after a drag
	what        string          // for the log
}

// panelTrack is the selected channel's large fader.
func (l *Live) panelTrack() track {
	f := l.layout.Panel.Fader
	return track{needsSelect: true, capRow: f.CapRow, point: func(row int) image.Point { return image.Pt(f.X, row+f.Grab) },
		row: f.Row, db: f.DB, infRow: f.InfRow, bounds: f.Bounds(), what: "large fader"}
}

// bandTrack is the strip's own small fader in the band. Dragging it
// needs no select, but a pixel is worth about three of the large one's.
func (l *Live) bandTrack(loc where) track {
	band := l.layout.Bands[loc.page]
	return track{
		capRow: func(img *image.RGBA) (int, bool) { r, _, ok := band.CapRow(img, loc.n); return r, ok },
		point:  func(row int) image.Point { return band.FaderPoint(loc.n, row) },
		row:    band.Row, db: band.DB, infRow: band.InfRow, bounds: band.Bounds(), what: "small fader"}
}

// dragFader moves a fader to the pixel nearest a value: press on the
// cap, move, release. It drags the selected channel's large fader, or
// with miniFaders the strip's small one in the band. Both follow the
// pointer pixel for pixel (spike 20), so the result is good to one
// pixel of travel: on the large fader about a quarter dB above -20,
// on the small one about 0.75 dB; coarser below.
func (l *Live) dragFader(t *Turn, id string, loc where, want float64, before Control, known bool) (string, error) {
	if _, err := faderText(want); err != nil {
		return "", err
	}
	band := l.layout.Bands[loc.page]
	f := l.panelTrack()
	if l.miniFaders {
		f = l.bandTrack(loc)
	}
	off := want <= FaderOff
	target := f.infRow
	if !off {
		target = f.row(want)
	}
	reached := ""
	if g := l.grip; g != nil {
		// The button is already down on this fader: one move does it.
		if t.Session() != g.sess {
			l.grip = nil // the connection was replaced; nothing is held now
		} else {
			to := target
			if off {
				to += 6
			}
			return l.gripMove(t, g, want, to, off)
		}
	}
	for attempt := 0; attempt < l.times.attempts; attempt++ {
		s, img, err := l.read(t, loc)
		if err != nil {
			return reached, err
		}
		l.tr.step("read")
		if !s.HasFader {
			return reached, errors.New("no fader found on this strip")
		}
		shown := faderValue(s.FaderDB)
		reached = formatDB(shown)
		if s.Touched && time.Since(l.released[id]) > ownMark {
			// Touched just after this program let go is its own mark.
			l.noteHeld(t, id, loc, attempt, img)
			return reached, ErrHeld
		}
		if attempt == 0 && known && l.operatorMoved(id, band, before, shown) {
			delete(l.exact, id)
			t.SetApprox(id, shown, FromConsole)
			return reached, ErrOperatorMoved
		}
		if f.needsSelect {
			// The screen just read usually shows the strip already selected
			// (every write after the first of a finger's drag): then there
			// is nothing to select and no reason to wait for another frame.
			if !band.IsSelected(img, loc.n) {
				if err := t.Select(loc.n); err != nil {
					return reached, err
				}
				l.tr.step("select")
				if img, err = t.RefreshRect(l.layout.Panel.FaderBounds()); err != nil {
					return reached, err
				}
			}
			if l.layout.Panel.BoxState(img) == strip.BoxOpen {
				// Someone left the value box open; close it, entering nothing.
				if err := t.Screen().Key("close the fader box", vnc.KeyEscape); err != nil {
					return reached, err
				}
				t.fresh = false
				continue
			}
		}
		l.tr.step("look")
		cur, ok := f.capRow(img)
		if !ok || (f.needsSelect && !band.IsSelected(img, loc.n)) {
			t.fresh = false
			continue // the panel is still drawing, or the selection moved
		}
		done := func(row int) (string, error) {
			l.exact[id] = want
			t.SetApprox(id, want, FromClient)
			if off {
				return "-INF", nil
			}
			return formatDB(f.db(row)), nil
		}
		// After a drag, one pixel either way is as good as the console
		// gives: some rows the cap never settles on, and a one-pixel
		// drag towards them does nothing (seen on the console: three
		// tries, 2.5 s). A fader already on the row is left alone.
		near := func(row int) bool { return row >= target-1 && row <= target+1 }
		if cur == target {
			return done(cur)
		}
		to := target
		if off {
			to += 6 // push past the bottom; the fader stops at its end
		}
		from, dest := f.point(cur), f.point(to)
		if l.holdFaders {
			// Press and move, and keep the button down for what follows.
			l.lastUp.id = id // for dropGrip, should this press come to nothing
			if err := l.grab(t, f.what+" of "+id, from, dest); err != nil {
				return reached, err
			}
		} else {
			if err := t.Screen().Drag(f.what+" of "+id, from, dest, 1, l.times.dragHold); err != nil {
				return reached, err
			}
			// The console goes on drawing the cap as touched for a moment
			// after the button comes up (seen 18–34 ms after, 16 Dec 2026):
			// that mark is this program's own, not the operator's.
			l.released[id] = time.Now()
			l.lastUp = buttonUp{id: id, at: time.Now(), how: "drag"}
			l.park(t, loc)
		}
		l.tr.step("drag")
		now := cur
		_, ok, err = l.watch(t, loc, f.bounds, l.times.drag, func(s strip.Strip, img *image.RGBA) bool {
			r, found := f.capRow(img)
			if found {
				now = r
				return near(r)
			}
			// A held cap may be drawn in another colour; then go by
			// the band's small fader.
			return l.holdFaders && s.HasFader && sameSpot(band, want, faderValue(s.FaderDB))
		})
		if err != nil {
			l.dropGrip(t, id, dest)
			return reached, err
		}
		if l.holdFaders {
			if ok {
				l.grip = &grip{id: id, loc: loc, fader: f, sess: t.Session(), at: dest, last: time.Now()}
				l.armRelease()
			} else {
				l.dropGrip(t, id, dest)
			}
		}
		l.tr.step("verify")
		reached = formatDB(faderValue(f.db(now)))
		if ok {
			return done(now)
		}
		// Wherever it stopped is the console's value now.
		delete(l.exact, id)
		t.SetApprox(id, faderValue(f.db(now)), FromClient)
	}
	return reached, fmt.Errorf("the fader did not reach %s after %d attempts", formatDB(want), l.times.attempts)
}

// buttonUp is the last time this program released the mouse button on
// a fader or knob. It is kept only to explain a touched mark in the log.
type buttonUp struct {
	id  string
	at  time.Time
	how string
}

// noteHeld logs what was seen when a write was refused because the
// fader looked touched: the cap's colour, and what this program last
// did with the mouse button. A touched mark that is this program's own
// shows here as a recent release of the same fader. img, the frame the
// mark was read from, is saved with the write's log entry.
func (l *Live) noteHeld(t *Turn, id string, loc where, attempt int, img *image.RGBA) {
	band := l.layout.Bands[loc.page]
	cap := "cap not found"
	if row, _, ok := band.CapRow(img, loc.n); ok {
		c := img.RGBAAt(band.FaderPoint(loc.n, row).X, row)
		cap = fmt.Sprintf("cap row %d colour %02x%02x%02x (blue-red %d, touched above 6)", row, c.R, c.G, c.B, int(c.B)-int(c.R))
	}
	ago := func(at time.Time) string {
		if at.IsZero() {
			return "never"
		}
		return fmt.Sprintf("%d ms ago", time.Since(at).Milliseconds())
	}
	up := "none"
	if !l.lastUp.at.IsZero() {
		up = fmt.Sprintf("%s on %s %s", l.lastUp.how, l.lastUp.id, ago(l.lastUp.at))
	}
	grip := "none"
	if g := l.grip; g != nil {
		grip = fmt.Sprintf("%s, last value %s", g.id, ago(g.last))
	}
	l.log.Record("held", fmt.Sprintf("%s attempt %d: %s; this fader let go %s (allowance %d ms); last button-up: %s; grip now: %s; frame reused from this turn: %v; hold %v mini %v",
		id, attempt+1, cap, ago(l.released[id]), ownMark.Milliseconds(), up, grip, t.fresh, l.holdFaders, l.miniFaders), nil)
	l.heldShot = img
}

// grip is a fader or send knob the mouse button is being held on.
type grip struct {
	id      string
	loc     where
	fader   track       // the fader held, when send is false
	sess    Session     // the connection the button is down on
	at      image.Point // where the pointer is
	last    time.Time   // when the last value came
	send    bool        // true for an aux send knob, false for a fader
	sendPos int         // knob position at at, when send is true
}

// grab presses on the cap and moves it, leaving the button down.
func (l *Live) grab(t *Turn, what string, from, to image.Point) error {
	s := t.Session()
	err := s.PointerDown(from)
	if err == nil {
		time.Sleep(l.times.dragHold)
		err = s.PointerMove(to)
	}
	if err != nil {
		s.PointerUp(from) // do not leave it down
	}
	l.log.Record("grab", what, err)
	return err
}

// dropGrip releases a button pressed by grab that did not become a grip.
func (l *Live) dropGrip(t *Turn, id string, at image.Point) {
	if l.holdFaders && l.grip == nil {
		t.Session().PointerUp(at)
		l.released[id] = time.Now() // as after a drag: the touched mark that lingers is ours
		l.lastUp.at, l.lastUp.how = time.Now(), "grab that did not become a grip"
	}
}

// gripMove moves a held fader to row to. Nothing is read back: the
// fader follows the pointer, and the band is read again once it is let
// go.
func (l *Live) gripMove(t *Turn, g *grip, want float64, to int, off bool) (string, error) {
	f := g.fader
	dest := f.point(to)
	if dest != g.at {
		if err := t.Session().PointerMove(dest); err != nil {
			l.grip = nil // the connection broke; the button went with it
			if l.gripTimer != nil {
				l.gripTimer.Stop()
			}
			return "", err
		}
		g.at = dest
	}
	g.last = time.Now()
	l.exact[g.id] = want
	t.SetApprox(g.id, want, FromClient)
	l.armRelease()
	l.tr.step("move")
	if off {
		return "-INF", nil
	}
	return formatDB(f.db(to)), nil
}

// letGo releases the held fader or send knob, if there is one.
func (l *Live) letGo(t *Turn) {
	g := l.grip
	if g == nil {
		return
	}
	l.grip = nil
	if l.gripTimer != nil {
		l.gripTimer.Stop()
	}
	if t.Session() != g.sess {
		return // that connection is gone, and its button with it
	}
	err := t.Session().PointerUp(g.at)
	what := g.fader.what + " of " + g.id
	if g.send {
		what = "send knob of " + g.id
	}
	l.log.Record("let go", what, err)
	l.lastUp = buttonUp{id: g.id, at: time.Now(), how: "let go"}
	if g.send {
		l.parkSends(t)
		l.flushSends()
	} else {
		l.released[g.id] = time.Now()
		l.park(t, g.loc)
	}
}

// armRelease lets the held fader go once no value has come for
// times.gripIdle: the finger has stopped or lifted, and the operator
// should have the fader back.
func (l *Live) armRelease() {
	if l.gripTimer != nil {
		l.gripTimer.Stop()
	}
	idle := l.times.gripIdle
	l.gripTimer = time.AfterFunc(idle, func() {
		l.Do(context.Background(), Command{Name: "release fader", Priority: Write, Run: func(t *Turn) error {
			if g := l.grip; g != nil {
				if time.Since(g.last) >= idle {
					l.letGo(t)
				} else {
					l.armRelease()
				}
			}
			return nil
		}})
	})
}

// setFader types an exact value into the selected channel's fader box.
func (l *Live) setFader(t *Turn, id string, loc where, want float64, before Control, known bool) (string, error) {
	text, err := faderText(want)
	if err != nil {
		return "", err
	}
	band := l.layout.Bands[loc.page]
	panel := l.layout.Panel
	box := image.Pt(panel.FaderBox[0], panel.FaderBox[1])
	reached := ""
	for attempt := 0; attempt < l.times.attempts; attempt++ {
		s, _, err := l.read(t, loc)
		if err != nil {
			return reached, err
		}
		if !s.HasFader {
			return reached, errors.New("no fader found on this strip")
		}
		shown := faderValue(s.FaderDB)
		reached = formatDB(shown)
		if s.Touched {
			return reached, ErrHeld
		}
		if attempt == 0 && known && l.operatorMoved(id, band, before, shown) {
			delete(l.exact, id)
			t.SetApprox(id, shown, FromConsole)
			return reached, ErrOperatorMoved
		}
		if e, ok := l.exact[id]; ok && e == want && sameSpot(band, want, shown) {
			return formatDB(want), nil // already there, exactly
		}

		if err := t.Select(loc.n); err != nil {
			return reached, err
		}
		img, err := t.Refresh()
		if err != nil {
			return reached, err
		}
		switch panel.BoxState(img) {
		case strip.BoxMissing:
			return reached, errors.New("this channel's panel has no fader box where one is expected")
		case strip.BoxOpen:
			// Left open by someone; close it without entering anything.
			if err := t.Screen().Key("close the fader box", vnc.KeyEscape); err != nil {
				return reached, err
			}
			t.fresh = false
			continue
		}
		// The box ignores a click unless the pointer has rested on it
		// first. Measured on the console: after 350 ms of rest 21 of 21
		// clicks opened it; after 250 ms about a third did.
		if err := t.Session().PointerMove(box); err != nil {
			return reached, err
		}
		select {
		case <-time.After(l.times.boxRest):
		case <-t.Context().Done():
			return reached, t.Context().Err()
		}
		if err := t.Screen().ClickAtWith("fader box of "+id, box, l.boxHold); err != nil {
			return reached, err
		}
		// Nothing is typed until the box is seen open on the right
		// channel: keys sent anywhere else could do anything.
		_, open, err := l.watch(t, loc, image.Rectangle{}, l.times.boxOpen, func(s strip.Strip, img *image.RGBA) bool {
			return panel.BoxState(img) == strip.BoxOpen
		})
		if err != nil {
			return reached, err
		}
		if !open {
			continue
		}
		if img, err = t.Refresh(); err != nil {
			return reached, err
		}
		if !band.IsSelected(img, loc.n) || panel.BoxState(img) != strip.BoxOpen {
			// The selection moved under us. Close the box and start again.
			if err := t.Screen().Key("close the fader box", vnc.KeyEscape); err != nil {
				return reached, err
			}
			t.fresh = false
			continue
		}
		if err := t.Screen().Type("fader value for "+id, text); err != nil {
			return reached, err
		}
		if err := t.Screen().Key("enter the fader value", vnc.KeyEnter); err != nil {
			return reached, err
		}
		s, ok, err := l.watch(t, loc, image.Rectangle{}, l.times.fader, func(s strip.Strip, img *image.RGBA) bool {
			return panel.BoxState(img) == strip.BoxClosed && s.HasFader && sameSpot(band, want, faderValue(s.FaderDB))
		})
		if err != nil {
			return reached, err
		}
		if s.HasFader {
			reached = formatDB(faderValue(s.FaderDB))
		}
		if ok {
			// The band agrees to within a pixel, and typed values land
			// exactly (spike 20), so the value is recorded as typed.
			l.exact[id] = want
			t.Set(id, want, FromClient)
			return formatDB(want), nil
		}
		if img, err := t.Refresh(); err == nil && panel.BoxState(img) == strip.BoxOpen {
			if err := t.Screen().Key("close the fader box", vnc.KeyEscape); err != nil {
				return reached, err
			}
			t.fresh = false
		}
	}
	return reached, fmt.Errorf("the fader did not reach %s after %d attempts", formatDB(want), l.times.attempts)
}

// operatorMoved reports whether a fader now showing shown dB was moved
// on the console since before was read, rather than by this program.
func (l *Live) operatorMoved(id string, band strip.Band, before Control, shown float64) bool {
	was, ok := before.Value.(float64)
	if !ok || sameSpot(band, was, shown) {
		return false
	}
	if e, ok := l.exact[id]; ok && sameSpot(band, e, shown) {
		return false // it is where this program last put it
	}
	return true
}

func formatDB(v float64) string {
	if v <= FaderOff {
		return "-INF"
	}
	return strconv.FormatFloat(v, 'f', 1, 64) + " dB"
}
