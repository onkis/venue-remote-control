package strip_test

import (
	"testing"

	"github.com/onkis/venue-remote-control/assets"
	"github.com/onkis/venue-remote-control/internal/strip"
	"github.com/onkis/venue-remote-control/internal/text"
)

func fieldFont(t testing.TB) *text.Font {
	t.Helper()
	f, err := assets.FieldFont("3.1.1.286")
	if err != nil {
		t.Fatal(err)
	}
	return f
}

type bandWant struct {
	gain, q, freq float64
}

func TestEQReadsEveryField(t *testing.T) {
	layout, font := layout(t), fieldFont(t)
	type want struct {
		hi, himid, lomid, lo bandWant
		hpf                  float64
	}
	same := want{bandWant{13.2, 10, 8890}, bandWant{0, 0.87, 3960}, bandWant{-2.2, 0.99, 889}, bandWant{3.3, 1.49, 247}, 90}
	with := func(w want, change func(*want)) want { change(&w); return w }
	cases := map[string]want{
		"inputs.png":      {bandWant{-0.6, 0.64, 20000}, bandWant{0.2, 1.67, 3480}, bandWant{-0.6, 4.90, 412}, bandWant{-1.1, 0.81, 782}, 500},
		"eq/a.png":        {bandWant{0.4, 0.85, 5810}, bandWant{-0.2, 2.20, 2810}, bandWant{0.2, 1.70, 606}, bandWant{0, 2.95, 175}, 171},
		"eq/b.png":        with(same, func(w *want) { w.hi = bandWant{0, 0.73, 8890} }),
		"eq/eq-out.png":   with(same, func(w *want) { w.hi = bandWant{0, 0.73, 8890} }),
		"eq/hi-out.png":   with(same, func(w *want) { w.hi = bandWant{0, 0.73, 8890} }),
		"eq/hi-shelf.png": with(same, func(w *want) { w.hi = bandWant{0, 0.73, 8890} }),
		"eq/hpf-out.png":  with(same, func(w *want) { w.lo.freq = 200 }),
		"eq/q402.png":     with(same, func(w *want) { w.hi = bandWant{0, 4.02, 8890} }),
		"eq/gain13.png":   same,
		"eq/q091.png":     with(same, func(w *want) { w.hi.q = 0.91 }),
		"eq/gain15.png":   with(same, func(w *want) { w.hi, w.lo.freq = bandWant{15, 10, 11250}, 200 }),
		"eq/q010.png":     with(same, func(w *want) { w.hi, w.lo.freq = bandWant{15, 0.10, 11250}, 200 }),
		"eq/gain-18.png":  with(same, func(w *want) { w.hi, w.lo.freq = bandWant{-18, 10, 11250}, 200 }),
		"eq/gain18.png":   with(same, func(w *want) { w.hi, w.lo.freq = bandWant{18, 10, 11250}, 200 }),
	}
	for file, w := range cases {
		img := loadPNG(t, screens+file)
		eq := layout.Panel.EQ.Read(img, font)
		for name, bw := range map[string]bandWant{"hi": w.hi, "himid": w.himid, "lomid": w.lomid, "lo": w.lo} {
			b := eq.Bands[name]
			for field, got := range map[string]strip.Number{"gain": b.Gain, "q": b.Q, "freq": b.Freq} {
				wantV := map[string]float64{"gain": bw.gain, "q": bw.q, "freq": bw.freq}[field]
				if !got.OK || got.Value != wantV {
					t.Errorf("%s %s %s = %v (read %v), want %v", file, name, field, got.Value, got.OK, wantV)
				}
			}
		}
		if hpf := layout.Panel.HPF.Read(img, font); !hpf.Freq.OK || hpf.Freq.Value != w.hpf {
			t.Errorf("%s hpf = %v (read %v), want %v", file, hpf.Freq.Value, hpf.Freq.OK, w.hpf)
		}
	}
}

