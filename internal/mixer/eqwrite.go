package mixer

import (
	"errors"
	"fmt"
	"image"
	"maps"
	"math"
	"strconv"
	"time"

	"github.com/onkis/venue-remote-control/internal/strip"
	"github.com/onkis/venue-remote-control/internal/vnc"
)

// EQ writes (spec 46). The channel is selected, and stays selected. A
// switch is read first and clicked only if wrong. A number is typed
// into its field, only once the field is seen open on that channel,
// and the field is then read back.

// eqText is what to type into a field for a value. Only a number goes
// out: text the console cannot parse resets a control (spike 20).
func eqText(param string, v float64) string {
	switch param {
	case "gain":
		return strconv.FormatFloat(v, 'f', 1, 64)
	case "q":
		return strconv.FormatFloat(v, 'f', 2, 64)
	}
	return strconv.FormatFloat(math.Round(v), 'f', 0, 64) // freq, in Hz
}

// eqShown formats a field's value for the action log.
func eqShown(param string, v float64) string {
	switch param {
	case "gain":
		return formatDB(v)
	case "q":
		return strconv.FormatFloat(v, 'f', 2, 64)
	}
	return strconv.FormatFloat(v, 'f', 0, 64) + " Hz"
}

// eqNear reports whether the field shows what was asked for. The
// console rounds what is typed to the steps of its own control.
func eqNear(param string, want, got float64) bool {
	d := math.Abs(want - got)
	switch param {
	case "gain":
		return d < 0.051
	case "q":
		return d <= math.Max(0.021, want*0.03)
	}
	return d <= math.Max(1, want*0.02)
}

