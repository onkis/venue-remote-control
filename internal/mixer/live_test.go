package mixer

import (
	"errors"
	"image"
	"math"
	"testing"
	"time"

	"github.com/onkis/venue-remote-control/assets"
	"github.com/onkis/venue-remote-control/internal/screen"
	"github.com/onkis/venue-remote-control/internal/vnc"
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
	// 56 on the Inputs page, then 16 auxes, 8 PQs, 8 matrixes, 8 groups
	// and main left, centre and right. VCAs have no meter.
	if len(strips) != 99 || strips[0] != "in.1" || strips[47] != "in.48" || strips[48] != "fx.1" || strips[55] != "fx.8" ||
		strips[56] != "aux.1" || strips[72] != "pq.1" || strips[80] != "matrix.1" || strips[88] != "group.1" || strips[96] != "main.l" || strips[98] != "main.r" {
		t.Fatalf("meter strips = %v", strips)
	}
	pages := l.MeterPages()
	if len(pages[PageInputs]) != 56 || len(pages[PageOutputs]) != 43 || pages[PageOutputs][0] != "aux.1" {
		t.Fatalf("meter pages = %v", pages)
	}
	// The frame may be published before we subscribe: state shows it.
	eventually(t, "the band to be read", func() bool { _, ok := l.State().Controls["fx.8.solo"]; return ok }) // the last control a frame sets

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
		if s.HasFader && !st[id+".fader"].Approx {
			t.Errorf("%s fader is not marked approximate", id)
		}
		if st[id+".mute"].Approx {
			t.Errorf("%s mute is marked approximate", id)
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
	if len(f.Levels) != 99 || len(f.Peaks) != 99 || len(f.Clip) != 99 || f.Page != PageInputs {
		t.Fatalf("frame has %d levels for page %q", len(f.Levels), f.Page)
	}
	for i := 56; i < 99; i++ {
		if f.Levels[i] != 0 || f.Peaks[i] != 0 {
			t.Fatalf("output strip %d is not 0 in an Inputs-page frame", i)
		}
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

func TestLiveStopsFramesOnAPageWithNoStripsAndResumes(t *testing.T) {
	l, _ := newLive(t, "inputs.png", "options.png", "inputs-ch28-clear.png")
	frames, cancel := l.SubscribeMeters()
	defer cancel()
	eventually(t, "the first read", func() bool { return l.State().Status.Page == PageInputs })
	show := func(page string) {
		t.Helper()
		if err := l.Do(bg, Command{Name: page, Priority: Write, Run: func(tn *Turn) error { return tn.ShowPage(page) }}); err != nil {
			t.Fatal(err)
		}
	}
	show("options")
	eventually(t, "status to go stale", func() bool { stale, _ := l.State().Status.Stale(); return stale })
	if _, why := l.State().Status.Stale(); why != "console is on the options page" {
		t.Errorf("reason = %q", why)
	}
	// Drain anything published before the page changed, then expect quiet.
	for len(frames) > 0 {
		<-frames
	}
	select {
	case f := <-frames:
		t.Errorf("frame %d published while the Options page is showing", f.Seq)
	case <-time.After(50 * time.Millisecond):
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

func TestLiveReadsTheOutputsPage(t *testing.T) {
	layout, _ := assets.Layout("3.1.1.286")
	want := layout.Bands[PageOutputs].Parse(loadPNG(t, "outputs.png"))

	l, d := newLive(t, "inputs.png", "outputs.png", "inputs-ch28-clear.png")
	d.AdvanceOnKey(vnc.KeyF2)
	d.AdvanceOnKey(vnc.KeyF1)
	frames, cancel := l.SubscribeMeters()
	defer cancel()
	eventually(t, "the first read", func() bool { return l.State().Status.Page == PageInputs })

	if err := l.Set(bg, PageControl, PageOutputs); err != nil {
		t.Fatal(err)
	}
	if a := d.Actions(); len(a) != 1 || a[0].Kind != "key" || a[0].Key != vnc.KeyF2 {
		t.Fatalf("actions = %+v, want one F2", a)
	}
	var f MeterFrame
	for f.Page != PageOutputs {
		f = nextFrame(t, frames)
	}
	if stale, why := l.State().Status.Stale(); stale {
		t.Errorf("stale on the Outputs page: %s", why)
	}
	strips := l.MeterStrips()
	index := map[string]int{}
	for i, id := range strips {
		index[id] = i
	}
	// Band order: aux 1–16, pq 1–8, matrix 1–8, group 1–8, vca 1–8, L C R.
	bandIDs := l.MeterPages()[PageOutputs]
	meters, signal := 0, 0
	for i, s := range want {
		switch {
		case i < 40: // aux, pq, matrix, group
			m := index[bandIDs[i]]
			if f.Levels[m] != float32(s.Level) || f.Peaks[m] != float32(s.Peak) {
				t.Errorf("%s: frame %v/%v, parser %v/%v", bandIDs[i], f.Levels[m], f.Peaks[m], s.Level, s.Peak)
			}
			meters++
		case i >= 48: // main
			m := index[bandIDs[i-8]]
			if f.Levels[m] != float32(s.Level) {
				t.Errorf("%s: frame %v, parser %v", bandIDs[i-8], f.Levels[m], s.Level)
			}
			meters++
		}
		if s.Peak > 0 {
			signal++
		}
	}
	if meters != 43 {
		t.Errorf("checked %d meters, want 43", meters)
	}
	if signal == 0 {
		t.Error("outputs.png shows no signal; the level check proves little")
	}
	for i := 0; i < 56; i++ {
		if f.Levels[i] != 0 {
			t.Fatalf("input strip %d is not 0 in an Outputs-page frame", i)
		}
	}
	st := l.State().Controls
	// outputs.png: matrix 5 and 6 and VCA 6 and 7 are muted.
	for id, want := range map[string]bool{"matrix.5.mute": true, "matrix.6.mute": true, "vca.6.mute": true, "vca.7.mute": true, "vca.5.mute": false, "aux.1.mute": false, "group.1.mute": false} {
		if got, ok := st[id]; !ok || got.Value != want {
			t.Errorf("%s = %v, want %v", id, got.Value, want)
		}
	}
	if _, ok := st["vca.1.fader"]; !ok {
		t.Error("no fader read for VCA 1")
	}

	// Back with F1; asking for the page already showing presses nothing.
	if err := l.Set(bg, PageControl, PageInputs); err != nil {
		t.Fatal(err)
	}
	for f.Page != PageInputs {
		f = nextFrame(t, frames)
	}
	if err := l.Set(bg, PageControl, PageInputs); err != nil {
		t.Fatal(err)
	}
	if a := d.Actions(); len(a) != 2 || a[1].Key != vnc.KeyF1 {
		t.Errorf("actions = %+v, want F2 then F1 and nothing more", a)
	}
	time.Sleep(50 * time.Millisecond)
	if page := l.State().Status.Page; page != PageInputs {
		t.Errorf("page = %q; the hub must not undo a page a person chose", page)
	}
}

// mixed returns a screen with the top of one recording (the tabs) and
// the rest of another (the band): what the console shows part-way
// through a page change.
func mixed(t *testing.T, tabs, rest string) *image.RGBA {
	t.Helper()
	img := loadPNG(t, rest)
	top := loadPNG(t, tabs)
	for y := 0; y < 60; y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			img.SetRGBA(x, y, top.RGBAAt(x, y))
		}
	}
	return img
}

func TestLiveIgnoresAHalfDrawnPageChange(t *testing.T) {
	layout, _ := assets.Layout("3.1.1.286")
	// Outputs tab lit over the inputs band, then the reverse, then a
	// true Inputs page.
	half1 := mixed(t, "outputs.png", "inputs.png")
	half2 := mixed(t, "inputs.png", "outputs.png")
	if layout.Page(half1) != PageOutputs || layout.Page(half2) != PageInputs {
		t.Fatal("the mixed screens do not read as the pages their tabs show")
	}
	d := screen.NewDryRun(half1, half2, loadPNG(t, "inputs.png"))
	l, err := NewLive(dryRunSource{d}, layout, Options{PollWait: 2 * time.Millisecond, RestoreAfter: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Close)
	frames, cancel := l.SubscribeMeters()
	defer cancel()
	next := func() {
		t.Helper()
		if err := l.Do(bg, Command{Name: "next", Priority: Write, Run: func(tn *Turn) error {
			return tn.Screen().ClickAt("advance the recording", image.Pt(5, 300))
		}}); err != nil {
			t.Fatal(err)
		}
	}
	quiet := func(what string) {
		t.Helper()
		select {
		case f := <-frames:
			t.Fatalf("%s: frame %d for page %q was published", what, f.Seq, f.Page)
		case <-time.After(2 * pageSettle):
		}
		st := l.State().Controls
		delete(st, SnapshotCurrent) // the status bar is read on any page
		if n := len(st); n != 0 {
			t.Fatalf("%s: %d controls were read", what, n)
		}
	}
	quiet("Outputs tab over the inputs band")
	next()
	quiet("Inputs tab over the outputs band")
	next()
	f := nextFrame(t, frames)
	if f.Page != PageInputs {
		t.Errorf("page = %q", f.Page)
	}
	st := l.State().Controls
	if _, ok := st["in.39.mute"]; ok {
		t.Error("channel 39 has controls: output strips were read as inputs")
	}
	if st["in.6.fader"].Value != -8.1 {
		t.Errorf("in.6.fader = %v", st["in.6.fader"].Value)
	}
}

func TestLiveWaitsForANewPageToSettle(t *testing.T) {
	l, d := newLive(t, "inputs.png", "outputs.png")
	d.AdvanceOnKey(vnc.KeyF2)
	frames, cancel := l.SubscribeMeters()
	defer cancel()
	eventually(t, "the first read", func() bool { _, ok := l.State().Controls["in.6.fader"]; return ok })
	for len(frames) > 0 {
		<-frames
	}
	start := time.Now()
	if err := l.Set(bg, PageControl, PageOutputs); err != nil {
		t.Fatal(err)
	}
	// A frame of the old page may still be on its way when Set returns.
	f := nextFrame(t, frames)
	for f.Page == PageInputs {
		f = nextFrame(t, frames)
	}
	if waited := time.Since(start); f.Page != PageOutputs || waited < pageSettle {
		t.Errorf("first frame for %q after %v; want outputs, no sooner than %v", f.Page, waited, pageSettle)
	}
}

func TestLiveSetPageRejectsOtherPages(t *testing.T) {
	l, d := newLive(t, "inputs.png")
	if err := l.Set(bg, PageControl, "filing"); err == nil {
		t.Error("Set accepted a page with no strips")
	}
	if n := len(d.Actions()); n != 0 {
		t.Errorf("%d actions sent", n)
	}
	if _, err := CheckValue(PageControl, "filing"); err == nil {
		t.Error("CheckValue accepted filing")
	}
	if v, err := CheckValue(PageControl, PageOutputs); err != nil || v != PageOutputs {
		t.Errorf("CheckValue(outputs) = %v, %v", v, err)
	}
}

func TestLiveRefusesWhatIsNotBuilt(t *testing.T) {
	l, d := newLive(t, "inputs.png")
	if err := l.Set(bg, "main.mute", true); !errors.Is(err, ErrNoWrites) {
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

func TestLivePublishesAndSetsTheSelectedStrip(t *testing.T) {
	// inputs.png has channel 6 selected.
	l, d := newLive(t, "inputs.png")
	eventually(t, "the selection to be read", func() bool { return l.State().Controls[SelectedControl].Value == "in.6" })
	if c := l.State().Controls[SelectedControl]; c.From != FromConsole {
		t.Errorf("selected = %+v, want from the console", c)
	}
	// Selecting the strip already selected clicks nothing.
	if err := l.Set(bg, SelectedControl, "in.6"); err != nil {
		t.Fatal(err)
	}
	if a := did(d); len(a) != 0 {
		t.Errorf("actions = %+v, want none", a)
	}
	for _, bad := range []any{"", "main", "in.0", "in.49", "in.6.fader", 6, nil} {
		if err := l.Set(bg, SelectedControl, bad); err == nil {
			t.Errorf("Set(%v) was accepted", bad)
		}
	}
}

func TestDemoSelectsAStrip(t *testing.T) {
	d := newDemo(t, DemoOptions{})
	if got := d.State().Controls[SelectedControl].Value; got != "in.1" {
		t.Fatalf("selected at the start = %v, want in.1", got)
	}
	if err := d.Set(bg, SelectedControl, "in.12"); err != nil {
		t.Fatal(err)
	}
	if got := d.State().Controls[SelectedControl].Value; got != "in.12" {
		t.Errorf("selected = %v, want in.12", got)
	}
	if err := d.Set(bg, SelectedControl, "in.47"); err == nil {
		t.Error("a strip the show does not have was selected")
	}
}
