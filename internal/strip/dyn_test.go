package strip_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/onkis/venue-remote-control/internal/strip"
)

// The dynamics frames of 30 Dec 2026: ch 25 (Stage 35), each changing
// one thing from the frame before, so settings carry over; and ch 28
// (Ipod, stereo) as it was afterwards.

type compWant struct {
	on                                          bool
	threshold, attack, release, ratio, knee, gn float64
}

func (w compWant) params() map[string]float64 {
	return map[string]float64{"threshold": w.threshold, "attack": w.attack, "release": w.release, "ratio": w.ratio, "knee": w.knee, "gain": w.gn}
}

func TestDynReadsTheComp(t *testing.T) {
	layout, font := layout(t), fieldFont(t)
	c := compWant{false, -5.1, 5, 500, 2.5, 30, 0.9}
	frames := []struct {
		file    string
		change  func(*compWant)
		covered string // a field under the mouse pointer in the shot
	}{
		{"base", nil, ""},
		{"comp-in", func(w *compWant) { w.on = true }, ""},
		{"thresh-min", func(w *compWant) { w.threshold = -40 }, ""},
		{"thresh-max", func(w *compWant) { w.threshold = 20 }, ""},
		{"attack-min", func(w *compWant) { w.attack = 0.1 }, ""},
		{"attack-max", func(w *compWant) { w.attack = 200 }, ""},
		{"release-min", func(w *compWant) { w.release = 10 }, "gain"},
		{"release-max", func(w *compWant) { w.release = 4000 }, ""},
		{"ratio-min", func(w *compWant) { w.ratio = 1.25 }, ""},
		{"ratio-max", func(w *compWant) { w.ratio = 100 }, "attack"},
		{"knee-min", func(w *compWant) { w.knee = 0 }, ""},
		{"knee-max", func(w *compWant) { w.knee = 100 }, ""},
		{"gain-min", func(w *compWant) { w.gn = -40 }, ""},
		{"gain-max", func(w *compWant) { w.gn = 20 }, ""},
		{"lpf-in", nil, "release"},
		{"key-in", nil, ""},
		{"lpf-max", nil, ""},
		{"hpf-max", nil, ""},
	}
	for _, f := range frames {
		if f.change != nil {
			f.change(&c)
		}
		d := layout.Panel.Dyn.Comp.Read(loadPNG(t, screens+"dyn/"+f.file+".png"), font)
		if d.On != c.on {
			t.Errorf("%s: comp in = %v, want %v", f.file, d.On, c.on)
		}
		want := c.params()
		if f.covered != "" {
			if d.Params[f.covered].OK {
				t.Errorf("%s: %s read under the pointer", f.file, f.covered)
			}
			delete(want, f.covered)
			delete(d.Params, f.covered)
		}
		checkParams(t, f.file+" comp", d.Params, want)
	}
	d := layout.Panel.Dyn.Comp.Read(loadPNG(t, screens+"dyn/st-ch28.png"), font)
	checkParams(t, "st-ch28 comp", d.Params, compWant{false, -8.5, 10, 250, 79.1, 100, 0}.params())
}

func TestDynReadsTheGate(t *testing.T) {
	layout, font := layout(t), fieldFont(t)
	for file, want := range map[string]map[string]float64{
		"base":    {"threshold": -48.4, "attack": 0.041, "release": 774, "ratio": 4.48, "hold": 2000, "range": -28.5},
		"st-ch28": {"threshold": -42.7, "attack": 1, "release": 612, "ratio": 100, "hold": 165, "range": -20},
	} {
		d := layout.Panel.Dyn.Gate.Read(loadPNG(t, screens+"dyn/"+file+".png"), font)
		if d.On {
			t.Errorf("%s: gate in", file)
		}
		checkParams(t, file+" gate", d.Params, want)
	}
}

func checkParams(t *testing.T, what string, got map[string]strip.Number, want map[string]float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s: %d fields read, want %d", what, len(got), len(want))
	}
	for p, w := range want {
		g := got[p]
		if !g.OK || math.Abs(g.Value-w) > 1e-9 {
			t.Errorf("%s: %s = %v (read %v), want %v", what, p, g.Value, g.OK, w)
		}
	}
}

