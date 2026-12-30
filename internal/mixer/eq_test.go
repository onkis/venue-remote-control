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

func TestParseInput(t *testing.T) {
	for _, id := range []string{"in.6.input.gain", "in.6.input.phantom", "in.6.input.pad", "in.6.input.phase", "in.6.delay.ms", "in.6.delay.on",
		"in.6.direct.on", "in.6.direct.patch", "in.6.direct.level", "in.6.direct.read", "in.6.bus.lr", "in.6.bus.cmono", "in.6.bus.stereo", "in.6.bus.1", "in.48.bus.8"} {
		if _, _, _, ok := ParseInput(id); !ok {
			t.Errorf("ParseInput(%q) was refused", id)
		}
	}
	for _, id := range []string{"in.6.input", "in.6.input.q", "in.6.bus.9", "in.6.bus.0", "in.6.bus.01", "fx.1.bus.lr", "in.49.bus.lr", "in.6.delay.ms.on", "in.6.eq.on"} {
		if _, _, _, ok := ParseInput(id); ok {
			t.Errorf("ParseInput(%q) was accepted", id)
		}
	}
	if InputID(6, "bus", "lr") != "in.6.bus.lr" {
		t.Error("InputID built the wrong id")
	}
}

func TestCheckValueForInput(t *testing.T) {
	if v, err := CheckValue("in.6.input.gain", 23.46); err != nil || v != 23.5 {
		t.Errorf("gain = %v, %v", v, err)
	}
	if v, err := CheckValue("in.6.delay.ms", 4.24); err != nil || v != 4.2 {
		t.Errorf("delay = %v, %v", v, err)
	}
	if v, err := CheckValue("in.6.bus.3", true); err != nil || v != true {
		t.Errorf("bus = %v, %v", v, err)
	}
	for _, c := range []struct {
		id string
		v  any
	}{{"in.6.input.gain", 70.0}, {"in.6.input.gain", -25.0}, {"in.6.delay.ms", -1.0}, {"in.6.delay.ms", 300.0}, {"in.6.input.phantom", 1.0}, {"in.6.bus.lr", "yes"}} {
		if _, err := CheckValue(c.id, c.v); err == nil {
			t.Errorf("CheckValue(%q, %v) was accepted", c.id, c.v)
		}
	}
	for _, id := range []string{"in.6.direct.patch", "in.6.input.source", "in.6.input.stereo"} {
		if _, err := CheckValue(id, "x"); !errors.Is(err, ErrReadOnly) {
			t.Errorf("%s: err = %v, want ErrReadOnly", id, err)
		}
	}
	if v, err := CheckValue("in.6.input.width", 49.6); err != nil || v != 50.0 {
		t.Errorf("width = %v, %v", v, err)
	}
	if v, err := CheckValue("in.6.input.offset", -1.26); err != nil || v != -1.3 {
		t.Errorf("offset = %v, %v", v, err)
	}
	if _, err := CheckValue("in.6.input.offset", 21.0); err == nil {
		t.Error("an offset of 21 dB was accepted")
	}
}

func TestDemoSetsTheInputSection(t *testing.T) {
	d := newDemo(t, DemoOptions{})
	if v := d.State().Controls["in.6.direct.patch"].Value; v != "S 6" {
		t.Fatalf("channel 6's direct out is patched to %v", v)
	}
	st := d.State().Controls
	if st["in.28.input.stereo"].Value != true || st["in.28.input.source"].Value != "FOHAnalg5-6" {
		t.Errorf("channel 28 is not the stereo FOH line input: %v %v", st["in.28.input.stereo"].Value, st["in.28.input.source"].Value)
	}
	if _, ok := st["in.28.input.phantom"]; ok {
		t.Error("a FOH line input has 48V")
	}
	if _, ok := st["in.3.input.width"]; ok {
		t.Error("a mono channel has a width")
	}
	if err := d.Set(bg, "in.3.input.gain", 31.04); err != nil {
		t.Fatal(err)
	}
	if v := d.State().Controls["in.3.input.gain"].Value; v != 31.0 {
		t.Errorf("gain = %v", v)
	}
	if err := d.Set(bg, "in.3.input.guess", true); err != nil {
		t.Fatal(err)
	}
	if v := d.State().Controls["in.3.input.gain"].Value; v != 32.0 {
		t.Errorf("gain after Gain Guess = %v, want +32", v)
	}
	if v := d.State().Controls["in.3.input.guess"].Value; v != false {
		t.Errorf("guess = %v after the guess, want false: it is a one-shot", v)
	}
	if err := d.Set(bg, "in.3.bus.4", true); err != nil {
		t.Fatal(err)
	}
	if v := d.State().Controls["in.3.bus.4"].Value; v != true {
		t.Errorf("bus.4 = %v", v)
	}
}

