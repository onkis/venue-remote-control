package mixer

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/onkis/venue-remote-control/internal/screen"
	"github.com/onkis/venue-remote-control/internal/vnc"
)

// stepper is a writer whose page keys work as the console's do.
func stepper(t *testing.T, frames ...string) (*Live, *screen.DryRun, *syncBuffer) {
	t.Helper()
	l, d, log := writer(t, frames...)
	d.AdvanceOnKey(vnc.KeyF4)
	d.AdvanceOnKey(vnc.KeyF1)
	return l, d, log
}

func TestSnapshotNextPressesF4ClicksPlusAndGoesStraightBack(t *testing.T) {
	l, d, log := stepper(t, "inputs.png", "snapshots-003.png", "snapshots-004.png", "inputs.png")
	var first string
	eventually(t, "the snapshot row", func() bool { first, _ = l.State().Controls[SnapshotCurrent].Value.(string); return first != "" })
	events, cancel := l.Subscribe()
	defer cancel()
	if err := l.Set(bg, SnapshotStep, SnapshotNext); err != nil {
		t.Fatal(err)
	}
	// The name is published by the step itself, not by a later poll.
	if now := l.State().Controls[SnapshotCurrent].Value; now == first {
		t.Error("the name had not changed when the step returned")
	}
	a := did(d)
	if len(a) != 3 || a[0].Kind != "key" || a[0].Key != vnc.KeyF4 ||
		a[1].Kind != "click" || a[1].At != image.Pt(114, 128) || a[1].Hold != snapshotHold ||
		a[2].Kind != "key" || a[2].Key != vnc.KeyF1 {
		t.Errorf("actions = %+v, want F4, one click on (+), F1", a)
	}
	if w := log.entries(t, "write"); len(w) != 1 || w[0].Target != SnapshotStep || w[0].Requested != "next" || w[0].Result != "ok" {
		t.Errorf("log = %+v", w)
	}
	// The visit is too short to report: no "meters paused" for it.
	time.Sleep(50 * time.Millisecond)
	for more := true; more; {
		select {
		case ev := <-events:
			if ev.Status != nil && ev.Status.Page == PageSnapshots {
				t.Error("the status reported the Snapshots page")
			}
		default:
			more = false
		}
	}
	if page := l.State().Status.Page; page != PageInputs {
		t.Errorf("page = %q, want inputs", page)
	}
}

func TestSnapshotStepSkipsTheMainTabWaitOnceMainWasSeen(t *testing.T) {
	old := snapshotMainWait
	snapshotMainWait = time.Hour // a wait here would hang the test
	t.Cleanup(func() { snapshotMainWait = old })
	// Starting on the Snapshots page lets onFrame see MAIN showing.
	l, d, _ := stepper(t, "snapshots-003.png", "snapshots-004.png")
	eventually(t, "MAIN to be seen", func() bool {
		seen := false
		l.Do(bg, Command{Name: "peek", Priority: Read, Run: func(*Turn) error { seen = l.snapshotsOnMain; return nil }})
		return seen
	})
	if err := l.Set(bg, SnapshotStep, SnapshotNext); err != nil {
		t.Fatal(err)
	}
	// Already on the page: one click, no keys, and it stays there.
	if a := did(d); len(a) != 1 || a[0].At != image.Pt(114, 128) {
		t.Errorf("actions = %+v, want one click on (+)", a)
	}
}

func TestSnapshotPrevClicksMinus(t *testing.T) {
	l, d, _ := stepper(t, "snapshots-004.png", "snapshots-003.png")
	if err := l.Set(bg, SnapshotStep, SnapshotPrev); err != nil {
		t.Fatal(err)
	}
	if a := did(d); len(a) != 1 || a[0].At != image.Pt(63, 128) {
		t.Errorf("actions = %+v, want one click on (–)", a)
	}
}