func TestEQReadsTheSwitches(t *testing.T) {
	layout, font := layout(t), fieldFont(t)
	type sw struct{ on, analog, hiOn, hiShelf, loShelf, hpfOn bool }
	base := sw{on: true, hiOn: true, hiShelf: true, hpfOn: true}
	for file, w := range map[string]sw{
		"eq/b.png":        base,
		"eq/eq-out.png":   {hiOn: true, hiShelf: true, hpfOn: true},
		"eq/hi-out.png":   {on: true, hiShelf: true, hpfOn: true},
		"eq/hi-shelf.png": {on: true, hiOn: true, hpfOn: true},
		"eq/hpf-out.png":  {on: true, hiOn: true, hiShelf: true},
		"eq/gain13.png":   {on: true, hiOn: true, hpfOn: true},
		"eq/lo-shelf.png": {on: true, hiOn: true, hiShelf: true, loShelf: true, hpfOn: true},
	} {
		img := loadPNG(t, screens+file)
		eq := layout.Panel.EQ.Read(img, font)
		hpf := layout.Panel.HPF.Read(img, font)
		hi, lo := eq.Bands["hi"], eq.Bands["lo"]
		got := sw{eq.On, eq.Analog, hi.On, hi.Shelf, lo.Shelf, hpf.On}
		if got != w || !hi.ShelfOK || !lo.ShelfOK {
			t.Errorf("%s: got %+v, want %+v", file, got, w)
		}
		for _, name := range []string{"himid", "lomid", "lo"} {
			if !eq.Bands[name].On {
				t.Errorf("%s: %s reads as out", file, name)
			}
		}
		if eq.Bands["himid"].ShelfOK {
			t.Errorf("%s: a middle band has no bell/shelf button", file)
		}
	}
}

// In analog mode the Hi and Lo bands have no Q field and no bell/shelf
// button, and the two middle bands show a bandwidth.
func TestEQAnalogMode(t *testing.T) {
	layout, font := layout(t), fieldFont(t)
	eq := layout.Panel.EQ.Read(loadPNG(t, screens+"eq/analog.png"), font)
	if !eq.Analog || !eq.On {
		t.Fatalf("analog %v on %v", eq.Analog, eq.On)
	}
	hi, lo := eq.Bands["hi"], eq.Bands["lo"]
	if hi.Q.OK || lo.Q.OK || hi.ShelfOK || lo.ShelfOK {
		t.Errorf("hi %+v lo %+v: want no Q and no shelf button", hi, lo)
	}
	if !hi.Gain.OK || hi.Gain.Value != 13.2 || !lo.Freq.OK || lo.Freq.Value != 200 {
		t.Errorf("hi gain %+v, lo freq %+v", hi.Gain, lo.Freq)
	}
	if q := eq.Bands["himid"].Q; !q.OK || q.Value != 1.14 {
		t.Errorf("himid bandwidth %+v, want 1.14", q)
	}
}

// A field open for typing is white with its text selected. It is not
// read; the others still are.
func TestEQFieldOpenIsNotRead(t *testing.T) {
	layout, font := layout(t), fieldFont(t)
	eq := layout.Panel.EQ.Read(loadPNG(t, screens+"eq/field-open.png"), font)
	if f := eq.Bands["hi"].Freq; f.OK {
		t.Errorf("the open field read as %v", f.Value)
	}
	if g := eq.Bands["hi"].Gain; !g.OK || g.Value != 13.2 {
		t.Errorf("hi gain %+v, want 13.2", g)
	}
}

func TestFieldOpen(t *testing.T) {
	l := layout(t)
	open := l.Panel.EQ.Field("hi", "freq")
	img := loadPNG(t, screens+"eq/field-open.png")
	for _, r := range append(l.Panel.EQ.Fields(), l.Panel.HPF.FreqRect()) {
		if got := strip.FieldOpen(img, r); got != (r == open) {
			t.Errorf("field %v open = %v", r, got)
		}
	}
	for _, f := range []string{"eq/b.png", "eq/eq-out.png", "eq/analog.png", "inputs.png"} {
		img := loadPNG(t, screens+f)
		for _, r := range append(l.Panel.EQ.Fields(), l.Panel.HPF.FreqRect()) {
			if strip.FieldOpen(img, r) {
				t.Errorf("%s: field %v reads as open", f, r)
			}
		}
	}
}
