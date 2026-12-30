package mixer

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/onkis/venue-remote-control/internal/strip"
	"github.com/onkis/venue-remote-control/internal/vnc"
)

// The Comp/Lim and Exp/Gate blocks on the console (specs 49 and 50).
// They are read with the EQ block (readEQ publishes panelReading) and
// written as the EQ is: switches are clicked only while a fresh reading
// shows them wrong, and numbers are typed into their fields and read
// back.
//
// Not read: the gate's key source and pickoff (dark text on a light
// box). LISTEN is not a control at all (spec 49). The meters are not controls: onFrame puts them in the
// meter frame (MeterFrame.Dyn).

// dynControls lists what a reading of the dynamics blocks says, by
// control id. A processor's side-chain is there only while its tab is
// in front.
func dynControls(ch int, comp, gate strip.Dyn, compKey, gateKey strip.Key) map[string]any {
	out := map[string]any{
		DynID(ch, "comp", "on"): comp.On,
		DynID(ch, "gate", "on"): gate.On,
	}
	number := func(id string, n strip.Number) {
		if n.OK {
			out[id] = n.Value
		}
	}
	for proc, d := range map[string]strip.Dyn{"comp": comp, "gate": gate} {
		for param, n := range d.Params {
			number(DynID(ch, proc, param), n)
		}
	}
	for proc, key := range map[string]strip.Key{"comp": compKey, "gate": gateKey} {
		if key.Front {
			out[KeyTabID(ch)] = proc
			out[DynID(ch, proc, "key.on")] = key.KeyOn
			out[DynID(ch, proc, "key.lpf.on")] = key.LPFOn
			out[DynID(ch, proc, "key.hpf.on")] = key.HPFOn
			number(DynID(ch, proc, "key.lpf.freq"), key.LPF)
			number(DynID(ch, proc, "key.hpf.freq"), key.HPF)
		}
	}
	return out
}

// dynMeter is the selected channel's gain reduction as the panel's
// meters show it.
func (l *Live) dynMeter(id string, img *image.RGBA) *DynMeter {
	d := l.layout.Panel.Dyn
	if !d.Present() {
		return nil
	}
	return &DynMeter{
		Strip: id,
		Comp:  d.Comp.MeterDB(d.Comp.LitSegments(img)),
		Gate:  d.Gate.MeterDB(d.Gate.LitSegments(img)),
	}
}

// dynText is what to type for a value: the console's own units, and
// no more figures than it shows. The attack field takes microseconds
// whatever it shows (typing "200" gives "200 us"; write-test,
// 2026-12-30); the other times take milliseconds.
func dynText(param string, v float64) string {
	switch {
	case param == "attack":
		return strconv.FormatFloat(math.Round(sig3(v)*1000), 'f', 0, 64)
	case param == "threshold" || param == "gain" || param == "range":
		return strconv.FormatFloat(v, 'f', 1, 64)
	case param == "knee" || strings.HasSuffix(param, ".freq"):
		return strconv.FormatFloat(math.Round(v), 'f', 0, 64)
	}
	return strconv.FormatFloat(sig3(v), 'f', -1, 64) // times in ms, ratio
}

// dynShown formats a value for the action log.
func dynShown(param string, v float64) string {
	switch {
	case param == "threshold" || param == "gain" || param == "range":
		return formatDB(v)
	case param == "knee":
		return strconv.FormatFloat(v, 'f', 0, 64)
	case param == "ratio":
		return strconv.FormatFloat(v, 'f', -1, 64) + ":1"
	case strings.HasSuffix(param, ".freq"):
		return strconv.FormatFloat(v, 'f', 0, 64) + " Hz"
	}
	return strconv.FormatFloat(v, 'f', -1, 64) + " ms"
}

// dynNear reports whether the field shows what was asked for, to the
// three figures the console shows.
func dynNear(param string, want, got float64) bool {
	d := math.Abs(want - got)
	switch {
	case param == "threshold" || param == "gain" || param == "range":
		return d < 0.051
	case param == "knee":
		return d < 0.51
	case strings.HasSuffix(param, ".freq"):
		return d <= math.Max(1, want*0.02)
	}
	return d <= want*0.006
}