func TestSnapshotStepThatRecallsNothingClicksOnceSaysSoAndGoesBack(t *testing.T) {
	old := snapshotWait
	snapshotWait = 60 * time.Millisecond
	t.Cleanup(func() { snapshotWait = old })
	// The click changes nothing: the same screen again.
	l, d, log := stepper(t, "inputs.png", "snapshots-003.png", "snapshots-003.png", "inputs.png")
	err := l.Set(bg, SnapshotStep, SnapshotNext)
	if !errors.Is(err, ErrNoSnapshot) {
		t.Fatalf("err = %v, want ErrNoSnapshot", err)
	}
	a := did(d)
	if len(a) != 3 || a[1].Kind != "click" || a[2].Kind != "key" || a[2].Key != vnc.KeyF1 {
		t.Errorf("actions = %+v, want F4, exactly one click (a second could step twice), F1", a)
	}
	if w := log.entries(t, "write"); len(w) != 1 || w[0].Result == "ok" {
		t.Errorf("log = %+v", w)
	}
}

func TestSnapshotStepValues(t *testing.T) {
	for _, v := range []any{"next", "prev"} {
		if got, err := CheckValue(SnapshotStep, v); err != nil || got != v {
			t.Errorf("CheckValue(%v) = %v, %v", v, got, err)
		}
	}
	for _, v := range []any{"first", true, 1.0, nil} {
		if _, err := CheckValue(SnapshotStep, v); err == nil {
			t.Errorf("CheckValue(%v) was accepted", v)
		}
	}
	if _, err := CheckValue(SnapshotCurrent, "x"); !errors.Is(err, ErrReadOnly) {
		t.Errorf("setting %s: %v, want ErrReadOnly", SnapshotCurrent, err)
	}
}

func TestDemoStepsThroughItsSnapshots(t *testing.T) {
	d := NewDemo(DemoOptions{Latency: time.Millisecond})
	t.Cleanup(d.Close)
	name := func() any { return d.State().Controls[SnapshotCurrent].Value }
	if name() != demoSnapshots[0] {
		t.Fatalf("starts on %v", name())
	}
	if err := d.Set(bg, SnapshotStep, SnapshotPrev); !errors.Is(err, ErrNoSnapshot) {
		t.Errorf("previous from the first: %v, want ErrNoSnapshot", err)
	}
	if err := d.Set(bg, SnapshotStep, SnapshotNext); err != nil || name() != demoSnapshots[1] {
		t.Errorf("next: %v, now on %v", err, name())
	}
	if err := d.Set(bg, SnapshotStep, SnapshotPrev); err != nil || name() != demoSnapshots[0] {
		t.Errorf("previous: %v, now on %v", err, name())
	}
}

// A page with no strips, such as Snapshots, never shows a selection.
// The Hub must still leave it for the operator's page.
func TestPageIsRestoredFromAPageWithNoSelection(t *testing.T) {
	sess := newFakeSess(PageInputs, 6)
	h, _ := newHub(t, sess, Options{})
	err := h.Do(bg, Command{Name: "step", Priority: Write, Run: func(tn *Turn) error {
		if err := tn.ShowPage("outputs"); err != nil {
			return err
		}
		sess.setBlur(true)
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, "the page to come back", func() bool { page, _ := sess.at(); return page == PageInputs })
}

func TestLivePublishesTheStatusBarSnapshotRowAsAPicture(t *testing.T) {
	l, _, _ := writer(t, "snapshots-003.png", "snapshots-004.png")
	read := func() (string, image.Image) {
		v, _ := l.State().Controls[SnapshotCurrent].Value.(string)
		raw, ok := strings.CutPrefix(v, "data:image/png;base64,")
		if !ok {
			return v, nil
		}
		b, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		return v, img
	}
	var first string
	eventually(t, "the snapshot row", func() bool { first, _ = read(); return first != "" })
	_, img := read()
	// "003 Key C" is about 90 px wide in a 21 px row.
	if img == nil || img.Bounds().Dy() != 21 || img.Bounds().Dx() < 70 || img.Bounds().Dx() > 120 {
		t.Fatalf("picture = %v", img)
	}
	if err := l.Set(bg, SnapshotStep, SnapshotNext); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the picture to change with the recall", func() bool { v, _ := read(); return v != first })
}
