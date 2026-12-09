package screen

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/mikeball/venue-remote-control/internal/vnc"
)

func TestDryRunReplaysADrag(t *testing.T) {
	inputs := loadPNG(t, screens+"inputs.png")
	filing := loadPNG(t, screens+"filing-load.png")
	d := NewDryRun(inputs, filing)
	from, to := image.Pt(76, 235), image.Pt(76, 272)

	if err := d.Drag(from, to, 10, 5*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	got := d.Actions()
	want := Action{Kind: "drag", At: from, To: to, Steps: 10, Hold: 5 * time.Millisecond}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("actions = %+v, want one %+v", got, want)
	}
	after, _ := d.Capture(image.Rect(0, 0, 1024, 768))
	if !bytes.Equal(after.Pix, filing.Pix) {
		t.Error("the drag did not advance to the next recorded screen")
	}
	if len(d.Clicks()) != 0 {
		t.Error("a drag was recorded as a click")
	}
}

func TestDryRunRecordsPointerAndKeyActionsInOrder(t *testing.T) {
	inputs := loadPNG(t, screens+"inputs.png")
	d := NewDryRun(inputs)
	p := image.Pt(5, 5)
	d.KeyDown(vnc.KeyCtrl)
	d.PointerDown(p)
	d.PointerMove(p.Add(image.Pt(0, 3)))
	d.PointerUp(p.Add(image.Pt(0, 3)))
	d.KeyUp(vnc.KeyCtrl)
	d.ClickWith(p, vnc.HoldFast)

	var kinds []string
	for _, a := range d.Actions() {
		kinds = append(kinds, a.Kind)
	}
	if got, want := strings.Join(kinds, " "), "keydown down move up keyup click"; got != want {
		t.Errorf("actions = %q, want %q", got, want)
	}
	if last := d.Actions()[5]; last.Hold != vnc.HoldFast {
		t.Errorf("click hold = %v, want HoldFast", last.Hold)
	}
}

func TestDragWritesOneLogLine(t *testing.T) {
	inputs := loadPNG(t, screens+"inputs.png")
	var buf bytes.Buffer
	sc := New(NewDryRun(inputs))
	sc.Log = NewActionLog(&buf, t.TempDir())

	if err := sc.Drag("fader ch 28", image.Pt(76, 235), image.Pt(76, 272), 37, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("got %d log lines, want 1:\n%s", len(lines), buf.String())
	}
	var e Entry
	if err := json.Unmarshal([]byte(lines[0]), &e); err != nil {
		t.Fatal(err)
	}
	if e.Action != "drag" || e.Target != "fader ch 28" || e.Result != "ok" || e.Steps != 37 ||
		e.X == nil || *e.X != 76 || *e.Y != 235 || e.ToX == nil || *e.ToX != 76 || *e.ToY != 272 {
		t.Errorf("log entry = %s", lines[0])
	}
}

func TestClickEntriesHaveNoDragFields(t *testing.T) {
	inputs := loadPNG(t, screens+"inputs.png")
	var buf bytes.Buffer
	sc := New(NewDryRun(inputs))
	sc.Log = NewActionLog(&buf, t.TempDir())
	sc.ClickAtWith("ch 30", image.Pt(480, 540), vnc.HoldFast)
	if s := buf.String(); strings.Contains(s, "to_x") || strings.Contains(s, "steps") {
		t.Errorf("click entry carries drag fields: %s", s)
	}
}

func TestWithKeyReleasesTheKeyWhenTheActionFails(t *testing.T) {
	inputs := loadPNG(t, screens+"inputs.png")
	d := NewDryRun(inputs)
	sc := New(d)
	boom := errors.New("boom")

	err := sc.WithKey(vnc.KeyCtrl, func() error { return boom })
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the action's error", err)
	}
	a := d.Actions()
	if len(a) != 2 || a[0].Kind != "keydown" || a[1].Kind != "keyup" || a[1].Key != vnc.KeyCtrl {
		t.Errorf("actions = %+v, want Ctrl down then up", a)
	}
}
