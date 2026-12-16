package mixer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/onkis/venue-remote-control/internal/strip"
	"github.com/onkis/venue-remote-control/internal/vnc"
)

// Aux sends. The console shows a channel's sends only while that
// channel is selected, in the Aux Sends block of its panel, so:
//
//   - Reading is free whenever an input channel is selected: every
//     send's ON and PRE, and its level as far as the knob's ring of 15
//     lights tells (several dB either way; marked Approx).
//   - A names sweep (names.go) selects every channel, so it reads every
//     send of every channel on the way.
//   - Setting a level presses the knob, which makes its name field show
//     the exact level, drags it and reads the field again. That value
//     is exact and is kept while the ring still agrees with it.

// sendTimes are how long a send write waits for the screen.
type sendTimes struct {
	panel time.Duration // the panel to show a newly selected channel
	value time.Duration // the name field to show the level after a press or a move
	moves int           // pointer moves tried before giving up
}

var defaultSendTimes = sendTimes{panel: 2 * time.Second, value: 700 * time.Millisecond, moves: 6}

// savedSend is one cached control of a send.
type savedSend struct {
	Value  any  `json:"v"`
	Approx bool `json:"approx,omitempty"`
}

// sendReader is the state of reading the Aux Sends block. Owner
// goroutine only.
type sendReader struct {
	sel       string       // the strip the last reading belongs to
	last      []strip.Send // that reading, published once seen twice
	published bool         // last has already been published for sel
	readAt    map[string]time.Time
	// exact holds levels read from a held knob's name field, by control
	// id. One is kept while the ring's lights agree with it.
	exact map[string]float64
	saved map[string]savedSend // every send control known, for the cache
	dirty bool
	times sendTimes
}

// readsSends reports whether selecting strip id shows aux sends this
// program reads: input channels only.
func (l *Live) readsSends(id string) bool {
	return l.layout.Panel.Sends.Count > 0 && l.nameFont != nil && strings.HasPrefix(id, "in.")
}

// sendLevel is a level in the form State holds.
func sendLevel(db float64) float64 {
	if math.IsInf(db, -1) || db < FaderMin {
		return FaderOff
	}
	return db
}

// readSends reads the Aux Sends block once the name reader trusts the
// panel to belong to the selected channel, and publishes a reading it
// has seen on two frames running: the panel is redrawn in pieces.
func (l *Live) readSends(t *Turn, page string, img *image.RGBA) {
	r := &l.send
	id := l.name.sel
	if page != PageInputs || !l.name.done || !l.readsSends(id) {
		r.sel, r.last, r.published = "", nil, false
		return
	}
	got := l.layout.Panel.Sends.Read(img)
	if id != r.sel || !slices.Equal(got, r.last) {
		r.sel, r.last, r.published = id, got, false
		t.Revisit()
		return
	}
	if r.published {
		return
	}
	r.published = true
	l.publishSends(t, id, got)
}

// source is the knob that carries aux n's send: its own, or for the
// second aux of a stereo pair the first's.
func source(sends []strip.Send, aux int) (int, bool) {
	if aux < 1 || aux > len(sends) {
		return 0, false
	}
	if sends[aux-1].Present {
		return aux, true
	}
	if aux%2 == 0 && sends[aux-2].Present && sends[aux-2].Stereo {
		return aux - 1, true
	}
	return 0, false
}

func (l *Live) publishSends(t *Turn, id string, sends []strip.Send) {
	r := &l.send
	ch, _ := strconv.Atoi(strings.TrimPrefix(id, "in."))
	layout := l.layout.Panel.Sends
	for aux := 1; aux <= len(sends) && aux <= Auxes; aux++ {
		src, ok := source(sends, aux)
		if !ok {
			continue
		}
		s := sends[src-1]
		l.keepSend(t, SendID(ch, aux, "on"), s.On, false, FromConsole)
		l.keepSend(t, SendID(ch, aux, "pre"), s.Pre, false, FromConsole)
		lid := SendID(ch, aux, "level")
		if v, ok := r.exact[lid]; ok {
			lo, hi := layout.LitRange(s.Lit)
			if p := layout.Position(v); p >= lo && p <= hi {
				l.keepSend(t, lid, v, false, FromConsole)
				continue
			}
			delete(r.exact, lid) // it was turned on the console
		}
		l.keepSend(t, lid, sendLevel(layout.LitDB(s.Lit)), s.Lit > 0, FromConsole)
	}
	r.readAt[id] = time.Now()
	if r.dirty {
		r.dirty = false
		l.saveSends()
	}
}