// Without the field font the panel cannot be read, so nothing is written.
func TestLiveRefusesInputWritesWithoutTheFieldFont(t *testing.T) {
	l, d := newLive(t, "inputs.png")
	eventually(t, "the first read", func() bool { return l.State().Status.Page != "" })
	if err := l.Set(bg, "in.6.input.phantom", true); !errors.Is(err, ErrNoWrites) {
		t.Errorf("err = %v, want ErrNoWrites", err)
	}
	if a := did(d); len(a) != 0 {
		t.Errorf("actions = %+v, want none", a)
	}
}

func TestStereoPanIsWritableButStereoIsNot(t *testing.T) {
	if v, err := CheckValue("in.3.bus.stereo", true); err != nil || v != true {
		t.Errorf("bus.stereo: %v, %v", v, err)
	}
	if _, err := CheckValue("in.3.input.stereo", true); !errors.Is(err, ErrReadOnly) {
		t.Errorf("input.stereo: %v, want ErrReadOnly", err)
	}
}

func TestSelectedChannelsInputSectionIsRead(t *testing.T) {
	l, d := eqWriter(t, "input/base.png")
	for id, want := range map[string]any{
		"in.25.input.gain":    33.8,
		"in.25.input.stereo":  false,
		"in.25.input.phantom": false,
		"in.25.input.pad":     false,
		"in.25.input.phase":   false,
		"in.25.input.guess":   false,
		"in.25.delay.ms":      0.0,
		"in.25.delay.on":      false,
		"in.25.direct.on":     true,
		"in.25.bus.lr":        true,
		"in.25.bus.cmono":     false,
		"in.25.bus.1":         false,
		"in.25.bus.stereo":    false,
	} {
		eventually(t, id, func() bool { return control(l, id).From == FromConsole })
		if c := control(l, id); c.Value != want {
			t.Errorf("%s = %+v, want %v", id, c, want)
		}
	}
	if _, ok := l.State().Controls["in.25.input.offset"]; ok {
		t.Error("a mono channel has no right offset")
	}
	if c := d.Clicks(); len(c) != 0 {
		t.Errorf("reading clicked: %v", c)
	}
}

func TestStereoChannelsInputSectionIsRead(t *testing.T) {
	l, _ := inputWriter(t, "in.28", "input/st-offset-plus.png")
	for id, want := range map[string]any{
		"in.28.input.gain":   1.0,
		"in.28.input.offset": 6.0,
		"in.28.input.stereo": true,
	} {
		if c := control(l, id); c.Value != want {
			t.Errorf("%s = %+v, want %v", id, c, want)
		}
	}
	if _, ok := l.State().Controls["in.28.input.phantom"]; ok {
		t.Error("a FOH line input has no 48V")
	}
}

