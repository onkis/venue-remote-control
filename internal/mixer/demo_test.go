package mixer

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func newDemo(t *testing.T, opt DemoOptions) *Demo {
	t.Helper()
	if opt.Latency == 0 {
		opt.Latency = 60 * time.Millisecond
	}
	if opt.MeterEvery == 0 {
		opt.MeterEvery = 5 * time.Millisecond
	}
	d := NewDemo(opt)
	t.Cleanup(d.Close)
	return d
}

func TestDemoFaderChangesAfterTheLatencyAndEmitsOneEvent(t *testing.T) {
	d := newDemo(t, DemoOptions{Latency: 80 * time.Millisecond})
	before := d.State().Controls["in.6.fader"].Value
	events, cancel := d.Subscribe()
	defer cancel()

	start := time.Now()
	done := make(chan error, 1)
	go func() { done <- d.Set(bg, "in.6.fader", -3.5) }()
	time.Sleep(30 * time.Millisecond)
	if got := d.State().Controls["in.6.fader"].Value; got != before {
		t.Fatalf("fader changed to %v before the latency passed", got)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took < 80*time.Millisecond {
		t.Errorf("Set returned after %v, want at least the 80 ms latency", took)
	}
	c := d.State().Controls["in.6.fader"]
	if c.Value != -3.5 || c.From != FromClient {
		t.Errorf("control = %+v, want -3.5 from the client", c)
	}

	var changes []Control
	timeout := time.After(100 * time.Millisecond)
collect:
	for {
		select {
		case ev := <-events:
			changes = append(changes, ev.Changes...)
		case <-timeout:
			break collect
		}
	}
	if len(changes) != 1 || changes[0].ID != "in.6.fader" || changes[0].Value != -3.5 {
		t.Errorf("events = %+v, want exactly one change of in.6.fader to -3.5", changes)
	}
}

func TestDemoSameSeedGivesTheSameMeterSequence(t *testing.T) {
	a := newDemo(t, DemoOptions{Seed: 7})
	b := newDemo(t, DemoOptions{Seed: 7})
	c := newDemo(t, DemoOptions{Seed: 8})
	differs := false
	moves := false
	var first MeterFrame
	for seq := uint64(0); seq < 200; seq++ {
		fa, fb, fc := a.Frame(seq), b.Frame(seq), c.Frame(seq)
		if !slices.Equal(fa.Levels, fb.Levels) || !slices.Equal(fa.Peaks, fb.Peaks) || !slices.Equal(fa.Clip, fb.Clip) {
			t.Fatalf("frame %d differs between two demos with the same seed", seq)
		}
		differs = differs || !slices.Equal(fa.Levels, fc.Levels)
		if seq == 0 {
			first = fa
		}
		moves = moves || !slices.Equal(fa.Levels, first.Levels)
	}
	if !differs {
		t.Error("a different seed gave the same meters")
	}
	if !moves {
		t.Error("the meters never move")
	}
}

func TestDemoMeterFramesAreSane(t *testing.T) {
	d := newDemo(t, DemoOptions{Seed: 1})
	strips := d.MeterStrips()
	// 38 channels, 8 FX, 16 auxes, 8 groups, main left and right. No VCAs.
	if len(strips) != 72 || strips[0] != "in.1" || strips[38] != "fx.1" || strips[70] != "main.l" || strips[71] != "main.r" {
		t.Fatalf("%d meter strips: %v", len(strips), strips)
	}
	live := 0
	for seq := uint64(0); seq < 100; seq++ {
		f := d.Frame(seq)
		if len(f.Levels) != 72 || len(f.Peaks) != 72 || len(f.Clip) != 72 || f.Seq != seq {
			t.Fatalf("frame %d has the wrong shape", seq)
		}
		for i := range f.Levels {
			if f.Levels[i] < 0 || f.Levels[i] > 1 || f.Peaks[i] < f.Levels[i] || f.Peaks[i] > 1 {
				t.Fatalf("frame %d strip %s: level %v peak %v", seq, strips[i], f.Levels[i], f.Peaks[i])
			}
		}
		if seq == 50 {
			for _, v := range f.Levels[:38] {
				if v > 0 {
					live++
				}
			}
		}
	}
	if live < 15 || live == 38 {
		t.Errorf("%d of 38 channels have signal; want most, with a few silent", live)
	}
}

func TestDemoMainMeterFollowsFadersAndMutesButInputMetersDoNot(t *testing.T) {
	d := newDemo(t, DemoOptions{Seed: 3, Latency: -1})
	main := func(f MeterFrame) float32 { return f.Levels[70] }
	before := d.Frame(30)
	if main(before) == 0 {
		t.Fatal("the main meter is silent with the mix up")
	}
	for i := 1; i <= 38; i++ {
		if err := d.Set(bg, ID("in", i, "mute"), true); err != nil {
			t.Fatal(err)
		}
	}
	muted := d.Frame(30)
	if main(muted) != 0 {
		t.Errorf("main meter = %v with every channel muted, want 0", main(muted))
	}
	if !slices.Equal(before.Levels[:38], muted.Levels[:38]) {
		t.Error("muting changed the input meters; on the console they are before the mute")
	}

	// Bring up one channel that has signal.
	ch := 0
	for i, v := range before.Levels[:38] {
		if v > 0.2 {
			ch = i + 1
			break
		}
	}
	if ch == 0 {
		t.Fatal("no channel has signal at frame 30")
	}
	fader := ID("in", ch, "fader")
	if err := d.Set(bg, ID("in", ch, "mute"), false); err != nil {
		t.Fatal(err)
	}
	d.Set(bg, fader, 0.0)
	loud := main(d.Frame(30))
	d.Set(bg, fader, -20.0)
	quiet := main(d.Frame(30))
	d.Set(bg, fader, FaderOff)
	off := main(d.Frame(30))
	if !(loud > quiet && quiet > off && off == 0) {
		t.Errorf("main meter at 0, -20 and off = %v, %v, %v; want falling to 0", loud, quiet, off)
	}
	d.Set(bg, fader, 0.0)
	d.Set(bg, "main.mute", true)
	if got := main(d.Frame(30)); got != 0 {
		t.Errorf("main meter = %v with the main muted", got)
	}
}

func TestDemoWritesRunOneAtATime(t *testing.T) {
	d := newDemo(t, DemoOptions{Latency: 40 * time.Millisecond})
	start := time.Now()
	errs := make(chan error, 3)
	for _, id := range []string{"in.1.mute", "in.2.mute", "in.3.mute"} {
		go func() { errs <- d.Set(bg, id, true) }()
	}
	for i := 0; i < 3; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	if took := time.Since(start); took < 120*time.Millisecond {
		t.Errorf("three writes took %v, want at least three latencies (120 ms)", took)
	}
}

func TestDemoNewerWriteReplacesOneStillWaiting(t *testing.T) {
	d := newDemo(t, DemoOptions{Latency: 60 * time.Millisecond})
	busy := make(chan error, 1)
	go func() { busy <- d.Set(bg, "in.9.mute", true) }() // occupies the writer
	time.Sleep(15 * time.Millisecond)
	old := make(chan error, 1)
	go func() { old <- d.Set(bg, "in.6.fader", -1.0) }()
	time.Sleep(15 * time.Millisecond)
	if err := d.Set(bg, "in.6.fader", -2.0); err != nil {
		t.Fatal(err)
	}
	if err := <-old; !errors.Is(err, ErrSuperseded) {
		t.Errorf("older write: err = %v, want ErrSuperseded", err)
	}
	if err := <-busy; err != nil {
		t.Fatal(err)
	}
	if got := d.State().Controls["in.6.fader"].Value; got != -2.0 {
		t.Errorf("fader = %v, want the newer value -2", got)
	}
}

func TestDemoSetRejectsBadRequests(t *testing.T) {
	d := newDemo(t, DemoOptions{Latency: -1})
	for id, v := range map[string]any{
		"in.6.fader":   13.0,   // above the top of the fader
		"in.6.mute":    1.0,    // not a bool
		"in.6.fader ":  0.0,    // not an id
		"in.40.fader":  0.0,    // a real id, but the show has 38 channels
		"in.6.name":    "Kick", // read-only
		"in.6.pan":     101.0,  // out of range
		"vca.1.pan":    0.0,    // VCAs have no pan
		"main.solo":    true,   // the main has no solo
		"in.0.fader":   0.0,    // strips count from 1
		"in.06.fader":  0.0,    // no leading zeros
		"bus.1.fader":  0.0,    // no such group
		"in.6.fader.":  0.0,    //
		"in.6.gain":    10.0,   // not built yet
		"in.6.solo":    "true", // text is not a bool
		"fx.9.fader":   0.0,    // eight FX returns
		"main.1.mute":  false,  // the main has no number
		"aux.3.mute":   nil,    //
		"in.6.Fader":   0.0,    // ids are lower case
		"in..fader":    0.0,    //
		"":             0.0,    //
		"in.6":         0.0,    //
		"in.6.pan ":    0.0,    //
		"group.9.mute": true,   // eight groups
		"in.49.mute":   true,   // 48 channels at most
		"in.-1.mute":   true,   //
		"in.1e1.mute":  true,   //
		"in.6.fader\n": 0.0,    //
		"vca.8.solo ":  true,   //
		"in.6.mute.x":  true,   //
		"aux.17.fader": 0.0,    // sixteen auxes
		"main.pan":     0.0,    //
		"in.6.name ":   "x",    //
		"IN.6.mute":    true,   //
		"in.6.fader\t": 0.0,    //
		"in. 6.fader":  0.0,    //
		"in.+6.fader":  0.0,    //
		"in.6.":        0.0,    //
		".6.fader":     0.0,    //
		"in.6.fader.2": 0.0,    //
		"in.٦.fader":   0.0,    // digits must be ASCII
	} {
		before := d.State()
		if err := d.Set(bg, id, v); err == nil {
			t.Errorf("Set(%q, %v) succeeded", id, v)
		}
		if after := d.State(); len(after.Controls) != len(before.Controls) {
			t.Errorf("Set(%q) added a control", id)
		}
	}
	if err := d.Set(bg, "in.6.name", "x"); !errors.Is(err, ErrReadOnly) {
		t.Errorf("setting a name: err = %v, want ErrReadOnly", err)
	}
}

func TestDemoPageControlChangesTheStatusAtOnce(t *testing.T) {
	d := newDemo(t, DemoOptions{Latency: time.Hour})
	if err := d.Set(bg, PageControl, PageOutputs); err != nil {
		t.Fatal(err)
	}
	st := d.State().Status
	if stale, _ := st.Stale(); st.Page != PageOutputs || stale {
		t.Errorf("status = %+v", st)
	}
	if err := d.Set(bg, PageControl, "filing"); err == nil {
		t.Error("the demo accepted a page with no strips")
	}
}

func TestCheckValueNormalises(t *testing.T) {
	for _, tc := range []struct {
		id   string
		in   any
		want any
	}{
		{"in.6.fader", -3.14, -3.1}, // the console shows tenths
		{"in.6.fader", 12.0, 12.0},
		{"in.6.fader", -90.0, -90.0},
		{"in.6.fader", -90.1, FaderOff}, // below the bottom is off
		{"in.6.fader", -1000.0, FaderOff},
		{"in.6.fader", FaderOff, FaderOff},
		{"in.6.fader", 3, 3.0}, // whole numbers are fine
		{"fx.2.pan", -100.0, -100.0},
		{"in.6.pan", 12.4, 12.0},
		{"main.fader", -5.0, -5.0},
		{"main.mute", true, true},
		{"vca.8.solo", false, false},
	} {
		got, err := CheckValue(tc.id, tc.in)
		if err != nil || got != tc.want {
			t.Errorf("CheckValue(%s, %v) = %v, %v; want %v", tc.id, tc.in, got, err, tc.want)
		}
	}
}

func TestIDRoundTrip(t *testing.T) {
	for _, id := range []string{"in.6.fader", "fx.2.solo", "aux.16.mute", "group.1.fader", "vca.8.name", "main.fader", "main.mute", "in.48.pan"} {
		g, n, p, err := ParseID(id)
		if err != nil || ID(g, n, p) != id {
			t.Errorf("ParseID(%q) = %s, %d, %s, %v", id, g, n, p, err)
		}
	}
	if StripID("in", 6) != "in.6" || StripID("main", 0) != "main" {
		t.Error("StripID is wrong")
	}
	if Gain(0) != 1 || Gain(FaderOff) != 0 || Gain(-20) < 0.099 || Gain(-20) > 0.101 {
		t.Error("Gain is wrong")
	}
}

func TestDemoShowContents(t *testing.T) {
	d := newDemo(t, DemoOptions{})
	st := d.State()
	if !st.Status.Connected || st.Status.Page != PageInputs {
		t.Errorf("status = %+v", st.Status)
	}
	if stale, _ := st.Status.Stale(); stale {
		t.Error("a demo should never be stale")
	}
	count := map[string]int{}
	sends, eqs := 0, 0
	for id, c := range st.Controls {
		if _, _, _, ok := ParseSend(id); ok {
			sends++
			continue
		}
		if id == SnapshotCurrent || id == SelectedControl {
			continue
		}
		if _, _, _, _, ok := ParseEQ(id); ok {
			eqs++
			continue
		}
		if _, _, _, ok := ParseInput(id); ok {
			continue
		}
		if _, _, _, ok := ParseDyn(id); ok {
			continue
		}
		g, _, p, err := ParseID(id)
		if err != nil {
			t.Errorf("state holds an id that does not parse: %q", id)
		}
		if p == "name" {
			count[g]++
			if c.Value == "" {
				t.Errorf("%s is empty", id)
			}
		}
	}
	if eqs != 38*22 {
		t.Errorf("%d EQ controls, want 22 for each of 38 channels", eqs)
	}
	if sends != 38*Auxes*3 {
		t.Errorf("%d send controls, want level, on and pre for 38 channels and %d auxes", sends, Auxes)
	}
	want := map[string]int{"in": 38, "fx": 8, "aux": 16, "group": 8, "vca": 8, "main": 1}
	for g, n := range want {
		if count[g] != n {
			t.Errorf("%d %s strips, want %d", count[g], g, n)
		}
	}
	for _, id := range []string{"in.38.fader", "in.38.mute", "in.38.solo", "in.38.pan", "fx.8.pan", "vca.8.fader", "main.fader", "main.mute"} {
		if _, ok := st.Controls[id]; !ok {
			t.Errorf("no %s", id)
		}
	}
	for _, id := range []string{"in.39.fader", "vca.1.pan", "main.solo"} {
		if _, ok := st.Controls[id]; ok {
			t.Errorf("unexpected %s", id)
		}
	}
	if got := newDemo(t, DemoOptions{Channels: 48}).State().Controls["in.48.name"].Value; got != "Ch 48" {
		t.Errorf("in.48.name = %v", got)
	}
	// The whole state must survive JSON: no infinities.
	if _, err := json.Marshal(st); err != nil {
		t.Errorf("state does not marshal: %v", err)
	}
	if b, _ := json.Marshal(d.Frame(3)); !strings.Contains(string(b), `"levels"`) {
		t.Errorf("frame JSON = %s", b)
	}
}

func TestDemoMeterSubscription(t *testing.T) {
	d := newDemo(t, DemoOptions{MeterEvery: 2 * time.Millisecond})
	frames, cancel := d.SubscribeMeters()
	slow, cancelSlow := d.SubscribeMeters() // never read
	defer cancelSlow()

	var last uint64
	for i := 0; i < 20; i++ {
		select {
		case f := <-frames:
			if i > 0 && f.Seq <= last {
				t.Fatalf("frame %d came after %d", f.Seq, last)
			}
			last = f.Seq
			if len(f.Levels) != len(d.MeterStrips()) {
				t.Fatal("frame and strip list differ in length")
			}
		case <-time.After(time.Second):
			t.Fatal("no meter frame within a second")
		}
	}
	cancel()
	if _, ok := <-frames; ok {
		for range frames {
		}
	}
	// The slow subscriber is still subscribed and holds a few old frames.
	select {
	case _, ok := <-slow:
		if !ok {
			t.Error("a slow meter subscriber was disconnected")
		}
	default:
		t.Error("the slow subscriber received nothing")
	}
}

func TestDemoCloseFailsWaitingWritesAndEndsStreams(t *testing.T) {
	d := NewDemo(DemoOptions{Latency: 200 * time.Millisecond, MeterEvery: 5 * time.Millisecond})
	events, _ := d.Subscribe()
	frames, _ := d.SubscribeMeters()
	first := make(chan error, 1)
	go func() { first <- d.Set(bg, "in.1.mute", true) }()
	time.Sleep(20 * time.Millisecond)
	second := make(chan error, 1)
	go func() { second <- d.Set(bg, "in.2.mute", true) }()
	time.Sleep(20 * time.Millisecond)

	d.Close()
	for _, ch := range []chan error{first, second} {
		if err := <-ch; !errors.Is(err, ErrClosed) {
			t.Errorf("write during Close: err = %v, want ErrClosed", err)
		}
	}
	for range events {
	}
	for range frames {
	}
	if err := d.Set(bg, "in.3.mute", true); !errors.Is(err, ErrClosed) {
		t.Errorf("Set after Close: err = %v, want ErrClosed", err)
	}
	d.Close() // twice is fine
}

func TestDemoSetGivesUpWhenTheCallerDoes(t *testing.T) {
	d := newDemo(t, DemoOptions{Latency: 80 * time.Millisecond})
	go d.Set(bg, "in.1.mute", true) // occupies the writer
	time.Sleep(10 * time.Millisecond)
	ctx, cancel := context.WithTimeout(bg, 10*time.Millisecond)
	defer cancel()
	before := d.State().Controls["in.2.mute"].Value
	if err := d.Set(ctx, "in.2.mute", true); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want the deadline error", err)
	}
	time.Sleep(200 * time.Millisecond)
	if got := d.State().Controls["in.2.mute"].Value; got != before {
		t.Error("a write whose caller gave up was applied anyway")
	}
}

func TestDemoSetsASend(t *testing.T) {
	d := newDemo(t, DemoOptions{Latency: time.Millisecond})
	for id, v := range map[string]any{"in.6.send.3.level": -12.5, "in.6.send.3.on": true, "in.6.send.3.pre": true} {
		if err := d.Set(bg, id, v); err != nil {
			t.Fatal(err)
		}
		if got := d.State().Controls[id].Value; got != v {
			t.Errorf("%s = %v, want %v", id, got, v)
		}
	}
}