// keepSend publishes one send control and notes it for the cache.
func (l *Live) keepSend(t *Turn, id string, value any, approx bool, from Origin) {
	if approx {
		t.SetApprox(id, value, from)
	} else {
		t.Set(id, value, from)
	}
	if c := (savedSend{Value: value, Approx: approx}); l.send.saved[id] != c {
		l.send.saved[id] = c
		l.send.dirty = true
	}
}

// loadSends reads the cached sends and returns their ids in order.
// NewLive publishes them marked FromCache until read again.
func (l *Live) loadSends() []string {
	if l.sendCache == "" {
		return nil
	}
	data, err := os.ReadFile(l.sendCache)
	if err != nil {
		return nil
	}
	var f map[string]savedSend
	if json.Unmarshal(data, &f) != nil {
		return nil
	}
	var ids []string
	for id, c := range f {
		_, _, part, ok := ParseSend(id)
		if !ok {
			continue
		}
		switch v := c.Value.(type) {
		case float64:
			if part != "level" {
				continue
			}
			if !c.Approx {
				l.send.exact[id] = v
			}
		case bool:
			if part == "level" {
				continue
			}
		default:
			continue
		}
		l.send.saved[id] = c
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// saveSends writes every send known. Errors are not fatal: the cache
// only saves a sweep at the next start.
func (l *Live) saveSends() {
	if l.sendCache == "" {
		return
	}
	data, err := json.Marshal(l.send.saved)
	if err != nil {
		return
	}
	tmp := l.sendCache + ".tmp"
	if os.MkdirAll(filepath.Dir(l.sendCache), 0o755) != nil || os.WriteFile(tmp, append(data, '\n'), 0o644) != nil {
		return
	}
	os.Rename(tmp, l.sendCache)
}

// sendPanel selects the channel if needed and returns its Aux Sends
// block once the panel can be trusted to show that channel: the name
// box has changed (or had time to) and two frames running agree.
func (l *Live) sendPanel(t *Turn, loc where, stripID string) ([]strip.Send, *image.RGBA, error) {
	_, img, err := l.read(t, loc)
	if err != nil {
		return nil, nil, err
	}
	band, layout := l.layout.Bands[loc.page], l.layout.Panel.Sends
	box := l.layout.Panel.NameRect()
	if band.IsSelected(img, loc.n) && l.name.sel == stripID && l.name.done {
		return layout.Read(img), img, nil // the frame reader already trusts it
	}
	var before []byte
	if !band.IsSelected(img, loc.n) {
		before = boxPixels(img, box)
		if err := t.Select(loc.n); err != nil {
			return nil, nil, err
		}
		l.tr.step("select")
	}
	start := time.Now()
	var lastPix []byte
	var last []strip.Send
	for {
		if img, err = t.Refresh(); err != nil {
			return nil, nil, err
		}
		if band.IsSelected(img, loc.n) {
			pix, got := boxPixels(img, box), layout.Read(img)
			changed := before == nil || !slices.Equal(pix, before) || time.Since(start) >= l.nameTimes.settle
			if changed && last != nil && slices.Equal(pix, lastPix) && slices.Equal(got, last) {
				return got, img, nil
			}
			lastPix, last = pix, got
		}
		if err := t.Context().Err(); err != nil {
			return nil, nil, err
		}
		if time.Since(start) > l.send.times.panel {
			return nil, nil, errors.New("the channel's panel did not settle")
		}
	}
}

// ReadSends selects input channel ch and reads its aux sends from its
// panel, changing nothing else. The Hub puts the operator's selection
// back afterwards.
func (l *Live) ReadSends(ctx context.Context, ch int) error {
	id := StripID("in", ch)
	loc, ok := l.where[id]
	if !ok || !l.readsSends(id) {
		return fmt.Errorf("%s: its sends cannot be read", id)
	}
	return l.Do(ctx, Command{Name: "read the sends of " + id, Key: id + ".sends", Priority: Read, Run: func(t *Turn) error {
		l.letGo(t)
		sends, _, err := l.sendPanel(t, loc, id)
		if err != nil {
			return err
		}
		l.publishSends(t, id, sends)
		return nil
	}})
}

// parkSends moves the pointer onto the block's title, off every knob
// and button: the console tints what the pointer rests on.
func (l *Live) parkSends(t *Turn) {
	k := l.layout.Panel.Sends.Knob(1)
	t.Session().PointerMove(image.Pt(k.X+85, k.Y-36))
}

// setSendSwitch makes a send's ON or PRE match want. Both are toggles,
// so, as for a mute, a click is sent only after a fresh reading shows
// the wrong state.
func (l *Live) setSendSwitch(t *Turn, id string, loc where, ch, aux int, part string, want bool) (string, error) {
	layout := l.layout.Panel.Sends
	stripID := StripID("in", ch)
	is := func(s strip.Send) bool {
		if part == "pre" {
			return s.Pre
		}
		return s.On
	}
	clicked := false
	for attempt := 0; attempt < l.times.attempts; attempt++ {
		sends, _, err := l.sendPanel(t, loc, stripID)
		if err != nil {
			return "", err
		}
		l.tr.step("panel")
		src, ok := source(sends, aux)
		if !ok {
			return "", fmt.Errorf("the panel shows no send to aux %d", aux)
		}
		s := sends[src-1]
		if is(s) == want {
			from := FromConsole
			if clicked {
				from = FromClient
			}
			l.keepSend(t, id, want, false, from)
			l.flushSends()
			return fmt.Sprint(want), nil
		}
		k := layout.Knob(src)
		p := image.Pt(k.X+layout.On[0], k.Y+layout.On[1]+4)
		if part == "pre" {
			off := layout.Pre
			if s.Stereo {
				off = layout.PreStereo
			}
			p = image.Pt(k.X+off[0]+8, k.Y+off[1]) // the middle of the switch
		}
		if err := t.Screen().ClickAtWith(fmt.Sprintf("%s of %s", part, id), p, vnc.HoldFast); err != nil {
			return "", err
		}
		clicked = true
		l.parkSends(t)
		l.tr.step("click")
		sendsRect := layout.Bounds()
		for deadline := time.Now().Add(l.times.cell); time.Now().Before(deadline); {
			img, err := t.RefreshRect(sendsRect)
			if err != nil {
				return "", err
			}
			if got := layout.Read(img); src <= len(got) && got[src-1].Present && is(got[src-1]) == want {
				l.send.sel, l.send.last, l.send.published = stripID, got, true
				l.tr.step("verify")
				l.keepSend(t, id, want, false, FromClient)
				l.flushSends()
				return fmt.Sprint(want), nil
			}
		}
		t.fresh = false
		l.tr.step("verify")
	}
	return fmt.Sprint(!want), fmt.Errorf("%s did not change after %d clicks", part, l.times.attempts)
}

func (l *Live) flushSends() {
	if l.send.dirty {
		l.send.dirty = false
		l.saveSends()
	}
}

// sendValue parses what a held knob's name field shows: "-12.5 dB" or
// "-INF". ok is false while the field shows the aux's name, or a digit
// pair the value font does not know.
func sendValue(text string) (float64, bool) {
	s := strings.ReplaceAll(text, " ", "")
	if s == "-INF" {
		return FaderOff, true
	}
	s, found := strings.CutSuffix(s, "dB")
	if !found || s == "" || (s[0] != '-' && s[0] != '+') {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// setSendLevel sets a send's level: press the knob, read the level its
// name field then shows, drag one pixel for each position of the taper,
// read again, let go. The knob has 61 positions a pixel apart, about
// 0.7 dB above -20 dB and coarser below. A long drag can land a little
// between two of them, so the result is whatever the field then shows,
// within half a position of the request.
func (l *Live) setSendLevel(t *Turn, id string, loc where, ch, aux int, want float64) (string, error) {
	if l.valueFont == nil {
		return "", fmt.Errorf("setting a send level is not built for this console version: %w", ErrNoWrites)
	}
	layout := l.layout.Panel.Sends
	target := layout.Position(want)
	if want <= FaderOff {
		target = 0
	}
	if g := l.grip; g != nil && g.send {
		if t.Session() != g.sess {
			l.grip = nil
		} else if target > 0 {
			return l.gripSendMove(t, g, target)
		} else {
			// Off overshoots past position 0; let go and use the verified path.
			l.letGo(t)
		}
	}
	sends, _, err := l.sendPanel(t, loc, StripID("in", ch))
	if err != nil {
		return "", err
	}
	l.tr.step("panel")
	src, ok := source(sends, aux)
	if !ok {
		return "", fmt.Errorf("the panel shows no send to aux %d", aux)
	}
	// A level this program set, still where it put it: nothing to do.
	if v, ok := l.send.exact[id]; ok && layout.Position(v) == target && (v > FaderOff) == (target > 0) {
		if lo, hi := layout.LitRange(sends[src-1].Lit); target >= lo && target <= hi {
			return formatDB(v), nil
		}
	}
	k, box := layout.Knob(src), layout.ValueRect(src)
	sess := t.Session()
	at := k
	if err := sess.PointerDown(at); err != nil {
		return "", err
	}
	released := false
	release := func() {
		if !released {
			released = true
			sess.PointerUp(at)
			l.parkSends(t)
		}
	}
	defer release()
	// value waits for the field to show a level other than not.
	value := func(not float64, any bool) (float64, bool, error) {
		var v float64
		var ok bool
		for deadline := time.Now().Add(l.send.times.value); ; {
			img, err := t.RefreshRect(box)
			if err != nil {
				return 0, false, err
			}
			if v, ok = sendValue(l.valueFont.ReadRow(img, box)); ok && (any || v != not) {
				return v, true, nil
			}
			if time.Now().After(deadline) {
				return v, ok, nil
			}
		}
	}
	pos := func(v float64) int {
		if v <= FaderOff {
			return 0
		}
		return layout.Position(v)
	}
	v, ok, err := value(0, true)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.New("the knob's field did not show a level this program can read")
	}
	l.tr.step("press")
	reached := formatDB(v)
	for move := 0; pos(v) != target || (v <= FaderOff) != (target == 0); move++ {
		if move == l.send.times.moves {
			return reached, fmt.Errorf("the send stopped at %s", reached)
		}
		if target == 0 {
			// Past the bottom is still minus infinity: overshoot, as a
			// drag can land between positions (-127 dB was seen).
			at.Y += pos(v) + 8
		} else {
			at.Y -= target - pos(v) // one pixel up is one position up
		}
		if err := sess.PointerMove(at); err != nil {
			return reached, err
		}
		next, ok, err := value(v, false)
		if err != nil {
			return reached, err
		}
		if !ok {
			return reached, errors.New("the knob's field stopped showing a level this program can read")
		}
		v, reached = next, formatDB(next)
	}
	l.tr.step("move")
	if l.holdFaders && target > 0 {
		released = true // keep the button down for further drag values
		l.grip = &grip{id: id, loc: loc, sess: sess, at: at, last: time.Now(), send: true, sendPos: pos(v)}
		l.armRelease()
		l.send.exact[id] = v
		l.keepSend(t, id, v, false, FromClient)
		return reached, nil
	}
	release()
	l.send.exact[id] = v
	l.keepSend(t, id, v, false, FromClient)
	l.flushSends()
	return reached, nil
}

// gripSendMove moves a held send knob to position target with one pointer move.
func (l *Live) gripSendMove(t *Turn, g *grip, target int) (string, error) {
	layout := l.layout.Panel.Sends
	if delta := target - g.sendPos; delta != 0 {
		dest := image.Pt(g.at.X, g.at.Y-delta)
		if err := t.Session().PointerMove(dest); err != nil {
			l.grip = nil
			if l.gripTimer != nil {
				l.gripTimer.Stop()
			}
			return "", err
		}
		g.at = dest
		g.sendPos = target
	}
	g.last = time.Now()
	v := sendLevel(layout.DB(target))
	l.send.exact[g.id] = v
	l.keepSend(t, g.id, v, false, FromClient)
	l.armRelease()
	l.tr.step("move")
	return formatDB(v), nil
}
