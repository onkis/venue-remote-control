package mixer

import (
	"errors"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/onkis/venue-remote-control/assets"
	"github.com/onkis/venue-remote-control/internal/screen"
	"github.com/onkis/venue-remote-control/internal/vnc"
)

func TestParseEQ(t *testing.T) {
	good := map[string][3]string{
		"in.6.eq.on":         {"eq", "", "on"},
		"in.6.eq.analog":     {"eq", "", "analog"},
		"in.6.eq.hi.gain":    {"eq", "hi", "gain"},
		"in.48.eq.himid.q":   {"eq", "himid", "q"},
		"in.1.eq.lomid.freq": {"eq", "lomid", "freq"},
		"in.6.eq.lo.on":      {"eq", "lo", "on"},
		"in.6.eq.hi.shelf":   {"eq", "hi", "shelf"},
		"in.6.eq.lo.shelf":   {"eq", "lo", "shelf"},
		"in.6.hpf.on":        {"hpf", "", "on"},
		"in.6.hpf.freq":      {"hpf", "", "freq"},
	}
	for id, want := range good {
		ch, section, band, param, ok := ParseEQ(id)
		if !ok || ch < 1 || [3]string{section, band, param} != want {
			t.Errorf("ParseEQ(%q) = %d %q %q %q %v", id, ch, section, band, param, ok)
		}
	}
	if id := EQID(6, "hi", "gain"); id != "in.6.eq.hi.gain" {
		t.Errorf("EQID = %q", id)
	}
	if EQID(6, "", "on") != "in.6.eq.on" || HPFID(6, "freq") != "in.6.hpf.freq" {
		t.Error("EQID or HPFID built the wrong id")
	}
	for _, id := range []string{"in.6.eq", "in.6.eq.gain", "in.6.eq.mid.gain", "in.6.eq.himid.shelf", "in.6.eq.hi.pan", "fx.1.eq.on",
		"in.0.eq.on", "in.49.eq.on", "in.06.eq.on", "in.6.hpf.q", "in.6.hpf.hi.freq", "in.6.send.3.level", "in.6.fader"} {
		if _, _, _, _, ok := ParseEQ(id); ok {
			t.Errorf("ParseEQ(%q) was accepted", id)
		}
	}
}

func TestCheckValueForEQ(t *testing.T) {
	cases := []struct {
		id      string
		in, out any
	}{
		{"in.6.eq.on", false, false},
		{"in.6.eq.hi.shelf", true, true},
		{"in.6.eq.hi.gain", 3.94, 3.9},
		{"in.6.eq.hi.gain", -18, -18.0},
		{"in.6.eq.lomid.freq", 141.4, 141.0},
		{"in.6.eq.himid.freq", 3484.0, 3480.0},
		{"in.6.eq.hi.freq", 20000.0, 20000.0},
		{"in.6.eq.lo.q", 1.894, 1.89},
		{"in.6.hpf.freq", 99.6, 100.0},
	}
	for _, c := range cases {
		got, err := CheckValue(c.id, c.in)
		if err != nil || got != c.out {
			t.Errorf("CheckValue(%s, %v) = %v, %v; want %v", c.id, c.in, got, err, c.out)
		}
	}
	for _, c := range []struct {
		id string
		in any
	}{{"in.6.eq.on", 1.0}, {"in.6.eq.hi.gain", 18.1}, {"in.6.eq.hi.gain", "3"}, {"in.6.eq.hi.freq", 19.0}, {"in.6.eq.hi.freq", 20001.0},
		{"in.6.eq.hi.q", 0.05}, {"in.6.eq.hi.q", 11.0}, {"in.6.hpf.on", "yes"}} {
		if _, err := CheckValue(c.id, c.in); err == nil {
			t.Errorf("CheckValue(%s, %v) was accepted", c.id, c.in)
		}
	}
}

