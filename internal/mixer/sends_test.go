package mixer

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/onkis/venue-remote-control/assets"
	"github.com/onkis/venue-remote-control/internal/screen"
)

// sender is a Live over recorded screens that reads and sets aux sends.
func sender(t *testing.T, cache string, frames ...string) (*Live, *screen.DryRun) {
	t.Helper()
	layout, err := assets.Layout("3.1.1.286")
	if err != nil {
		t.Fatal(err)
	}
	nameFont, err := assets.NameFont("3.1.1.286")
	if err != nil {
		t.Fatal(err)
	}
	valueFont, err := assets.ValueFont("3.1.1.286")
	if err != nil {
		t.Fatal(err)
	}
	var imgs []*image.RGBA
	for _, f := range frames {
		imgs = append(imgs, loadPNG(t, f))
	}
	d := screen.NewDryRun(imgs...)
	l, err := NewLive(dryRunSource{d}, layout, Options{PollWait: 2 * time.Millisecond, RestoreAfter: time.Hour, NameFont: nameFont, ValueFont: valueFont,
		SendCache: cache, NoNameSweep: true, Log: screen.NewActionLog(&syncBuffer{}, t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	l.times = writeTimes{cell: 40 * time.Millisecond, settle: 300 * time.Millisecond, attempts: 3}
	l.send.times = sendTimes{panel: 300 * time.Millisecond, value: 40 * time.Millisecond, moves: 3}
	l.nameTimes.settle = 20 * time.Millisecond
	l.settle = 0
	t.Cleanup(l.Close)
	eventually(t, "the first read", func() bool { return l.State().Status.Page != "" })
	return l, d
}

func control(l *Live, id string) Control { return l.State().Controls[id] }

func TestSendIDs(t *testing.T) {
	if id := SendID(6, 3, "level"); id != "in.6.send.3.level" {
		t.Fatalf("SendID = %q", id)
	}
	if ch, aux, part, ok := ParseSend("in.25.send.16.pre"); !ok || ch != 25 || aux != 16 || part != "pre" {
		t.Errorf("ParseSend = %d %d %q %v", ch, aux, part, ok)
	}
	for _, id := range []string{"in.6.fader", "fx.1.send.3.level", "in.6.send.17.level", "in.49.send.1.on", "in.6.send.3.gain", "in.06.send.3.on", "in.6.send.3"} {
		if _, _, _, ok := ParseSend(id); ok {
			t.Errorf("ParseSend(%q) accepted", id)
		}
	}
	if v, err := CheckValue("in.6.send.3.level", -200.0); err != nil || v != FaderOff {
		t.Errorf("level -200 = %v, %v", v, err)
	}
	if _, err := CheckValue("in.6.send.3.level", 13.0); err == nil {
		t.Error("level 13 accepted")
	}
	if v, err := CheckValue("in.6.send.3.on", true); err != nil || v != true {
		t.Errorf("on = %v, %v", v, err)
	}
	if _, err := CheckValue("in.6.send.3.pre", 1.0); err == nil {
		t.Error("pre 1.0 accepted")
	}
}

func TestSendValueText(t *testing.T) {
	for text, want := range map[string]float64{"-INF": FaderOff, "-3.6 dB": -3.6, "+12.0dB": 12, "-103 dB": -103, "-0.2 dB": -0.2} {
		if got, ok := sendValue(text); !ok || got != want {
			t.Errorf("sendValue(%q) = %v, %v", text, got, ok)
		}
	}
	for _, text := range []string{"RmPstr", "", "-?.3 dB", "12.0 dB", "dB", "Subs"} {
		if _, ok := sendValue(text); ok {
			t.Errorf("sendValue(%q) accepted", text)
		}
	}
}

func TestSelectedChannelsSendsAreReadForFree(t *testing.T) {
	l, d := sender(t, "", "sends-ch1.png")
	eventually(t, "the sends", func() bool { return control(l, "in.1.send.16.on").From == FromConsole })
	for id, want := range map[string]Control{
		"in.1.send.1.on":     {Value: true},
		"in.1.send.1.level":  {Value: 2.2, Approx: true}, // 12 lights: +1.4 to +3.0
		"in.1.send.2.on":     {Value: false},
		"in.1.send.4.level":  {Value: -16.8, Approx: true},
		"in.1.send.9.pre":    {Value: true},
		"in.1.send.9.level":  {Value: -3.6, Approx: true},
		"in.1.send.10.pre":   {Value: true}, // the stereo pair's second aux follows the first
		"in.1.send.10.level": {Value: -3.6, Approx: true},
		"in.1.send.10.on":    {Value: true},
		"in.1.send.16.level": {Value: FaderOff}, // no lights is exactly off or nearly
		"in.1.send.16.pre":   {Value: false},
	} {
		if c := control(l, id); c.Value != want.Value || c.Approx != want.Approx || c.From != FromConsole {
			t.Errorf("%s = %+v, want %v approx %v", id, c, want.Value, want.Approx)
		}
	}
	if c := d.Clicks(); len(c) != 0 {
		t.Errorf("reading clicked: %v", c)
	}
}

func TestSetSendLevelDragsTheKnobAndReadsItsField(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "sends.json")
	l, d := sender(t, cache, "sends-ch25.png", "sends-ch25-held-inf.png", "sends-ch25-held-3.6.png")
	d.AdvanceOnDown()
	d.AdvanceOnHeldMove()
	eventually(t, "the sends", func() bool { return control(l, "in.25.send.16.on").From == FromConsole })
	if err := l.Set(bg, "in.25.send.16.level", -3.5); err != nil {
		t.Fatal(err)
	}
	if c := control(l, "in.25.send.16.level"); c.Value != -3.6 || c.Approx || c.From != FromClient {
		t.Errorf("level = %+v, want the -3.6 the field showed", c)
	}
	var got []screen.Action
	for _, a := range d.Actions() {
		if a.Kind == "down" || a.Kind == "up" || (a.Kind == "move" && a.At.X == 414) {
			got = append(got, screen.Action{Kind: a.Kind, At: a.At})
		}
	}
	// -3.6 dB is 40 positions above minus infinity: 40 pixels up.
	want := []screen.Action{{Kind: "down", At: image.Pt(414, 451)}, {Kind: "move", At: image.Pt(414, 411)}, {Kind: "up", At: image.Pt(414, 411)}}
	if len(got) != len(want) {
		t.Fatalf("pointer actions = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("action %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	// The same request again changes nothing: the level is known exactly.
	n := len(d.Actions())
	if err := l.Set(bg, "in.25.send.16.level", -3.6); err != nil {
		t.Fatal(err)
	}
	for _, a := range d.Actions()[n:] {
		if a.Kind == "down" {
			t.Errorf("a second identical set pressed the knob")
		}
	}
	// The cache has the exact value, and a new run shows it as cached.
	if _, err := os.Stat(cache); err != nil {
		t.Fatal(err)
	}
	l.Close()
	l2, _ := sender(t, cache, "options.png")
	if c := control(l2, "in.25.send.16.level"); c.Value != -3.6 || c.Approx || c.From != FromCache {
		t.Errorf("cached level = %+v", c)
	}
}

func TestSetSendLevelFailsWhenTheKnobDoesNotFollow(t *testing.T) {
	l, d := sender(t, "", "sends-ch25.png", "sends-ch25-held-inf.png")
	d.AdvanceOnDown()
	eventually(t, "the sends", func() bool { return control(l, "in.25.send.16.on").From == FromConsole })
	err := l.Set(bg, "in.25.send.16.level", -10.0)
	if err == nil {
		t.Fatal("a knob that stayed at -INF was accepted")
	}
	acts := d.Actions()
	if last := acts[len(acts)-2]; last.Kind != "up" {
		t.Errorf("the knob was not let go: last actions %+v", acts[len(acts)-2:])
	}
	if c := control(l, "in.25.send.16.level"); c.Value != FaderOff {
		t.Errorf("level = %+v, want it left as read", c)
	}
}

func TestSetSendOnClicksOnlyWhenWrong(t *testing.T) {
	l, d := sender(t, "", "sends-ch25.png", "sends-ch25-on.png")
	eventually(t, "the sends", func() bool { return control(l, "in.25.send.16.on").From == FromConsole })
	if err := l.Set(bg, "in.25.send.16.pre", false); err != nil {
		t.Fatal(err)
	}
	if c := d.Clicks(); len(c) != 0 {
		t.Fatalf("PRE was already off, yet clicked: %v", c)
	}
	if err := l.Set(bg, "in.25.send.16.on", true); err != nil {
		t.Fatal(err)
	}
	if c := d.Clicks(); len(c) != 1 || c[0] != image.Pt(416, 469) {
		t.Fatalf("clicks = %v, want one on aux 16's ON button", c)
	}
	if c := control(l, "in.25.send.16.on"); c.Value != true || c.From != FromClient {
		t.Errorf("on = %+v", c)
	}
}

func TestSetSendOfAStereoPairUsesTheFirstKnob(t *testing.T) {
	// Channel 1's send to the 9/10 pair is ON and PRE already.
	l, d := sender(t, "", "sends-ch1.png")
	eventually(t, "the sends", func() bool { return control(l, "in.1.send.10.on").From == FromConsole })
	if err := l.Set(bg, "in.1.send.10.pre", true); err != nil {
		t.Fatal(err)
	}
	if c := d.Clicks(); len(c) != 0 {
		t.Errorf("clicked: %v", c)
	}
}

func TestReadSendsSelectsTheChannel(t *testing.T) {
	// inputs.png has channel 6 selected; the next screen has channel 28.
	l, d := sender(t, "", "inputs.png", "inputs-ch28-clear.png")
	if err := l.ReadSends(bg, 28); err != nil {
		t.Fatal(err)
	}
	if c := d.Clicks(); len(c) != 1 || c[0] != image.Pt(452, 540) {
		t.Fatalf("clicks = %v, want one selecting channel 28", c)
	}
	if c, ok := l.State().Controls["in.28.send.1.on"]; !ok || c.From != FromConsole {
		t.Errorf("in.28.send.1.on = %+v, %v", c, ok)
	}
}

func TestSweepReadsSendsToo(t *testing.T) {
	l, _ := sender(t, "", "inputs.png", "inputs-ch28-clear.png", "inputs.png")
	only := map[string]bool{"in.6": true, "in.28": true}
	if err := l.sweepNames(bg, func(id string) bool { return only[id] }); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"in.6.send.1.level", "in.28.send.16.on"} {
		if c, ok := l.State().Controls[id]; !ok || c.From != FromConsole {
			t.Errorf("%s = %+v, %v", id, c, ok)
		}
	}
}

func TestHeldSendKnobTakesOneMovePerValue(t *testing.T) {
	l, d := sender(t, "", "sends-ch25.png", "sends-ch25-held-inf.png", "sends-ch25-held-3.6.png")
	d.AdvanceOnDown()
	d.AdvanceOnHeldMove()
	if err := l.Do(bg, Command{Name: "hold mode", Priority: Write, Run: func(*Turn) error {
		l.holdFaders, l.times.gripIdle = true, time.Hour
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the sends", func() bool { return control(l, "in.25.send.16.on").From == FromConsole })
	if err := l.Set(bg, "in.25.send.16.level", -3.6); err != nil {
		t.Fatal(err)
	}
	// Further values move the held knob by one pixel per taper position.
	if err := l.Set(bg, "in.25.send.16.level", -2.9); err != nil {
		t.Fatal(err)
	}
	var got []screen.Action
	for _, a := range d.Actions() {
		if a.Kind == "down" || a.Kind == "up" || (a.Kind == "move" && a.At.X == 414) {
			got = append(got, screen.Action{Kind: a.Kind, At: a.At})
		}
	}
	// -3.6 dB is pos 40 (y 411); -2.9 dB is pos 41 (y 410). Button stays down.
	want := []screen.Action{
		{Kind: "down", At: image.Pt(414, 451)},
		{Kind: "move", At: image.Pt(414, 411)},
		{Kind: "move", At: image.Pt(414, 410)},
	}
	if len(got) != len(want) {
		t.Fatalf("pointer actions = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("action %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	// Close lets go at the last pointer position.
	l.Close()
	got = nil
	for _, a := range d.Actions() {
		if a.Kind == "up" {
			got = append(got, a)
		}
	}
	if len(got) != 1 || got[0].At != image.Pt(414, 410) {
		t.Errorf("after Close releases = %+v, want one at (414,410)", got)
	}
}