// eqPanel selects the channel if needed and returns a reading of its EQ
// block and filter, by control id, once the panel can be trusted to
// show that channel (as sendPanel does).
func (l *Live) eqPanel(t *Turn, loc where, stripID string, ch int) (map[string]any, *image.RGBA, error) {
	_, img, err := l.read(t, loc)
	if err != nil {
		return nil, nil, err
	}
	band, panel := l.layout.Bands[loc.page], l.layout.Panel
	reading := func(img *image.RGBA) map[string]any { return l.panelReading(ch, img) }
	box := panel.NameRect()
	if band.IsSelected(img, loc.n) && l.name.sel == stripID && l.name.done {
		return reading(img), img, nil // the frame reader already trusts it
	}
	var before []byte
	if !band.IsSelected(img, loc.n) {
		before = boxPixels(img, box)
		if err := t.Select(loc.n); err != nil {
			return nil, nil, err
		}
		l.tr.step("select")
	}
	// A channel selected for its EQ stays selected (spec 42).
	t.Keep()
	l.noSel = 0
	t.Set(SelectedControl, stripID, FromClient)
	start := time.Now()
	var lastPix []byte
	var last map[string]any
	for {
		if img, err = t.Refresh(); err != nil {
			return nil, nil, err
		}
		if band.IsSelected(img, loc.n) {
			pix, got := boxPixels(img, box), reading(img)
			changed := before == nil || string(pix) != string(before) || time.Since(start) >= l.nameTimes.settle
			if changed && last != nil && string(pix) == string(lastPix) && maps.Equal(got, last) {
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

// panelReading is what the selected channel's panel shows, by control
// id: the EQ block, the filter, the input section and the dynamics.
func (l *Live) panelReading(ch int, img *image.RGBA) map[string]any {
	panel := l.layout.Panel
	got := eqControls(ch, panel.EQ.Read(img, l.fieldFont), panel.HPF.Read(img, l.fieldFont))
	if panel.Input.Present() {
		maps.Copy(got, inputControls(ch, panel.Input.Read(img, l.fieldFont)))
	}
	if l.readsDirect() {
		got[InputID(ch, "direct", "read")] = false // a one-shot (spec 51)
	}
	if d := panel.Dyn; d.Present() {
		maps.Copy(got, dynControls(ch, d.Comp.Read(img, l.fieldFont), d.Gate.Read(img, l.fieldFont), d.CompKey.Read(img, l.fieldFont), d.GateKey.Read(img, l.fieldFont)))
	}
	return got
}

// eqOpenField returns a number field of the panel that is open for
// typing, if any.
func (l *Live) eqOpenField(img *image.RGBA) bool {
	panel := l.layout.Panel
	fields := append(panel.EQ.Fields(), panel.HPF.FreqRect())
	if panel.Input.Present() {
		fields = append(fields, panel.Input.Fields()...)
	}
	if panel.Dyn.Present() {
		fields = append(fields, panel.Dyn.Fields()...)
	}
	for _, r := range fields {
		if strip.FieldOpen(img, r) {
			return true
		}
	}
	return false
}

// setEQ makes one EQ or filter control of input channel ch match want.
func (l *Live) setEQ(t *Turn, id string, loc where, ch int, section, band, param string, want any) (string, error) {
	if !l.layout.Panel.EQ.Present() || l.fieldFont == nil {
		return "", fmt.Errorf("changing the EQ is not built for this console version: %w", ErrNoWrites)
	}
	if b, ok := want.(bool); ok {
		return l.setEQSwitch(t, id, loc, ch, section, band, param, b)
	}
	return l.setEQNumber(t, id, loc, ch, section, band, param, want.(float64))
}

func (l *Live) setEQSwitch(t *Turn, id string, loc where, ch int, section, band, param string, want bool) (string, error) {
	panel := l.layout.Panel
	var p image.Point
	switch {
	case section == "hpf":
		p = panel.HPF.InClick()
	case band == "" && param == "on":
		p = panel.EQ.OnClick()
	case band == "":
		p = panel.EQ.AnalogClick()
	case param == "on":
		p = panel.EQ.Bands[band].InClick()
	default:
		p = panel.EQ.Bands[band].BellClick()
	}
	return l.setPanelSwitch(t, id, loc, ch, p, param+" switch of "+id, want,
		"the panel does not show this switch (the Hi and Lo bands have no bell/shelf switch in analog mode)")
}

// setPanelSwitch makes a switch of the selected channel's panel show
// want, clicking p only while a fresh reading shows it wrong, and
// watching for the change.
func (l *Live) setPanelSwitch(t *Turn, id string, loc where, ch int, p image.Point, what string, want bool, missing string) (string, error) {
	panel := l.layout.Panel
	stripID := StripID("in", ch)
	clicked := false
	for attempt := 0; attempt < l.times.attempts; attempt++ {
		cur, _, err := l.eqPanel(t, loc, stripID, ch)
		if err != nil {
			return "", err
		}
		l.tr.step("panel")
		is, shown := cur[id].(bool)
		if !shown {
			return "", errors.New(missing)
		}
		if is == want {
			from := FromConsole
			if clicked {
				from = FromClient
			}
			t.Set(id, want, from)
			return fmt.Sprint(want), nil
		}
		if err := t.Screen().ClickAtWith(what, p, vnc.HoldFast); err != nil {
			return "", err
		}
		clicked = true
		t.Session().PointerMove(panel.EQ.Park())
		l.tr.step("click")
		for deadline := time.Now().Add(l.times.cell); time.Now().Before(deadline); {
			img, err := t.Refresh()
			if err != nil {
				return "", err
			}
			got := l.panelReading(ch, img)
			if v, ok := got[id].(bool); ok && v == want && l.layout.Bands[loc.page].IsSelected(img, loc.n) {
				l.tr.step("verify")
				t.Set(id, want, FromClient)
				return fmt.Sprint(want), nil
			}
		}
		t.fresh = false
		l.tr.step("verify")
	}
	return fmt.Sprint(!want), fmt.Errorf("the switch did not change after %d clicks", l.times.attempts)
}

func (l *Live) setEQNumber(t *Turn, id string, loc where, ch int, section, band, param string, want float64) (string, error) {
	panel := l.layout.Panel
	field := panel.HPF.FreqRect()
	if section == "eq" {
		field = panel.EQ.Field(band, param)
	}
	return l.setPanelNumber(t, id, loc, ch, panelField{
		rect:    func(map[string]any) image.Rectangle { return field },
		what:    param,
		text:    func(v float64) string { return eqText(param, v) },
		shown:   func(v float64) string { return eqShown(param, v) },
		near:    func(want, got float64) bool { return eqNear(param, want, got) },
		missing: "the panel does not show this field (the Hi and Lo bands have no Q in analog mode)",
	}, want)
}

// panelField describes a number field of the panel for setPanelNumber.
type panelField struct {
	// rect is the field, given the panel's reading (the gain field
	// moves on a stereo channel).
	rect func(cur map[string]any) image.Rectangle
	what string // for the action log: "gain"
	// text is what to type for a value; shown how a value reads in the
	// log and errors; near whether the field shows what was asked.
	text    func(float64) string
	shown   func(float64) string
	near    func(want, got float64) bool
	missing string // the error when the panel does not show the field
}

// setPanelNumber types want into a number field of the selected
// channel's panel, once the field is seen open on that channel, and
// reads it back.
func (l *Live) setPanelNumber(t *Turn, id string, loc where, ch int, f panelField, want float64) (string, error) {
	stripID := StripID("in", ch)
	bandLayout := l.layout.Bands[loc.page]
	return l.typeNumber(t, id, f, want, fieldTarget{
		look: func() (map[string]any, *image.RGBA, error) {
			cur, img, err := l.eqPanel(t, loc, stripID, ch)
			l.tr.step("panel")
			return cur, img, err
		},
		rect:    f.rect,
		anyOpen: l.eqOpenField,
		read: func(img *image.RGBA) (float64, bool) {
			v, ok := l.panelReading(ch, img)[id].(float64)
			return v, ok
		},
		still: func(img *image.RGBA) bool { return bandLayout.IsSelected(img, loc.n) },
		park:  l.layout.Panel.EQ.Park(),
	})
}

// fieldTarget is where typeNumber finds a number field and its reading.
type fieldTarget struct {
	// look returns a fresh reading by control id, once it can be trusted
	// to show the right channel.
	look func() (map[string]any, *image.RGBA, error)
	// rect is the field, given that reading.
	rect func(cur map[string]any) image.Rectangle
	// anyOpen reports whether some number field is open for typing.
	anyOpen func(img *image.RGBA) bool
	// read is the field's value in a frame that may be fresh only near it.
	read func(img *image.RGBA) (float64, bool)
	// still reports, once the field is open, that the screen still shows
	// the right channel.
	still func(img *image.RGBA) bool
	// park is where the pointer rests clear of every field.
	park image.Point
}

// typeNumber types want into the number field of control id, once the
// field is seen open on the right channel, and reads it back.
func (l *Live) typeNumber(t *Turn, id string, f panelField, want float64, tg fieldTarget) (string, error) {
	param := f.what
	closeField := func() error {
		t.fresh = false
		return t.Screen().Key("close the field", vnc.KeyEscape)
	}
	reached := ""
	parked := false
	for attempt := 0; attempt < l.times.attempts; attempt++ {
		cur, img, err := tg.look()
		if err != nil {
			return reached, err
		}
		if tg.anyOpen(img) {
			// Left open by someone; close it without entering anything.
			if err := closeField(); err != nil {
				return reached, err
			}
			continue
		}
		before, shown := cur[id].(float64)
		field := tg.rect(cur)
		if !shown && !field.Empty() && !parked {
			// The mouse pointer resting on the field hides its number:
			// move it away and look again.
			parked = true
			t.Session().PointerMove(tg.park)
			t.fresh = false
			attempt--
			continue
		}
		if !shown || field.Empty() {
			return reached, errors.New(f.missing)
		}
		reached = f.shown(before)
		if f.text(before) == f.text(want) {
			t.Set(id, want, FromConsole) // it was already so
			return reached, nil
		}
		// Two clicks on one spot in quick succession are a double-click,
		// which does not open the field: successive clicks alternate
		// between two spots well apart.
		l.fieldSide = !l.fieldSide
		at := image.Pt(field.Min.X+field.Dx()/2-10, field.Min.Y+field.Dy()/2)
		if l.fieldSide {
			at.X += 20
		}
		// As for the fader box, the pointer rests on the field before
		// the click.
		if err := t.Session().PointerMove(at); err != nil {
			return reached, err
		}
		select {
		case <-time.After(l.times.fieldRest):
		case <-t.Context().Done():
			return reached, t.Context().Err()
		}
		if err := t.Screen().ClickAtWith(param+" field of "+id, at, l.boxHold); err != nil {
			return reached, err
		}
		l.tr.step("click")
		// Nothing is typed until the field is seen open on the right
		// channel: keys sent anywhere else could do anything.
		// Only the field is asked for: a whole-screen update takes
		// longer, and the selection was read a moment ago.
		near := field.Inset(-6)
		open := false
		for deadline := time.Now().Add(l.times.boxOpen); !open; {
			if img, err = t.RefreshRect(near); err != nil {
				return reached, err
			}
			open = strip.FieldOpen(img, field)
			if time.Now().After(deadline) {
				break
			}
		}
		if !open {
			// The pointer, resting on the field, would hide its number
			// from the next reading.
			t.Session().PointerMove(tg.park)
			t.fresh = false
			continue
		}
		if !tg.still(img) {
			// The selection moved under us. Close the field and start again.
			if err := closeField(); err != nil {
				return reached, err
			}
			continue
		}
		l.tr.step("open")
		if err := t.Screen().Type(param+" value for "+id, f.text(want)); err != nil {
			return reached, err
		}
		if err := t.Screen().Key("enter the value", vnc.KeyEnter); err != nil {
			return reached, err
		}
		t.Session().PointerMove(tg.park)
		// The field closes and shows what the console made of it.
		var got float64
		var have, closed bool
		for deadline := time.Now().Add(l.times.fader); ; {
			if img, err = t.RefreshRect(near); err != nil {
				return reached, err
			}
			closed = !strip.FieldOpen(img, field)
			if got, have = tg.read(img); closed && have && f.near(want, got) {
				l.tr.step("verify")
				t.Set(id, got, FromClient)
				return f.shown(got), nil
			}
			if time.Now().After(deadline) {
				break
			}
		}
		l.tr.step("verify")
		if !closed {
			if err := closeField(); err != nil {
				return reached, err
			}
			continue
		}
		if have {
			reached = f.shown(got)
			if got != before {
				// The console took the number and made something else
				// of it: outside the control's range, most likely.
				t.Set(id, got, FromConsole)
				return reached, fmt.Errorf("the console set %s, not %s", reached, f.shown(want))
			}
		}
		t.fresh = false
	}
	return reached, fmt.Errorf("the field did not take %s after %d attempts", f.shown(want), l.times.attempts)
}