func TestDynReadsTheCompKey(t *testing.T) {
	layout, font := layout(t), fieldFont(t)
	type want struct {
		lpf, hpf            float64
		lpfOn, hpfOn, keyOn bool
	}
	for file, w := range map[string]want{
		"base":    {20000, 10, false, false, false},
		"lpf-in":  {20000, 10, true, false, false},
		"hpf-in":  {20000, 10, true, false, false}, // the click did not take
		"listen":  {20000, 10, true, false, false},
		"key-in":  {20000, 10, true, false, true},
		"lpf-max": {10, 10, true, false, true},
		"hpf-max": {10, 20000, true, true, true},
		"st-ch28": {20000, 10, false, false, false},
		// After write-test --comp: the LPF out at 10 Hz (the pointer,
		// on its IN button, hides the button).
		"lpf-out-10": {10, 20000, false, true, true},
	} {
		k := layout.Panel.Dyn.CompKey.Read(loadPNG(t, screens+"dyn/"+file+".png"), font)
		if !k.Front {
			t.Errorf("%s: the C/L tab is not seen in front", file)
			continue
		}
		if !k.LPF.OK || k.LPF.Value != w.lpf || !k.HPF.OK || k.HPF.Value != w.hpf {
			t.Errorf("%s: LPF %v (%v), HPF %v (%v); want %v, %v", file, k.LPF.Value, k.LPF.OK, k.HPF.Value, k.HPF.OK, w.lpf, w.hpf)
		}
		if k.LPFOn != w.lpfOn || k.HPFOn != w.hpfOn || k.KeyOn != w.keyOn {
			t.Errorf("%s: LPF in %v, HPF in %v, KEY IN %v; want %v, %v, %v", file, k.LPFOn, k.HPFOn, k.KeyOn, w.lpfOn, w.hpfOn, w.keyOn)
		}
	}
	// A frame with no panel there: nothing is in front.
	if k := layout.Panel.Dyn.CompKey.Read(loadPNG(t, screens+"snapshots-003.png"), font); k.Front {
		t.Error("snapshots-003: the C/L tab is seen in front on the Snapshots page")
	}
}

func TestDynMeters(t *testing.T) {
	l := layout(t).Panel.Dyn
	for file, want := range map[string]int{"comp-in": 0, "gr-lo": 0, "gr-mid": 7, "gr-high": 32} {
		img := loadPNG(t, screens+"dyn/"+file+".png")
		if n := l.Comp.LitSegments(img); n != want {
			t.Errorf("%s: %d comp segments lit, want %d", file, n, want)
		}
		if n := l.Gate.LitSegments(img); n != 0 {
			t.Errorf("%s: %d gate segments lit, want 0", file, n)
		}
	}
	for n, want := range map[int]float64{0: 0, 7: 3.5, 24: 12, 27: 16.5, 32: 24, 35: 28.5, 40: 28.5} {
		if got := l.Comp.MeterDB(n); math.Abs(got-want) > 1e-9 {
			t.Errorf("comp meter with %d lit = %v dB, want %v", n, got, want)
		}
	}
}

func TestDynFieldOpen(t *testing.T) {
	l := layout(t).Panel
	open := loadPNG(t, screens+"dyn/field-open-threshold.png")
	if !strip.FieldOpen(open, l.Dyn.Comp.Field("threshold")) {
		t.Error("the open threshold field is not seen open")
	}
	lpf := l.Dyn.Fields()[len(l.Dyn.Fields())-2]
	if !strip.FieldOpen(loadPNG(t, screens+"dyn/field-open-lpf.png"), lpf) {
		t.Error("the open LPF field is not seen open")
	}
	// No other field is open, on any frame of the panel.
	files := []string{"base", "comp-in", "thresh-max", "attack-min", "release-max", "ratio-max", "knee-max", "gain-min", "lpf-max", "hpf-max", "gr-high", "st-ch28", "field-open-threshold"}
	for _, file := range files {
		img := loadPNG(t, screens+"dyn/"+file+".png")
		fields := append(append(l.Dyn.Fields(), l.EQ.Fields()...), l.Input.Fields()...)
		for _, r := range append(fields, l.HPF.FreqRect()) {
			if r == l.Dyn.Comp.Field("threshold") && file == "field-open-threshold" {
				continue
			}
			if strip.FieldOpen(img, r) {
				t.Errorf("%s: field %v seen open", file, r)
			}
		}
	}
}

func TestDynReadsTheGateKey(t *testing.T) {
	layout, font := layout(t), fieldFont(t)
	img := loadPNG(t, screens+"dyn/eg-tab.png")
	if layout.Panel.Dyn.CompKey.Read(img, font).Front {
		t.Error("the C/L tab is seen in front behind the E/G tab")
	}
	k := layout.Panel.Dyn.GateKey.Read(img, font)
	if !k.Front || k.LPF.Value != 20000 || !k.LPF.OK || k.HPF.Value != 10 || !k.HPF.OK || k.LPFOn || k.HPFOn || !k.KeyOn {
		t.Errorf("gate key = %+v", k)
	}
	if layout.Panel.Dyn.GateKey.Read(loadPNG(t, screens+"dyn/base.png"), font).Front {
		t.Error("the E/G tab is seen in front on base")
	}
}

// A 4 touches the digit after it; each pair is its own glyph (43 once
// read as 48).
func TestDynReadsFortiesInTheKnee(t *testing.T) {
	layout, font := layout(t), fieldFont(t)
	for _, v := range []float64{40, 42, 43, 44, 45, 46, 47, 49} {
		file := fmt.Sprintf("dyn/knee-%v.png", v)
		n := layout.Panel.Dyn.Comp.Read(loadPNG(t, screens+file), font).Params["knee"]
		if !n.OK || n.Value != v {
			t.Errorf("%s: knee %v (read %v)", file, n.Value, n.OK)
		}
	}
}
