package mixer

import (
	"errors"
	"image"
	"math"
	"testing"
	"time"

	"github.com/mikeball/venue-remote-control/assets"
	"github.com/mikeball/venue-remote-control/internal/screen"
)

func newLive(t *testing.T, frames ...string) (*Live, *screen.DryRun) {
	t.Helper()
	layout, err := assets.Layout("3.1.1.286")
	if err != nil {
		t.Fatal(err)
	}
	var imgs []*image.RGBA
	for _, f := range frames {
		imgs = append(imgs, loadPNG(t, f))
	}
	d := screen.NewDryRun(imgs...)
	l, err := NewLive(dryRunSource{d}, layout, Options{PollWait: 2 * time.Millisecond, RestoreAfter: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Close)
	return l, d
}

func nextFrame(t *testing.T, ch <-chan MeterFrame) MeterFrame {
	t.Helper()
	select {
	case f, ok := <-ch:
		if !ok {
			t.Fatal("meter stream closed")
		}
		return f
	case <-time.After(2 * time.Second):
		t.Fatal("no meter frame")
	}
	return MeterFrame{}
}

func TestLivePublishesWhatTheParserReads(t *testing.T) {
	layout, _ := assets.Layout("3.1.1.286")
	// Subscribe before the first poll by building the pieces by hand.
	img := loadPNG(t, "inputs-ch28-muted.png")
	want := layout.Bands[PageInputs].Parse(img)

	l, _ := newLive(t, "inputs-ch28-muted.png")
	strips := l.MeterStrips()
	if len(strips) != 56 || strips[0] != "in.1" || strips[47] != "in.48" || strips[48] != "fx.1" || strips[55] != "fx.8" {
		t.Fatalf("meter strips = %v", strips)
	}
	// The frame may be published before we subscribe: state shows it.
	eventually(t, "the band to be read", func() bool { _, ok := l.State().Controls["in.28.mute"]; return ok })

	st := l.State().Controls
	checked := 0
	for i, s := range want {
		id := strips[i]
		if !s.Present {
			if _, ok := st[id+".mute"]; ok {
				t.Errorf("%s is absent from the band but has controls", id)
			}
			continue
		}
		checked++
		if st[id+".mute"].Value != s.Mute || st[id+".solo"].Value != s.Solo {
			t.Errorf("%s: mute %v solo %v, parser says %v %v", id, st[id+".mute"].Value, st[id+".solo"].Value, s.Mute, s.Solo)
		}
		if got := st[id+".fader"].Value; s.HasFader && got != faderValue(s.FaderDB) {
			t.Errorf("%s fader = %v, parser says %v", id, got, s.FaderDB)
		}
		if st[id+".mute"].From != FromConsole {
			t.Errorf("%s was not marked as read from the console", id)
		}
	}
	if checked != 46 {
		t.Errorf("checked %d strips, want 46 (38 channels and 8 FX)", checked)
	}
	if st["in.28.mute"].Value != true {
		t.Error("channel 28 should read as muted")
	}
}

func TestLiveMeterLevelsMatchTheParser(t *testing.T) {
	layout, _ := assets.Layout("3.1.1.286")
	want := layout.Bands[PageInputs].Parse(loadPNG(t, "inputs.png"))

	// Two screens: the first is read at once, the second after a click,
	// by which time we are subscribed.
	l, _ := newLive(t, "inputs-ch28-clear.png", "inputs.png")
	frames, cancel := l.SubscribeMeters()
	defer cancel()
	if err := l.Do(bg, Command{Name: "next screen", Priority: Write, Run: func(tn *Turn) error {
		return tn.Screen().ClickAt("advance the recording", image.Pt(5, 300))
	}}); err != nil {
		t.Fatal(err)
	}
	var f MeterFrame
	for {
		f = nextFrame(t, frames)
		if l.State().Controls["in.6.fader"].Value == -8.1 { // inputs.png is showing
			break
		}
	}
	if len(f.Levels) != 56 || len(f.Peaks) != 56 || len(f.Clip) != 56 {
		t.Fatalf("frame has %d levels", len(f.Levels))
	}
	signal := 0
	for i, s := range want {
		if f.Levels[i] != float32(s.Level) || f.Peaks[i] != float32(s.Peak) || f.Clip[i] != s.Clip {
			t.Errorf("strip %d: frame %v/%v/%v, parser %v/%v/%v", i+1, f.Levels[i], f.Peaks[i], f.Clip[i], s.Level, s.Peak, s.Clip)
		}
		if s.Peak > 0 {
			signal++
		}
	}
	if signal == 0 {
		t.Error("the reference frame shows no signal on any meter; the test proves nothing")
	}
}

func TestLiveStopsFramesOffTheInputsPageAndResumes(t *testing.T) {
	l, _ := newLive(t, "inputs.png", "outputs.png", "inputs-ch28-clear.png")
	frames, cancel := l.SubscribeMeters()
	defer cancel()
	eventually(t, "the first read", func() bool { return l.State().Status.Page == PageInputs })
	show := func(page string) {
		t.Helper()
		if err := l.Do(bg, Command{Name: page, Priority: Write, Run: func(tn *Turn) error { return tn.ShowPage(page) }}); err != nil {
			t.Fatal(err)
		}
	}
	show("outputs")
	eventually(t, "status to go stale", func() bool { stale, _ := l.State().Status.Stale(); return stale })
	if _, why := l.State().Status.Stale(); why != "console is on the outputs page" {
		t.Errorf("reason = %q", why)
	}
	// Drain anything published before the page changed, then expect quiet.
	for len(frames) > 0 {
		<-frames
	}
	select {
	case f := <-frames:
		t.Errorf("frame %d published while the Outputs page is showing", f.Seq)
	case <-time.After(50 * time.Millisecond):
	}
	if _, ok := l.State().Controls["in.49.mute"]; ok {
		t.Error("outputs were read as inputs")
	}

	show("inputs")
	nextFrame(t, frames)
	if stale, _ := l.State().Status.Stale(); stale {
		t.Error("still stale back on the Inputs page")
	}
	if got := l.State().Controls["in.28.fader"].Value; got == nil {
		t.Error("no fader value after returning")
	}
}

func TestLiveRefusesSet(t *testing.T) {
	l, d := newLive(t, "inputs.png")
	if err := l.Set(bg, "in.6.mute", true); !errors.Is(err, ErrNoWrites) {
		t.Errorf("err = %v, want ErrNoWrites", err)
	}
	if n := len(d.Actions()); n != 0 {
		t.Errorf("Set sent %d actions to the console", n)
	}
}

func TestFaderValue(t *testing.T) {
	for in, want := range map[float64]float64{0: 0, -8.14: -8.1, 12: 12, -90: -90, -95: FaderOff} {
		if got := faderValue(in); got != want {
			t.Errorf("faderValue(%v) = %v, want %v", in, got, want)
		}
	}
	if got := faderValue(math.Inf(-1)); got != FaderOff {
		t.Errorf("minus infinity = %v", got)
	}
}