// inputWriter is eqWriter for a channel other than 25.
func inputWriter(t *testing.T, strip string, frames ...string) (*Live, *screen.DryRun) {
	t.Helper()
	layout, _ := assets.Layout("3.1.1.286")
	nameFont, _ := assets.NameFont("3.1.1.286")
	fieldFont, _ := assets.FieldFont("3.1.1.286")
	var imgs []*image.RGBA
	for _, f := range frames {
		imgs = append(imgs, loadPNG(t, f))
	}
	d := screen.NewDryRun(imgs...)
	l, err := NewLive(dryRunSource{d}, layout, Options{PollWait: 2 * time.Millisecond, RestoreAfter: time.Hour, NameFont: nameFont,
		FieldFont: fieldFont, NoNameSweep: true, Log: screen.NewActionLog(&syncBuffer{}, t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	l.nameTimes.settle = 20 * time.Millisecond
	l.settle = 0
	t.Cleanup(l.Close)
	eventually(t, "the input section", func() bool { return control(l, strip+".input.gain").From == FromConsole })
	return l, d
}

func TestSetPhantomClicksItsButtonOnce(t *testing.T) {
	l, d := eqWriter(t, "input/base.png", "input/phantom.png")
	if err := l.Set(bg, "in.25.input.phantom", true); err != nil {
		t.Fatal(err)
	}
	if a := did(d); len(a) != 1 || a[0].Kind != "click" || a[0].At != image.Pt(168, 178) {
		t.Errorf("actions = %+v, want one click on 48V", a)
	}
	if c := control(l, "in.25.input.phantom"); c.Value != true || c.From != FromClient {
		t.Errorf("state = %+v", c)
	}
}

func TestSetBusAlreadyRightSendsNoClick(t *testing.T) {
	l, d := eqWriter(t, "input/base.png")
	if err := l.Set(bg, "in.25.bus.lr", true); err != nil {
		t.Fatal(err)
	}
	if a := did(d); len(a) != 0 {
		t.Errorf("actions = %+v, want none", a)
	}
}

func TestSetInputGainTypesIntoTheOpenField(t *testing.T) {
	l, d := eqWriter(t, "input/gain-main.png", "input/field-gain-open.png", "input/gain-30.png")
	if err := l.Set(bg, "in.25.input.gain", 30.0); err != nil {
		t.Fatal(err)
	}
	a := did(d)
	want := []screen.Action{
		{Kind: "click", At: image.Pt(138, 289), Hold: vnc.HoldFast},
		{Kind: "type", Text: "30.0"},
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
	if c := control(l, "in.25.input.gain"); c.Value != 30.0 || c.From != FromClient {
		t.Errorf("state = %+v", c)
	}
}

func TestSetDelayTypesFeet(t *testing.T) {
	l, d := eqWriter(t, "input/delay-off-set.png", "input/field-delay-open.png", "input/delay-max.png")
	if err := l.Set(bg, "in.25.delay.ms", 250.0); err != nil {
		t.Fatal(err)
	}
	var typed []string
	for _, a := range did(d) {
		if a.Kind == "type" {
			typed = append(typed, a.Text)
		}
	}
	if len(typed) != 1 || typed[0] != "282.5" {
		t.Errorf("typed %q, want 282.5 (feet)", typed)
	}
	if c := control(l, "in.25.delay.ms"); c.Value != 250.0 || c.From != FromClient {
		t.Errorf("state = %+v", c)
	}
}

func TestGainGuessClicksOnce(t *testing.T) {
	l, d := eqWriter(t, "input/base.png")
	if err := l.Set(bg, "in.25.input.guess", true); err != nil {
		t.Fatal(err)
	}
	if a := did(d); len(a) != 1 || a[0].Kind != "click" || a[0].At != image.Pt(168, 230) {
		t.Errorf("actions = %+v, want one click on GUESS", a)
	}
	if c := control(l, "in.25.input.guess"); c.Value != false {
		t.Errorf("guess = %+v, want false: a one-shot", c)
	}
}

func TestOffsetOnlyOnAStereoChannel(t *testing.T) {
	l, d := eqWriter(t, "input/base.png")
	if err := l.Set(bg, "in.25.input.offset", 3.0); err == nil {
		t.Error("want an error: ch 25 is mono")
	}
	if a := did(d); len(a) != 0 {
		t.Errorf("actions = %+v, want none", a)
	}
}

func TestParseDynAndCheckValue(t *testing.T) {
	for id, want := range map[string]string{
		"in.6.comp.threshold":    "comp threshold",
		"in.6.comp.key.hpf.freq": "comp key.hpf.freq",
		"in.48.gate.hold":        "gate hold",
		"in.1.gate.key.source":   "gate key.source",
	} {
		ch, proc, param, ok := ParseDyn(id)
		if !ok || proc+" "+param != want || ch == 0 {
			t.Errorf("ParseDyn(%q) = %d %q %q %v", id, ch, proc, param, ok)
		}
	}
	for _, id := range []string{"in.6.comp.hold", "in.6.gate.knee", "in.49.comp.on", "in.6.comp", "in.6.comp.key.source", "fx.1.comp.on", "in.06.comp.on"} {
		if _, _, _, ok := ParseDyn(id); ok {
			t.Errorf("ParseDyn(%q) ok", id)
		}
	}
	for id, c := range map[string]struct{ in, want any }{
		"in.3.comp.threshold": {-19.04, -19.0},
		"in.3.comp.attack":    {1.3333, 1.33},
		"in.3.comp.release":   {308.4, 308.0},
		"in.3.comp.ratio":     {12.64, 12.6},
		"in.3.comp.knee":      {46.6, 47.0},
		"in.3.gate.range":     {-80.0, -80.0},
		"in.3.comp.on":        {true, true},
	} {
		if got, err := CheckValue(id, c.in); err != nil || got != c.want {
			t.Errorf("CheckValue(%s, %v) = %v, %v; want %v", id, c.in, got, err, c.want)
		}
	}
	for id, v := range map[string]any{"in.3.comp.threshold": -41.0, "in.3.comp.ratio": 1.0, "in.3.gate.range": 1.0, "in.3.comp.on": 1.0, "in.3.comp.attack": "fast"} {
		if _, err := CheckValue(id, v); err == nil {
			t.Errorf("CheckValue(%s, %v) took it", id, v)
		}
	}
	if _, err := CheckValue("in.3.gate.key.source", "Self"); !errors.Is(err, ErrReadOnly) {
		t.Errorf("key.source: %v, want ErrReadOnly", err)
	}
}

func TestDemoGainReduction(t *testing.T) {
	d := NewDemo(DemoOptions{Latency: 0})
	defer d.Close()
	if err := d.Set(bg, SelectedControl, "in.1"); err != nil {
		t.Fatal(err)
	}
	if err := d.Set(bg, "in.1.comp.threshold", -40.0); err != nil {
		t.Fatal(err)
	}
	reduced := false
	for seq := uint64(1); seq < 200 && !reduced; seq++ {
		f := d.Frame(seq)
		if f.Dyn == nil || f.Dyn.Strip != "in.1" {
			t.Fatalf("frame %d dyn = %+v", seq, f.Dyn)
		}
		reduced = f.Dyn.Comp > 0
	}
	if !reduced {
		t.Error("the kick's compressor at -40 dB never reduced")
	}
}

func TestLiveReadsTheDynamics(t *testing.T) {
	l, _ := eqWriter(t, "dyn/hpf-max.png")
	for id, want := range map[string]any{
		"in.25.comp.on": true, "in.25.comp.threshold": 20.0, "in.25.comp.attack": 200.0, "in.25.comp.release": 4000.0,
		"in.25.comp.ratio": 100.0, "in.25.comp.knee": 100.0, "in.25.comp.gain": 20.0,
		"in.25.comp.key.on": true, "in.25.comp.key.lpf.on": true, "in.25.comp.key.hpf.on": true,
		"in.25.comp.key.lpf.freq": 10.0, "in.25.comp.key.hpf.freq": 20000.0,
		"in.25.gate.on": false, "in.25.gate.threshold": -48.4, "in.25.gate.attack": 0.041, "in.25.gate.hold": 2000.0,
	} {
		eventually(t, id, func() bool { c := control(l, id); return c.From == FromConsole && c.Value == want })
	}
}

func TestSetCompInClicksItsButtonOnce(t *testing.T) {
	l, d := eqWriter(t, "dyn/base.png", "dyn/comp-in.png")
	if err := l.Set(bg, "in.25.comp.on", true); err != nil {
		t.Fatal(err)
	}
	if a := did(d); len(a) != 1 || a[0].Kind != "click" || a[0].At != image.Pt(660, 276) {
		t.Errorf("actions = %+v, want one click on IN", a)
	}
}

func TestSetCompKeyInClicksKeyIn(t *testing.T) {
	l, d := eqWriter(t, "dyn/listen.png", "dyn/key-in.png")
	if err := l.Set(bg, "in.25.comp.key.on", true); err != nil {
		t.Fatal(err)
	}
	if a := did(d); len(a) != 1 || a[0].Kind != "click" || a[0].At != image.Pt(1000, 376) {
		t.Errorf("actions = %+v, want one click on KEY IN", a)
	}
}

func TestSetCompThresholdTypesIntoTheOpenField(t *testing.T) {
	l, d := eqWriter(t, "dyn/thresh-max.png", "dyn/field-open-threshold.png", "dyn/thresh-min.png")
	if err := l.Set(bg, "in.25.comp.threshold", -40.0); err != nil {
		t.Fatal(err)
	}
	a := did(d)
	want := []screen.Action{
		{Kind: "click", At: image.Pt(713, 310), Hold: vnc.HoldFast},
		{Kind: "type", Text: "-40.0"},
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
	if c := control(l, "in.25.comp.threshold"); c.Value != -40.0 || c.From != FromClient {
		t.Errorf("state = %+v", c)
	}
}

func TestListenIsNotAControl(t *testing.T) {
	if _, err := CheckValue("in.25.comp.key.listen", true); err == nil {
		t.Error("key.listen was taken")
	}
}

func TestDynText(t *testing.T) {
	for _, c := range []struct {
		param string
		v     float64
		want  string
	}{{"threshold", -40, "-40.0"}, {"attack", 0.1, "100"}, {"attack", 1.3333, "1330"}, {"attack", 200, "200000"}, {"release", 4000, "4000"}, {"ratio", 12.64, "12.6"}, {"knee", 46.6, "47"}, {"key.hpf.freq", 961.4, "961"}} {
		if got := dynText(c.param, c.v); got != c.want {
			t.Errorf("dynText(%s, %v) = %q, want %q", c.param, c.v, got, c.want)
		}
	}
}

func TestLiveDynMeter(t *testing.T) {
	l, _ := eqWriter(t, "dyn/base.png")
	for file, want := range map[string]float64{"dyn/gr-lo.png": 0, "dyn/gr-mid.png": 3.5, "dyn/gr-high.png": 24} {
		m := l.dynMeter("in.25", loadPNG(t, file))
		if m == nil || m.Strip != "in.25" || m.Comp != want || m.Gate != 0 {
			t.Errorf("%s: meter %+v, want comp %v", file, m, want)
		}
	}
}

func TestSetGateKeyBringsItsTabToTheFront(t *testing.T) {
	l, d := eqWriter(t, "dyn/base.png", "dyn/eg-tab.png")
	if err := l.Set(bg, "in.25.gate.key.on", true); err != nil {
		t.Fatal(err)
	}
	// KEY IN is in already once the E/G tab shows: one click, on the tab.
	if a := did(d); len(a) != 1 || a[0].Kind != "click" || a[0].At != image.Pt(918, 420) {
		t.Errorf("actions = %+v, want one click on the E/G Sidechain tab", a)
	}
	if c := control(l, "in.25.gate.key.on"); c.Value != true {
		t.Errorf("state = %+v", c)
	}
}

func TestKeyTab(t *testing.T) {
	if _, err := CheckValue("in.3.key.tab", "gate"); err != nil {
		t.Error(err)
	}
	if _, err := CheckValue("in.3.key.tab", "both"); err == nil {
		t.Error("key.tab took \"both\"")
	}
	l, d := eqWriter(t, "dyn/base.png", "dyn/eg-tab.png")
	eventually(t, "the tab", func() bool { return control(l, "in.25.key.tab").Value == "comp" })
	if err := l.Set(bg, "in.25.key.tab", "gate"); err != nil {
		t.Fatal(err)
	}
	if a := did(d); len(a) != 1 || a[0].At != image.Pt(918, 420) {
		t.Errorf("actions = %+v, want one click on the E/G tab", a)
	}
}

func TestDynSteps(t *testing.T) {
	for id, c := range map[string]struct{ in, want float64 }{
		"in.3.comp.release": {66.5, 67},
		"in.3.gate.hold":    {11.2, 11},
		"in.3.gate.release": {1505, 1510},
		"in.3.gate.attack":  {0.0205, 0.021},
		"in.3.comp.attack":  {1.3333, 1.33},
	} {
		if got, err := CheckValue(id, c.in); err != nil || got != c.want {
			t.Errorf("CheckValue(%s, %v) = %v, %v; want %v", id, c.in, got, err, c.want)
		}
	}
}

// Spec 51: the direct out level is set as a fader is; READ is a one-shot.
func TestDirectLevel(t *testing.T) {
	for _, c := range []struct {
		in   any
		want any
	}{{-6.04, -6.0}, {12.0, 12.0}, {-95.0, FaderOff}, {FaderOff, FaderOff}} {
		if v, err := CheckValue("in.6.direct.level", c.in); err != nil || v != c.want {
			t.Errorf("level %v = %v, %v; want %v", c.in, v, err, c.want)
		}
	}
	if _, err := CheckValue("in.6.direct.level", 12.5); err == nil {
		t.Error("a level above +12 dB was accepted")
	}
	if _, err := CheckValue("in.6.direct.level", true); err == nil {
		t.Error("a bool level was accepted")
	}
	d := NewDemo(DemoOptions{})
	defer d.Close()
	if v := d.State().Controls["in.6.direct.level"].Value; v != 0.0 {
		t.Fatalf("the demo's level is %v", v)
	}
	if err := d.Set(bg, "in.6.direct.level", -10.0); err != nil {
		t.Fatal(err)
	}
	if err := d.Set(bg, "in.6.direct.read", true); err != nil {
		t.Fatal(err)
	}
	st := d.State().Controls
	if st["in.6.direct.level"].Value != -10.0 || st["in.6.direct.read"].Value != false {
		t.Errorf("after a set and a read: level %v, read %v", st["in.6.direct.level"].Value, st["in.6.direct.read"].Value)
	}
}

// Spec 51: the level is set on the Patchbay page, and the console goes
// back to the Inputs page.
func TestSetDirectLevelHopsToThePatchbay(t *testing.T) {
	l, d := eqWriter(t, "dyn/base.png", "patchbay/neg.png", "patchbay/field-open.png", "patchbay/max.png", "dyn/base.png")
	d.AdvanceOnKey(vnc.KeyF1)
	if c := control(l, "in.25.direct.read"); c.Value != false {
		t.Fatalf("direct.read = %+v", c)
	}
	if err := l.Set(bg, "in.25.direct.level", 12.0); err != nil {
		t.Fatal(err)
	}
	a := did(d)
	want := []screen.Action{
		{Kind: "click", At: image.Pt(650, 28), Hold: vnc.HoldSlow},
		{Kind: "click", At: image.Pt(118, 633), Hold: vnc.HoldFast},
		{Kind: "type", Text: "12.0"},
		{Kind: "key", Key: vnc.KeyEnter},
		{Kind: "key", Key: vnc.KeyF1},
	}
	if len(a) != len(want) {
		t.Fatalf("actions = %+v, want %+v", a, want)
	}
	if a[1].At.X == 138 { // successive field clicks alternate sides
		want[1].At.X = 138
	}
	for i := range want {
		if a[i] != want[i] {
			t.Errorf("action %d = %+v, want %+v", i, a[i], want[i])
		}
	}
	if c := control(l, "in.25.direct.level"); c.Value != 12.0 {
		t.Errorf("state = %+v", c)
	}
}

// A Patchbay strip showing another channel is never typed into.
func TestDirectLevelNeedsTheChannelsName(t *testing.T) {
	old := patchbayWait
	patchbayWait = 200 * time.Millisecond
	t.Cleanup(func() { patchbayWait = old })
	l, d := eqWriter(t, "dyn/base.png", "patchbay/st.png", "dyn/base.png")
	d.AdvanceOnKey(vnc.KeyF1)
	err := l.Set(bg, "in.25.direct.level", 12.0)
	if err == nil || !strings.Contains(err.Error(), `"Ipod"`) {
		t.Fatalf("err = %v", err)
	}
	for _, a := range did(d) {
		if a.Kind == "type" || (a.Kind == "click" && a.At.Y > 100) {
			t.Errorf("%+v on the wrong strip", a)
		}
	}
}

// READ fetches the level from the Patchbay page.
func TestReadDirectLevel(t *testing.T) {
	l, d := eqWriter(t, "dyn/base.png", "patchbay/min.png", "dyn/base.png")
	d.AdvanceOnKey(vnc.KeyF1)
	if err := l.Set(bg, "in.25.direct.read", true); err != nil {
		t.Fatal(err)
	}
	if c := control(l, "in.25.direct.level"); c.Value != FaderOff || c.From != FromConsole {
		t.Errorf("level = %+v", c)
	}
	if c := control(l, "in.25.direct.read"); c.Value != false {
		t.Errorf("read = %+v", c)
	}
}