func TestDemoSetsAnEQBand(t *testing.T) {
	d := newDemo(t, DemoOptions{})
	if v := d.State().Controls["in.1.eq.lo.gain"].Value; v != 4.0 {
		t.Fatalf("channel 1's low band starts at %v, want +4", v)
	}
	if err := d.Set(bg, "in.3.eq.himid.gain", 5.26); err != nil {
		t.Fatal(err)
	}
	if c := d.State().Controls["in.3.eq.himid.gain"]; c.Value != 5.3 || c.From != FromClient {
		t.Errorf("state = %+v, want 5.3 from the client", c)
	}
	if err := d.Set(bg, "in.3.eq.on", false); err != nil {
		t.Fatal(err)
	}
	if v := d.State().Controls["in.3.eq.on"].Value; v != false {
		t.Errorf("eq.on = %v", v)
	}
}

func TestLiveRefusesEQWritesForNow(t *testing.T) {
	l, d := newLive(t, "inputs.png")
	eventually(t, "the first read", func() bool { return l.State().Status.Page != "" })
	if err := l.Set(bg, "in.6.eq.hi.gain", 3.0); !errors.Is(err, ErrNoWrites) {
		t.Errorf("err = %v, want ErrNoWrites", err)
	}
	if a := did(d); len(a) != 0 {
		t.Errorf("actions = %+v, want none", a)
	}
}