// setDyn makes one dynamics control of input channel ch match want.
func (l *Live) setDyn(t *Turn, id string, loc where, ch int, proc, param string, want any) (string, error) {
	dyn := l.layout.Panel.Dyn
	if !dyn.Present() || l.fieldFont == nil {
		return "", fmt.Errorf("the dynamics are not built for this console version: %w", ErrNoWrites)
	}
	if proc == "key" { // which side-chain tab is in front
		key, tab := dyn.CompKey, "C/L Sidechain"
		if want == "gate" {
			key, tab = dyn.GateKey, "E/G Sidechain"
		}
		if err := l.keyInFront(t, loc, ch, key, tab); err != nil {
			return "", err
		}
		t.Set(id, want, FromClient)
		return fmt.Sprint(want), nil
	}
	block, key, tab := dyn.Comp, dyn.CompKey, "C/L Sidechain"
	if proc == "gate" {
		block, key, tab = dyn.Gate, dyn.GateKey, "E/G Sidechain"
	}
	if strings.HasPrefix(param, "key.") {
		if err := l.keyInFront(t, loc, ch, key, tab); err != nil {
			return "", err
		}
	}
	if b, ok := want.(bool); ok {
		var p image.Point
		switch param {
		case "on":
			p = block.OnClick()
		case "key.on":
			p = image.Pt(key.KeyIn[0]+9, key.KeyIn[1])
		case "key.lpf.on":
			p = image.Pt(key.LPFIn[0], key.LPFIn[1])
		case "key.hpf.on":
			p = image.Pt(key.HPFIn[0], key.HPFIn[1])
		default:
			return "", fmt.Errorf("%s cannot be changed on the console: %w", id, ErrNoWrites)
		}
		return l.setPanelSwitch(t, id, loc, ch, p, param+" switch of "+id, b, "the panel does not show the "+proc+" block")
	}
	field := block.Field(param)
	switch param {
	case "key.lpf.freq":
		field = rectOf(key.LPF)
	case "key.hpf.freq":
		field = rectOf(key.HPF)
	}
	if field.Empty() {
		return "", fmt.Errorf("%s cannot be changed on the console: %w", id, ErrNoWrites)
	}
	return l.setPanelNumber(t, id, loc, ch, panelField{
		rect:    func(map[string]any) image.Rectangle { return field },
		what:    proc + " " + param,
		text:    func(v float64) string { return dynText(param, v) },
		shown:   func(v float64) string { return dynShown(param, v) },
		near:    func(want, got float64) bool { return dynNear(param, want, got) },
		missing: "the panel does not show the " + proc + " " + param,
	}, want.(float64))
}

func rectOf(r [4]int) image.Rectangle { return image.Rect(r[0], r[1], r[2], r[3]) }

// keyInFront brings a processor's tab to the front of the side-chain
// block if the other one is there. Only the view changes.
func (l *Live) keyInFront(t *Turn, loc where, ch int, key strip.KeyLayout, tab string) error {
	for attempt := 0; attempt < l.times.attempts; attempt++ {
		_, img, err := l.eqPanel(t, loc, StripID("in", ch), ch)
		if err != nil {
			return err
		}
		if key.InFront(img) {
			return nil
		}
		if err := t.Screen().ClickAtWith(tab+" tab", image.Pt(key.Tab[0], key.Tab[1]), vnc.HoldFast); err != nil {
			return err
		}
		t.Session().PointerMove(l.layout.Panel.EQ.Park())
		l.tr.step("click")
		for deadline := time.Now().Add(l.times.cell); time.Now().Before(deadline); {
			if img, err = t.Refresh(); err != nil {
				return err
			}
			if key.InFront(img) {
				return nil
			}
		}
		t.fresh = false
	}
	return fmt.Errorf("the %s tab did not come to the front", tab)
}
