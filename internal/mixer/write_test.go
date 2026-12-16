package mixer

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/onkis/venue-remote-control/assets"
	"github.com/onkis/venue-remote-control/internal/screen"
	"github.com/onkis/venue-remote-control/internal/vnc"
)

// syncBuffer is a bytes.Buffer safe to read while the hub writes.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) entries(t *testing.T, action string) []screen.Entry {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []screen.Entry
	for _, line := range strings.Split(strings.TrimSpace(s.b.String()), "\n") {
		var e screen.Entry
		if line == "" {
			continue
		}
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("bad log line %q", line)
		}
		if e.Action == action {
			out = append(out, e)
		}
	}
	return out
}

// writer is a Live over recorded screens with short waits and a log.
func writer(t *testing.T, frames ...string) (*Live, *screen.DryRun, *syncBuffer) {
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
	d.AdvanceOnKey(vnc.KeyEnter) // Enter in the fader box applies the value
	log := &syncBuffer{}
	l, err := NewLive(dryRunSource{d}, layout, Options{PollWait: 2 * time.Millisecond, RestoreAfter: time.Hour, Log: screen.NewActionLog(log, t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	l.times = writeTimes{cell: 40 * time.Millisecond, boxOpen: 40 * time.Millisecond, fader: 40 * time.Millisecond, settle: 300 * time.Millisecond, attempts: 3}
	l.settle = 0
	l.typeFaders = true // the tests below that type say so; drag tests switch it off
	t.Cleanup(l.Close)
	eventually(t, "the first read", func() bool { return l.State().Status.Page != "" })
	return l, d, log
}

// did lists the clicks, typing and keys sent, leaving out pointer moves.
func did(d *screen.DryRun) []screen.Action {
	var out []screen.Action
	for _, a := range d.Actions() {
		if a.Kind != "move" {
			out = append(out, a)
		}
	}
	return out
}

// Channel 28's cells: its bank starts at x 401, it is the fourth strip.
var (
	mute28 = image.Pt(452, 594)
	solo28 = image.Pt(452, 579)
	box    = image.Pt(76, 429)
)

func TestSetMuteOnAMutedChannelSendsNoClick(t *testing.T) {
	l, d, log := writer(t, "inputs-ch28-muted.png")
	if err := l.Set(bg, "in.28.mute", true); err != nil {
		t.Fatal(err)
	}
	if a := did(d); len(a) != 0 {
		t.Errorf("actions = %+v, want none", a)
	}
	if c := l.State().Controls["in.28.mute"]; c.Value != true {
		t.Errorf("state = %+v", c)
	}
	if w := log.entries(t, "write"); len(w) != 1 || w[0].Target != "in.28.mute" || w[0].Requested != "true" || w[0].Reached != "true" || w[0].Result != "ok" {
		t.Errorf("log = %+v", w)
	}
}

func TestSetMuteClicksTheCellOnce(t *testing.T) {
	l, d, _ := writer(t, "inputs-ch28-clear.png", "inputs-ch28-muted.png")
	if err := l.Set(bg, "in.28.mute", true); err != nil {
		t.Fatal(err)
	}
	want := screen.Action{Kind: "click", At: mute28, Hold: vnc.HoldFast}
	if a := did(d); len(a) != 1 || a[0] != want {
		t.Errorf("actions = %+v, want one %+v", a, want)
	}
	if c := l.State().Controls["in.28.mute"]; c.Value != true || c.From != FromClient {
		t.Errorf("state = %+v", c)
	}
	// The pointer is moved off the cell, with no button down.
	moves := 0
	for _, a := range d.Actions() {
		if a.Kind == "move" {
			moves++
			if a.At.Y >= 485 {
				t.Errorf("pointer parked at %v, inside the band", a.At)
			}
		}
	}
	if moves != 1 {
		t.Errorf("%d pointer moves, want 1", moves)
	}
}

func TestSetSoloAndUnmute(t *testing.T) {
	l, d, _ := writer(t, "inputs-ch28-clear.png", "inputs-ch28-soloed.png")
	if err := l.Set(bg, "in.28.solo", true); err != nil {
		t.Fatal(err)
	}
	if a := did(d); len(a) != 1 || a[0].At != solo28 {
		t.Errorf("solo actions = %+v", a)
	}
	l2, d2, _ := writer(t, "inputs-ch28-muted.png", "inputs-ch28-clear.png")
	if err := l2.Set(bg, "in.28.mute", false); err != nil {
		t.Fatal(err)
	}
	if a := did(d2); len(a) != 1 || a[0].At != mute28 {
		t.Errorf("unmute actions = %+v", a)
	}
}

func TestASwallowedClickIsRetriedOnce(t *testing.T) {
	l, d, _ := writer(t, "inputs-ch28-clear.png", "inputs-ch28-muted.png")
	d.IgnoreClicks(1)
	if err := l.Set(bg, "in.28.mute", true); err != nil {
		t.Fatal(err)
	}
	if n := len(d.Clicks()); n != 2 {
		t.Errorf("%d clicks, want 2: one swallowed, one that worked", n)
	}
}

func TestMuteThatNeverChangesFailsAfterThreeClicksWithAScreenshot(t *testing.T) {
	l, d, log := writer(t, "inputs-ch28-clear.png")
	err := l.Set(bg, "in.28.mute", true)
	if err == nil || !strings.Contains(err.Error(), "did not change after 3 clicks") {
		t.Fatalf("err = %v", err)
	}
	if n := len(d.Clicks()); n != 3 {
		t.Errorf("%d clicks, want 3", n)
	}
	w := log.entries(t, "write")
	if len(w) != 1 || w[0].Result != "error" || w[0].Screenshot == "" {
		t.Fatalf("log = %+v, want one failed write with a screenshot", w)
	}
	if _, err := os.Stat(w[0].Screenshot); err != nil {
		t.Errorf("screenshot not saved: %v", err)
	}
	// The hub keeps running.
	if err := l.Set(bg, "in.28.mute", false); err != nil {
		t.Errorf("a later write failed: %v", err)
	}
}

func TestSetFaderTypesIntoTheOpenBox(t *testing.T) {
	l, d, log := writer(t, "inputs-ch28-clear.png", "inputs-ch28-box-open.png", "inputs-ch28-box-entered.png")
	if err := l.Set(bg, "in.28.fader", -5.0); err != nil {
		t.Fatal(err)
	}
	a := did(d)
	want := []screen.Action{
		{Kind: "click", At: box, Hold: vnc.HoldFast},
		{Kind: "type", Text: "-5.0"},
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
	c := l.State().Controls["in.28.fader"]
	if c.Value != -5.0 || c.Approx || c.From != FromClient {
		t.Errorf("state = %+v, want exactly -5 from the client", c)
	}
	// Later frames show the cap where -5 puts it: the exact value stays.
	time.Sleep(60 * time.Millisecond)
	if c := l.State().Controls["in.28.fader"]; c.Value != -5.0 || c.Approx {
		t.Errorf("after more polls state = %+v", c)
	}
	if w := log.entries(t, "write"); len(w) != 1 || w[0].Requested != "-5" || w[0].Reached != "-5.0 dB" {
		t.Errorf("log = %+v", w)
	}
	// Asking again for the same value does nothing.
	if err := l.Set(bg, "in.28.fader", -5.0); err != nil {
		t.Fatal(err)
	}
	if n := len(did(d)); n != len(want) {
		t.Errorf("a repeat of the same value sent %d more actions", n-len(want))
	}
}

func TestSetFaderSelectsTheChannelFirst(t *testing.T) {
	// Channel 6 is selected in inputs.png.
	l, d, _ := writer(t, "inputs.png", "inputs-ch28-clear.png", "inputs-ch28-box-open.png", "inputs-ch28-box-entered.png")
	if err := l.Set(bg, "in.28.fader", -5.0); err != nil {
		t.Fatal(err)
	}
	a := did(d)
	if len(a) != 4 || a[0].At != image.Pt(452, 540) || a[1].At != box || a[2].Text != "-5.0" || a[3].Key != vnc.KeyEnter {
		t.Errorf("actions = %+v, want select 28, click the box, type, Enter", a)
	}
}

func TestSetFaderTypesNothingIfTheBoxDoesNotOpen(t *testing.T) {
	l, d, log := writer(t, "inputs-ch28-clear.png")
	err := l.Set(bg, "in.28.fader", -5.0)
	if err == nil || !strings.Contains(err.Error(), "did not reach -5.0 dB after 3 attempts") {
		t.Fatalf("err = %v", err)
	}
	for _, a := range did(d) {
		if a.Kind != "click" || a.At != box {
			t.Errorf("sent %+v; only clicks on the box are allowed while it stays closed", a)
		}
	}
	if n := len(d.Clicks()); n != 3 {
		t.Errorf("%d clicks, want 3", n)
	}
	if w := log.entries(t, "write"); len(w) != 1 || w[0].Screenshot == "" || w[0].Reached != "-2.9 dB" {
		t.Errorf("log = %+v", w)
	}
	if c := l.State().Controls["in.28.fader"]; c.Value != -2.9 {
		t.Errorf("state = %+v, want the console's -2.9", c)
	}
}

func TestSetFaderClosesABoxThatDidNotTakeTheValue(t *testing.T) {
	// The box opens, but Enter changes nothing: Escape is pressed, and
	// the write fails after three tries.
	l, d, _ := writer(t, "inputs-ch28-clear.png", "inputs-ch28-box-open.png")
	d.AdvanceOnKey(vnc.KeyTab) // undo the default: Enter must not advance
	err := l.Set(bg, "in.28.fader", -5.0)
	if err == nil {
		t.Fatal("want an error")
	}
	esc := 0
	for _, a := range did(d) {
		if a.Kind == "key" && a.Key == vnc.KeyEscape {
			esc++
		}
	}
	if esc == 0 {
		t.Errorf("the open box was never closed: %+v", did(d))
	}
}

func TestSetFaderRefusesAHeldFader(t *testing.T) {
	l, d, log := writer(t, "inputs-ch28-held.png")
	err := l.Set(bg, "in.28.fader", -5.0)
	if !errors.Is(err, ErrHeld) {
		t.Fatalf("err = %v, want ErrHeld", err)
	}
	if a := did(d); len(a) != 0 {
		t.Errorf("actions = %+v, want none", a)
	}
	if w := log.entries(t, "write"); len(w) != 1 || w[0].Screenshot != "" {
		t.Errorf("log = %+v; a held fader is not a failure worth a screenshot", w)
	}
}

func TestOperatorWinsDropsAStaleCommand(t *testing.T) {
	// The request was made when the fader showed 0 dB; by the time it
	// runs the console shows -10.
	l, d, _ := writer(t, "inputs-ch28-fader-10.png")
	loc := l.where["in.28"]
	var err error
	if derr := l.Do(bg, Command{Name: "stale", Priority: Write, Run: func(tn *Turn) error {
		_, err = l.setFader(tn, "in.28.fader", loc, -5.0, Control{ID: "in.28.fader", Value: 0.0}, true)
		return nil
	}}); derr != nil {
		t.Fatal(derr)
	}
	if !errors.Is(err, ErrOperatorMoved) {
		t.Fatalf("err = %v, want ErrOperatorMoved", err)
	}
	if a := did(d); len(a) != 0 {
		t.Errorf("actions = %+v, want none", a)
	}
	if c := l.State().Controls["in.28.fader"]; c.Value != -10.0 || !c.Approx || c.From != FromConsole {
		t.Errorf("state = %+v, want the console's -10", c)
	}

	// A request made against what the console still shows goes ahead.
	l2, d2, _ := writer(t, "inputs-ch28-fader-10.png", "inputs-ch28-box-open.png", "inputs-ch28-box-entered.png")
	if err := l2.Set(bg, "in.28.fader", -5.0); err != nil {
		t.Fatal(err)
	}
	if len(did(d2)) != 3 {
		t.Errorf("actions = %+v", did(d2))
	}
}

func TestOwnEarlierWriteIsNotTheOperator(t *testing.T) {
	// During a drag, a second request is queued while the first is
	// still being written. When it runs the fader has moved, but to
	// where this program put it.
	layout, _ := assets.Layout("3.1.1.286")
	band := layout.Bands[PageInputs]
	l, _, _ := writer(t, "inputs-ch28-box-entered.png")
	if err := l.Do(bg, Command{Name: "check", Priority: Write, Run: func(*Turn) error {
		l.exact["in.28.fader"] = -5.0
		if l.operatorMoved("in.28.fader", band, Control{Value: -2.9}, -5.0) {
			t.Error("our own write was taken for the operator")
		}
		if !l.operatorMoved("in.28.fader", band, Control{Value: -2.9}, -12.0) {
			t.Error("a move to somewhere else was not noticed")
		}
		if l.operatorMoved("in.28.fader", band, Control{Value: -2.9}, -2.2) {
			t.Error("a one-pixel difference was taken for a move")
		}
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
}

func TestWritesGoToTheInputsPageFirst(t *testing.T) {
	l, d, _ := writer(t, "outputs.png", "inputs-ch28-clear.png", "inputs-ch28-muted.png")
	if err := l.Set(bg, "in.28.mute", true); err != nil {
		t.Fatal(err)
	}
	c := d.Clicks()
	if len(c) != 2 || c[0] != image.Pt(62, 28) || c[1] != mute28 {
		t.Errorf("clicks = %v, want the Inputs tab then the mute cell", c)
	}
}

func TestOutputStripsAreWrittenOnTheOutputsPage(t *testing.T) {
	for _, id := range []string{"aux.3", "group.2", "vca.1"} {
		l, d, _ := writer(t, "outputs.png")
		eventually(t, id+" read", func() bool { _, ok := l.State().Controls[id+".mute"]; return ok })
		now := l.State().Controls[id+".mute"].Value.(bool)
		// Asking for what it shows sends nothing.
		if err := l.Set(bg, id+".mute", now); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if a := did(d); len(a) != 0 {
			t.Errorf("%s: actions = %+v, want none", id, a)
		}
		// Asking for the other state clicks that strip's mute cell. The
		// recorded screen never changes, so the write then fails.
		if err := l.Set(bg, id+".mute", !now); err == nil {
			t.Fatalf("%s: want an error from a screen that never changes", id)
		}
		loc := l.where[id]
		band := l.layout.Bands[PageOutputs]
		x, _ := band.X(loc.n)
		if loc.page != PageOutputs {
			t.Fatalf("%s is on page %q", id, loc.page)
		}
		for _, c := range d.Clicks() {
			if c != image.Pt(x+6, band.MuteY) {
				t.Errorf("%s: clicked %v, want its mute cell %v", id, c, image.Pt(x+6, band.MuteY))
			}
		}
		if len(d.Clicks()) != 3 {
			t.Errorf("%s: %d clicks, want 3", id, len(d.Clicks()))
		}
	}
	// A fader write on an output strip uses the same value box. Strip 46
	// of the band is the one selected in the recording.
	l, d, _ := writer(t, "outputs.png")
	sel := ""
	for id, loc := range l.where {
		if loc.page == PageOutputs && loc.n == 46 {
			sel = id
		}
	}
	eventually(t, sel+" read", func() bool { _, ok := l.State().Controls[sel+".fader"]; return ok })
	if err := l.Set(bg, sel+".fader", -5.0); err == nil {
		t.Fatal("want an error from a screen that never changes")
	}
	if c := d.Clicks(); len(c) != 3 || c[0] != box {
		t.Errorf("%s: clicks = %v, want three on the box", sel, c)
	}
	for _, a := range did(d) {
		if a.Kind == "type" {
			t.Errorf("typed %q into a box that never opened", a.Text)
		}
	}
}

func TestWhatCannotBeWrittenYet(t *testing.T) {
	l, d, _ := writer(t, "inputs-ch28-clear.png")
	for id, v := range map[string]any{"in.28.pan": 10.0, "main.fader": 0.0, "main.mute": true} {
		if err := l.Set(bg, id, v); !errors.Is(err, ErrNoWrites) {
			t.Errorf("Set(%s) = %v, want ErrNoWrites", id, err)
		}
	}
	if err := l.Set(bg, "in.40.mute", true); err == nil || !strings.Contains(err.Error(), "does not use this strip") {
		t.Errorf("a channel the show does not use: %v", err)
	}
	if err := l.Set(bg, "in.28.fader", 13.0); err == nil {
		t.Error("a value above the fader's top was accepted")
	}
	if a := did(d); len(a) != 0 {
		t.Errorf("actions = %+v, want none", a)
	}
	if w := l.Writable(); len(w) != 7 || w[0] != "in" || w[6] != "vca" {
		t.Errorf("Writable = %v", w)
	}
}

func TestFaderTextIsAlwaysANumber(t *testing.T) {
	for v, want := range map[float64]string{0: "0.0", -5: "-5.0", 12: "12.0", -90: "-90.0", -8.1: "-8.1", FaderOff: "-150"} {
		if got, err := faderText(v); err != nil || got != want {
			t.Errorf("faderText(%v) = %q, %v; want %q", v, got, err, want)
		}
	}
	nan := 0.0
	nan /= nan
	for _, v := range []float64{12.1, -90.5, -149, nan} {
		if got, err := faderText(v); err == nil {
			t.Errorf("faderText(%v) = %q, want an error", v, got)
		}
	}
}

// dragger is writer with faders set by dragging, as serve does it.
func dragger(t *testing.T, frames ...string) (*Live, *screen.DryRun, *syncBuffer) {
	l, d, log := writer(t, frames...)
	if err := l.Do(bg, Command{Name: "drag mode", Priority: Write, Run: func(*Turn) error { l.typeFaders = false; return nil }}); err != nil {
		t.Fatal(err)
	}
	return l, d, log
}

func TestSetFaderDragsTheLargeFader(t *testing.T) {
	// Channel 28 at -2.9 dB: the large fader's cap is at row 235. At
	// -5 dB it is at row 246. The pointer grabs 17 rows into the cap.
	l, d, log := dragger(t, "inputs-ch28-clear.png", "inputs-ch28-box-entered.png")
	if err := l.Set(bg, "in.28.fader", -5.0); err != nil {
		t.Fatal(err)
	}
	a := did(d)
	if len(a) != 1 || a[0].Kind != "drag" || a[0].At != image.Pt(76, 252) || a[0].To != image.Pt(76, 263) {
		t.Fatalf("actions = %+v, want one drag from (76,252) to (76,263)", a)
	}
	c := l.State().Controls["in.28.fader"]
	if c.Value != -5.0 || !c.Approx || c.From != FromClient {
		t.Errorf("state = %+v, want -5, approximate, from the client", c)
	}
	// The band still shows the cap where -5 puts it: the value stays.
	time.Sleep(60 * time.Millisecond)
	if c := l.State().Controls["in.28.fader"]; c.Value != -5.0 {
		t.Errorf("after more polls state = %+v", c)
	}
	if w := log.entries(t, "write"); len(w) != 1 || w[0].Reached != "-5.0 dB" {
		t.Errorf("log = %+v", w)
	}
	// Asking for a value on the same pixel sends nothing more.
	if err := l.Set(bg, "in.28.fader", -5.0); err != nil {
		t.Fatal(err)
	}
	if n := len(did(d)); n != 1 {
		t.Errorf("a value on the same pixel sent %d more actions", n-1)
	}
}

func TestDragThatDoesNotMoveTheFaderFails(t *testing.T) {
	l, d, log := dragger(t, "inputs-ch28-clear.png")
	err := l.Set(bg, "in.28.fader", -5.0)
	if err == nil || !strings.Contains(err.Error(), "did not reach -5.0 dB after 3 attempts") {
		t.Fatalf("err = %v", err)
	}
	a := did(d)
	if len(a) != 3 {
		t.Fatalf("actions = %+v, want three drags", a)
	}
	for _, x := range a {
		if x.Kind != "drag" || x.At != image.Pt(76, 252) {
			t.Errorf("action %+v, want a drag starting on the cap", x)
		}
	}
	if w := log.entries(t, "write"); len(w) != 1 || w[0].Screenshot == "" {
		t.Errorf("log = %+v", w)
	}
}

func TestDragRefusesAHeldFaderAndDragsToOff(t *testing.T) {
	l, d, _ := dragger(t, "inputs-ch28-held.png")
	if err := l.Set(bg, "in.28.fader", -5.0); !errors.Is(err, ErrHeld) {
		t.Fatalf("err = %v, want ErrHeld", err)
	}
	if a := did(d); len(a) != 0 {
		t.Errorf("actions = %+v, want none", a)
	}
	// Off: the drag goes past the bottom row (380), which the fader
	// cannot pass.
	l2, d2, _ := dragger(t, "inputs-ch28-clear.png")
	_ = l2.Set(bg, "in.28.fader", FaderOff)
	if a := did(d2); len(a) == 0 || a[0].To != image.Pt(76, 380+6+17) {
		t.Errorf("actions = %+v, want a drag to below the bottom of the travel", a)
	}
}

func TestTraceTimesTheStagesOfAWrite(t *testing.T) {
	l, _, _ := dragger(t, "inputs-ch28-clear.png", "inputs-ch28-box-entered.png")
	ctx, tr := WithTrace(bg)
	if err := l.Set(ctx, "in.28.fader", -5.0); err != nil {
		t.Fatal(err)
	}
	queue, run, steps := tr.Times()
	var names []string
	sum := 0.0
	for _, s := range steps {
		names = append(names, s.Name)
		sum += s.MS
	}
	if strings.Join(names, " ") != "read look drag verify" {
		t.Errorf("steps = %v", names)
	}
	if queue < 0 || run <= 0 || sum > run+1 {
		t.Errorf("queue %v, run %v, steps add to %v", queue, run, sum)
	}
	// A set that never reaches the console has no times.
	ctx, tr = WithTrace(bg)
	_ = l.Set(ctx, "main.mute", true)
	if q, r, s := tr.Times(); q != 0 || r != 0 || s != nil {
		t.Errorf("refused set has times %v %v %v", q, r, s)
	}
}

// holder is dragger with the button held between writes. The recorded
// screen moves on with each held move, as a fader following the pointer.
func holder(t *testing.T, idle time.Duration, frames ...string) (*Live, *screen.DryRun) {
	l, d, _ := writer(t, frames...)
	d.AdvanceOnHeldMove()
	if err := l.Do(bg, Command{Name: "hold mode", Priority: Write, Run: func(*Turn) error {
		l.typeFaders, l.holdFaders, l.times.gripIdle = false, true, idle
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
	return l, d
}

func kinds(d *screen.DryRun) string {
	var out []string
	for _, a := range d.Actions() {
		out = append(out, a.Kind)
	}
	return strings.Join(out, " ")
}

func TestHeldFaderTakesOneMovePerValue(t *testing.T) {
	l, d := holder(t, time.Hour, "inputs-ch28-clear.png", "inputs-ch28-box-entered.png")
	if err := l.Set(bg, "in.28.fader", -5.0); err != nil {
		t.Fatal(err)
	}
	a := d.Actions()
	if kinds(d) != "down move" || a[0].At != image.Pt(76, 252) || a[1].At != image.Pt(76, 263) {
		t.Fatalf("actions = %+v, want press on the cap and one move, button left down", a)
	}
	// Further values: one move each, nothing else.
	ctx, tr := WithTrace(bg)
	if err := l.Set(ctx, "in.28.fader", -10.0); err != nil {
		t.Fatal(err)
	}
	if err := l.Set(bg, "in.28.fader", 0.0); err != nil {
		t.Fatal(err)
	}
	a = d.Actions()
	if kinds(d) != "down move move move" || a[2].At != image.Pt(76, 272+17) || a[3].At != image.Pt(76, 220+17) {
		t.Fatalf("actions = %+v", a)
	}
	if _, _, steps := tr.Times(); len(steps) != 1 || steps[0].Name != "move" {
		t.Errorf("steps = %+v, want one move", steps)
	}
	if c := l.State().Controls["in.28.fader"]; c.Value != 0.0 || !c.Approx {
		t.Errorf("state = %+v", c)
	}
	// Close lets go, where the pointer is.
	l.Close()
	a = d.Actions()
	if len(a) < 5 || a[4].Kind != "up" || a[4].At != image.Pt(76, 237) {
		t.Errorf("after Close actions = %+v, want the button released at (76,237)", a)
	}
}

func TestHeldFaderIsLetGoWhenIdle(t *testing.T) {
	l, d := holder(t, 40*time.Millisecond, "inputs-ch28-clear.png", "inputs-ch28-box-entered.png")
	if err := l.Set(bg, "in.28.fader", -5.0); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the release", func() bool { return strings.HasPrefix(kinds(d), "down move up") })
	if a := d.Actions(); a[2].At != image.Pt(76, 263) {
		t.Errorf("released at %v, want where the pointer was", a[2].At)
	}
	// The pointer is then parked off the band and the panel.
	eventually(t, "the park", func() bool { return kinds(d) == "down move up move" })
}

func TestHeldFaderIsLetGoBeforeAnythingElseUsesThePointer(t *testing.T) {
	l, d := holder(t, time.Hour, "inputs-ch28-clear.png", "inputs-ch28-box-entered.png", "inputs-ch28-muted.png")
	if err := l.Set(bg, "in.28.fader", -5.0); err != nil {
		t.Fatal(err)
	}
	// The recording's last frame has the mute lit, so one click does it.
	_ = l.Set(bg, "in.28.mute", true)
	k := kinds(d)
	if !strings.HasPrefix(k, "down move up move click") {
		t.Errorf("actions = %s, want the fader released (and the pointer parked) before the click", k)
	}

	// A page change lets go first too.
	l2, d2 := holder(t, time.Hour, "inputs-ch28-clear.png", "inputs-ch28-box-entered.png")
	if err := l2.Set(bg, "in.28.fader", -5.0); err != nil {
		t.Fatal(err)
	}
	_ = l2.Set(bg, PageControl, PageOutputs)
	if k := kinds(d2); !strings.HasPrefix(k, "down move up move key") {
		t.Errorf("actions = %s, want the release before the page key", k)
	}
}

func TestGrabThatDoesNotMoveTheFaderReleasesTheButton(t *testing.T) {
	l, d, _ := writer(t, "inputs-ch28-clear.png")
	if err := l.Do(bg, Command{Name: "hold mode", Priority: Write, Run: func(*Turn) error {
		l.typeFaders, l.holdFaders = false, true
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
	if err := l.Set(bg, "in.28.fader", -5.0); err == nil {
		t.Fatal("want an error")
	}
	downs, ups := 0, 0
	for _, a := range d.Actions() {
		switch a.Kind {
		case "down":
			downs++
		case "up":
			ups++
		}
	}
	if downs != 3 || ups != 3 {
		t.Errorf("%d presses, %d releases; every failed grab must release", downs, ups)
	}
}

// miniDragger is a dragger that drags the band's small fader.
func miniDragger(t *testing.T, frames ...string) (*Live, *screen.DryRun, *syncBuffer) {
	l, d, log := dragger(t, frames...)
	if err := l.Do(bg, Command{Name: "mini mode", Priority: Write, Run: func(*Turn) error { l.miniFaders = true; return nil }}); err != nil {
		t.Fatal(err)
	}
	return l, d, log
}

func TestMiniFaderIsDraggedInTheBand(t *testing.T) {
	// Channel 28 at -2.9 dB: the small fader's cap is at row 624. At
	// -10 dB it is at row 635. The pointer grabs 11 rows into the cap,
	// in the strip's centre column (x 452).
	l, d, log := miniDragger(t, "inputs-ch28-clear.png", "inputs-ch28-fader-10.png")
	if err := l.Set(bg, "in.28.fader", -10.0); err != nil {
		t.Fatal(err)
	}
	a := did(d)
	if len(a) != 1 || a[0].Kind != "drag" || a[0].At != image.Pt(452, 635) || a[0].To != image.Pt(452, 646) {
		t.Fatalf("actions = %+v, want one drag from (452,635) to (452,646)", a)
	}
	c := l.State().Controls["in.28.fader"]
	if c.Value != -10.0 || !c.Approx || c.From != FromClient {
		t.Errorf("state = %+v, want -10, approximate, from the client", c)
	}
	if w := log.entries(t, "write"); len(w) != 1 || w[0].Reached != "-10.0 dB" {
		t.Errorf("log = %+v", w)
	}
	// A value on the same pixel sends nothing more.
	if err := l.Set(bg, "in.28.fader", -10.0); err != nil {
		t.Fatal(err)
	}
	if n := len(did(d)); n != 1 {
		t.Errorf("a value on the same pixel sent %d more actions", n-1)
	}
}

func TestMiniFaderDragSelectsNothing(t *testing.T) {
	// Channel 27 is not the selected strip. The screen never changes, so
	// the write fails; what matters is that only drags were sent.
	l, d, _ := miniDragger(t, "inputs-ch28-clear.png")
	before, ok := l.State().Controls["in.27.fader"].Value.(float64)
	if !ok {
		t.Fatal("channel 27 has no fader in this frame")
	}
	want := -20.0
	if before < -15 {
		want = 0
	}
	if err := l.Set(bg, "in.27.fader", want); err == nil || !strings.Contains(err.Error(), "after 3 attempts") {
		t.Fatalf("err = %v", err)
	}
	a := did(d)
	if len(a) != 3 {
		t.Fatalf("actions = %+v, want three drags", a)
	}
	for _, x := range a {
		if x.Kind != "drag" || x.At.X != 452-15 {
			t.Errorf("action %+v, want a drag on channel 27's small fader", x)
		}
	}
}

func TestMiniFaderRefusesAHeldFaderAndDragsToOff(t *testing.T) {
	l, d, log := miniDragger(t, "inputs-ch28-held.png")
	if err := l.Set(bg, "in.28.fader", -5.0); !errors.Is(err, ErrHeld) {
		t.Fatalf("err = %v, want ErrHeld", err)
	}
	if a := did(d); len(a) != 0 {
		t.Errorf("actions = %+v, want none", a)
	}
	// The refusal is explained in the log, with the frame it was read from.
	if h := log.entries(t, "held"); len(h) != 1 || !strings.Contains(h[0].Target, "in.28.fader attempt 1: cap row") || !strings.Contains(h[0].Target, "last button-up: none") {
		t.Errorf("held log = %+v", h)
	}
	if w := log.entries(t, "write"); len(w) != 1 || w[0].Screenshot == "" {
		t.Errorf("write log = %+v, want a screenshot of the touched fader", w)
	}
	// Off: the drag goes past the bottom row (667).
	l2, d2, _ := miniDragger(t, "inputs-ch28-clear.png")
	_ = l2.Set(bg, "in.28.fader", FaderOff)
	if a := did(d2); len(a) == 0 || a[0].To != image.Pt(452, 667+6+11) {
		t.Errorf("actions = %+v, want a drag to below the bottom of the travel", a)
	}
}

func TestHeldMiniFaderTakesOneMovePerValue(t *testing.T) {
	l, d := holder(t, time.Hour, "inputs-ch28-clear.png", "inputs-ch28-fader-10.png")
	if err := l.Do(bg, Command{Name: "mini mode", Priority: Write, Run: func(*Turn) error { l.miniFaders = true; return nil }}); err != nil {
		t.Fatal(err)
	}
	if err := l.Set(bg, "in.28.fader", -10.0); err != nil {
		t.Fatal(err)
	}
	a := d.Actions()
	if kinds(d) != "down move" || a[0].At != image.Pt(452, 635) || a[1].At != image.Pt(452, 646) {
		t.Fatalf("actions = %+v, want press on the small cap and one move, button left down", a)
	}
	// Further values: one move each. 0 dB is row 620, -20 dB row 649.
	if err := l.Set(bg, "in.28.fader", 0.0); err != nil {
		t.Fatal(err)
	}
	if err := l.Set(bg, "in.28.fader", -20.0); err != nil {
		t.Fatal(err)
	}
	a = d.Actions()
	if kinds(d) != "down move move move" || a[2].At != image.Pt(452, 620+11) || a[3].At != image.Pt(452, 649+11) {
		t.Fatalf("actions = %+v", a)
	}
	l.Close()
	a = d.Actions()
	if len(a) < 5 || a[4].Kind != "up" || a[4].At != image.Pt(452, 660) {
		t.Errorf("after Close actions = %+v, want the button released at (452,660)", a)
	}
}

func TestTouchedMarkLeftByOurOwnDragIsNotTheOperator(t *testing.T) {
	// After the drag the console still draws the cap as touched for a
	// moment. The next read must not take that for the operator: the
	// write goes on trying rather than being refused as held.
	l, d, log := miniDragger(t, "inputs-ch28-clear.png", "inputs-ch28-held.png")
	err := l.Set(bg, "in.28.fader", -20.0)
	if err == nil || errors.Is(err, ErrHeld) || !strings.Contains(err.Error(), "after 3 attempts") {
		t.Fatalf("err = %v, want the drag retried, not refused as held", err)
	}
	if a := did(d); len(a) != 3 {
		t.Errorf("actions = %+v, want three drags", a)
	}
	if h := log.entries(t, "held"); len(h) != 0 {
		t.Errorf("held log = %+v, want none", h)
	}
}