func TestSelectedChannelsEQIsReadForFree(t *testing.T) {
	layout, err := assets.Layout("3.1.1.286")
	if err != nil {
		t.Fatal(err)
	}
	nameFont, _ := assets.NameFont("3.1.1.286")
	fieldFont, err := assets.FieldFont("3.1.1.286")
	if err != nil {
		t.Fatal(err)
	}
	d := screen.NewDryRun(loadPNG(t, "eq/a.png"))
	l, err := NewLive(dryRunSource{d}, layout, Options{PollWait: 2 * time.Millisecond, RestoreAfter: time.Hour, NameFont: nameFont,
		FieldFont: fieldFont, NoNameSweep: true, Log: screen.NewActionLog(&syncBuffer{}, t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	l.nameTimes.settle = 20 * time.Millisecond
	l.settle = 0
	t.Cleanup(l.Close)
	eventually(t, "the EQ", func() bool { return control(l, "in.8.hpf.freq").From == FromConsole })
	for id, want := range map[string]any{
		"console.selected":   "in.8",
		"in.8.eq.on":         true,
		"in.8.eq.analog":     false,
		"in.8.eq.hi.gain":    0.4,
		"in.8.eq.hi.q":       0.85,
		"in.8.eq.hi.freq":    5810.0,
		"in.8.eq.hi.on":      true,
		"in.8.eq.hi.shelf":   true,
		"in.8.eq.himid.gain": -0.2,
		"in.8.eq.himid.freq": 2810.0,
		"in.8.eq.lomid.q":    1.7,
		"in.8.eq.lomid.freq": 606.0,
		"in.8.eq.lo.gain":    0.0,
		"in.8.eq.lo.freq":    175.0,
		"in.8.eq.lo.shelf":   false,
		"in.8.hpf.on":        true,
		"in.8.hpf.freq":      171.0,
	} {
		if c := control(l, id); c.Value != want || c.Approx || c.From != FromConsole {
			t.Errorf("%s = %+v, want %v", id, c, want)
		}
	}
	if _, ok := l.State().Controls["in.8.eq.himid.shelf"]; ok {
		t.Error("a middle band has no shelf control")
	}
	if c := d.Clicks(); len(c) != 0 {
		t.Errorf("reading clicked: %v", c)
	}
}

// eqWriter is a Live over recorded screens of channel 25's panel that
// reads and sets the EQ.
func eqWriter(t *testing.T, frames ...string) (*Live, *screen.DryRun) {
	t.Helper()
	layout, err := assets.Layout("3.1.1.286")
	if err != nil {
		t.Fatal(err)
	}
	nameFont, _ := assets.NameFont("3.1.1.286")
	fieldFont, err := assets.FieldFont("3.1.1.286")
	if err != nil {
		t.Fatal(err)
	}
	var imgs []*image.RGBA
	for _, f := range frames {
		imgs = append(imgs, loadPNG(t, f))
	}
	d := screen.NewDryRun(imgs...)
	d.AdvanceOnKey(vnc.KeyEnter) // Enter in a field applies the value
	l, err := NewLive(dryRunSource{d}, layout, Options{PollWait: 2 * time.Millisecond, RestoreAfter: time.Hour, NameFont: nameFont,
		FieldFont: fieldFont, NoNameSweep: true, Log: screen.NewActionLog(&syncBuffer{}, t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	l.times = writeTimes{cell: 40 * time.Millisecond, boxOpen: 40 * time.Millisecond, fader: 40 * time.Millisecond, settle: 300 * time.Millisecond, attempts: 3}
	l.send.times.panel = 300 * time.Millisecond
	l.nameTimes.settle = 20 * time.Millisecond
	l.settle = 0
	t.Cleanup(l.Close)
	eventually(t, "the EQ", func() bool { return control(l, "in.25.hpf.freq").From == FromConsole })
	return l, d
}

func TestSetEQSwitchAlreadyRightSendsNoClick(t *testing.T) {
	l, d := eqWriter(t, "eq/b.png")
	if err := l.Set(bg, "in.25.eq.on", true); err != nil {
		t.Fatal(err)
	}
	if a := did(d); len(a) != 0 {
		t.Errorf("actions = %+v, want none", a)
	}
}

func TestSetEQSwitchClicksOnce(t *testing.T) {
	l, d := eqWriter(t, "eq/b.png", "eq/eq-out.png")
	if err := l.Set(bg, "in.25.eq.on", false); err != nil {
		t.Fatal(err)
	}
	if a := did(d); len(a) != 1 || a[0].Kind != "click" || a[0].At != image.Pt(521, 66) {
		t.Errorf("actions = %+v, want one click on EQ IN", a)
	}
	if c := control(l, "in.25.eq.on"); c.Value != false || c.From != FromClient {
		t.Errorf("state = %+v", c)
	}
}

func TestSetEQNumberTypesIntoTheOpenField(t *testing.T) {
	l, d := eqWriter(t, "eq/gain13.png", "eq/field-open.png", "eq/gain15.png")
	if err := l.Set(bg, "in.25.eq.hi.freq", 11250.0); err != nil {
		t.Fatal(err)
	}
	a := did(d)
	want := []screen.Action{
		{Kind: "click", At: image.Pt(580, 178), Hold: vnc.HoldFast},
		{Kind: "type", Text: "11250"},
		{Kind: "key", Key: vnc.KeyEnter},
	}
	if len(a) != len(want) {
		t.Fatalf("actions = %+v, want %+v", a, want)
	}
	for i := range want {
		if a[i] != want[i] {
			t.Errorf("action %d = %+v, want %+v", i, a[i], want[i])
		}
	}
	if c := control(l, "in.25.eq.hi.freq"); c.Value != 11250.0 || c.From != FromClient {
		t.Errorf("state = %+v", c)
	}
}

func TestSetEQNumberTypesNothingUnlessTheFieldOpens(t *testing.T) {
	l, d := eqWriter(t, "eq/gain13.png")
	if err := l.Set(bg, "in.25.eq.hi.freq", 5000.0); err == nil {
		t.Fatal("want an error: the field never opened")
	}
	for _, a := range did(d) {
		if a.Kind != "click" {
			t.Errorf("sent %+v to a field that was not open", a)
		}
	}
}

func TestSetEQNumberFailsWhenTheFieldShowsSomethingElse(t *testing.T) {
	l, _ := eqWriter(t, "eq/gain13.png", "eq/field-open.png", "eq/gain15.png")
	err := l.Set(bg, "in.25.eq.hi.freq", 5000.0)
	if err == nil || !strings.Contains(err.Error(), "the console set 11250 Hz") {
		t.Fatalf("err = %v, want the value the console set", err)
	}
	if c := control(l, "in.25.eq.hi.freq"); c.Value != 11250.0 {
		t.Errorf("state = %+v, want what the field shows", c)
	}
}

func TestEQText(t *testing.T) {
	for _, c := range []struct {
		param string
		v     float64
		want  string
	}{{"gain", -2, "-2.0"}, {"gain", 13.2, "13.2"}, {"q", 1.5, "1.50"}, {"freq", 3480, "3480"}, {"freq", 90, "90"}} {
		if got := eqText(c.param, c.v); got != c.want {
			t.Errorf("eqText(%s, %v) = %q, want %q", c.param, c.v, got, c.want)
		}
	}
}
