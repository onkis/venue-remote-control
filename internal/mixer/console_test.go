package mixer

import (
	"context"
	"image"
	"image/draw"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/onkis/venue-remote-control/assets"
	"github.com/onkis/venue-remote-control/internal/screen"
	"github.com/onkis/venue-remote-control/internal/vnc"
)

const screens = "../../testdata/screens/3.1.1.286/"

func loadPNG(t *testing.T, name string) *image.RGBA {
	t.Helper()
	f, err := os.Open(screens + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(src.Bounds())
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
	return img
}

type dryRunSource struct{ d *screen.DryRun }

func (s dryRunSource) Session(context.Context) (Session, error) { return s.d, nil }
func (s dryRunSource) Connects() int                            { return 1 }

// realConsoleHub runs a Hub with the real ScreenConsole over recorded
// screens. Each click moves to the next screen. RestoreAfter is long, so
// the Hub does not try to put the selection back during the test.
func realConsoleHub(t *testing.T, frames ...string) (*Hub, *screen.DryRun, ScreenConsole) {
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
	c := ScreenConsole{Layout: layout, Wait: 30 * time.Millisecond}
	h := New(dryRunSource{d}, c, Options{PollWait: 2 * time.Millisecond, RestoreAfter: time.Hour})
	t.Cleanup(h.Close)
	return h, d, c
}

func TestScreenConsoleReadsPageAndSelection(t *testing.T) {
	layout, _ := assets.Layout("3.1.1.286")
	c := ScreenConsole{Layout: layout}
	for _, tc := range []struct {
		file string
		page string
		sel  int
	}{
		{"inputs.png", "inputs", 6},
		{"inputs-ch28-clear.png", "inputs", 28},
		{"outputs.png", "outputs", 46}, // VCA 6
		{"filing-load.png", "filing", 0},
		{"snapshots.png", "snapshots", 0}, // its band is not read: it can show inputs or outputs
	} {
		img := loadPNG(t, tc.file)
		if page, sel := c.Page(img), c.Selected(img); page != tc.page || sel != tc.sel {
			t.Errorf("%s: page %q selected %d, want %q %d", tc.file, page, sel, tc.page, tc.sel)
		}
	}
}

func TestScreenConsoleSelectClicksTheStripsMeter(t *testing.T) {
	// Channel 6 is selected; after one click the screen shows 28.
	h, d, _ := realConsoleHub(t, "inputs.png", "inputs-ch28-clear.png")
	if err := h.Do(bg, Command{Name: "select", Priority: Write, Run: func(tn *Turn) error { return tn.Select(28) }}); err != nil {
		t.Fatal(err)
	}
	a := d.Actions()
	// Channel 28: bank 25–32 starts at x 401, fourth strip, centre +6.
	want := screen.Action{Kind: "click", At: image.Pt(452, 540), Hold: vnc.HoldFast}
	if len(a) != 1 || a[0] != want {
		t.Errorf("actions = %+v, want one %+v", a, want)
	}
}

func TestScreenConsoleSelectClicksAgainWhenIgnored(t *testing.T) {
	h, d, _ := realConsoleHub(t, "inputs.png", "inputs-ch28-clear.png")
	d.IgnoreClicks(1)
	if err := h.Do(bg, Command{Name: "select", Priority: Write, Run: func(tn *Turn) error { return tn.Select(28) }}); err != nil {
		t.Fatal(err)
	}
	if n := len(d.Clicks()); n != 2 {
		t.Errorf("%d clicks, want 2: one ignored, one that worked", n)
	}
}

func TestScreenConsoleSelectGivesUpAfterThreeClicks(t *testing.T) {
	h, d, _ := realConsoleHub(t, "inputs.png")
	err := h.Do(bg, Command{Name: "select", Priority: Write, Run: func(tn *Turn) error { return tn.Select(28) }})
	if err == nil || !strings.Contains(err.Error(), "did not respond to 3 clicks") {
		t.Fatalf("err = %v, want a failure after 3 clicks", err)
	}
	if n := len(d.Clicks()); n != 3 {
		t.Errorf("%d clicks, want 3", n)
	}
}

func TestScreenConsoleSelectRefusesAStripThatDoesNotExist(t *testing.T) {
	h, d, _ := realConsoleHub(t, "inputs.png")
	err := h.Do(bg, Command{Name: "select", Priority: Write, Run: func(tn *Turn) error { return tn.Select(57) }})
	if err == nil || len(d.Clicks()) != 0 {
		t.Errorf("err = %v after %d clicks; want an error and no click", err, len(d.Clicks()))
	}
	h2, d2, _ := realConsoleHub(t, "filing-load.png")
	err = h2.Do(bg, Command{Name: "select", Priority: Write, Run: func(tn *Turn) error { return tn.Select(3) }})
	if err == nil || len(d2.Clicks()) != 0 {
		t.Errorf("on the Filing page: err = %v after %d clicks; want an error and no click", err, len(d2.Clicks()))
	}
}

func TestScreenConsoleShowPagePressesThePageKey(t *testing.T) {
	h, d, _ := realConsoleHub(t, "inputs.png", "outputs.png")
	d.AdvanceOnKey(vnc.KeyF2)
	if err := h.Do(bg, Command{Name: "outputs", Priority: Write, Run: func(tn *Turn) error { return tn.ShowPage("outputs") }}); err != nil {
		t.Fatal(err)
	}
	want := screen.Action{Kind: "key", Key: vnc.KeyF2}
	if a := d.Actions(); len(a) != 1 || a[0] != want {
		t.Errorf("actions = %+v, want one %+v and no click", a, want)
	}
	if page := h.State().Status.Page; page != "outputs" {
		t.Errorf("status page = %q, want outputs", page)
	}
}

func TestScreenConsoleShowPageClicksTheTabSlowlyIfTheKeyDoesNothing(t *testing.T) {
	h, d, _ := realConsoleHub(t, "inputs.png", "outputs.png")
	if err := h.Do(bg, Command{Name: "outputs", Priority: Write, Run: func(tn *Turn) error { return tn.ShowPage("outputs") }}); err != nil {
		t.Fatal(err)
	}
	want := []screen.Action{{Kind: "key", Key: vnc.KeyF2}, {Kind: "click", At: image.Pt(197, 28), Hold: vnc.HoldSlow}}
	if a := d.Actions(); len(a) != 2 || a[0] != want[0] || a[1] != want[1] {
		t.Errorf("actions = %+v, want the key once and then %+v", a, want[1])
	}
	if page := h.State().Status.Page; page != "outputs" {
		t.Errorf("status page = %q, want outputs", page)
	}
}
