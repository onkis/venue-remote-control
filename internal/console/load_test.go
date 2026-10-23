package console

import (
	"bytes"
	"context"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/mikeball/venue-remote-control/internal/screen"
)

// The load fixtures were recorded on 2026-10-22 while Mike loaded
// Baseline / Baseline 10.18.26: hovering over LOAD (show line "7:36 PM"),
// STATUS BUSY, then done (show line "9:32 PM").

func loadButtonCentre() image.Point { return image.Pt(467, 693) }

func TestLoadShowPressesLoadAndWaitsUntilDone(t *testing.T) {
	after := loadPNG(t, "load-after.png")
	d := screen.NewDryRun(loadPNG(t, "load-before.png"), loadPNG(t, "load-busy.png"), after)
	d.Hold(1, 3)
	if err := newConsole(t, d).LoadShow(context.Background(), "Baseline", "Baseline 10.18.26"); err != nil {
		t.Fatal(err)
	}
	// The busy screen already shows the new load time, so returning on
	// "show line changed" alone would return while still loading.
	if now, _ := d.Capture(image.Rect(0, 0, 1024, 768)); !bytes.Equal(now.Pix, after.Pix) {
		t.Error("LoadShow returned while the console was still busy")
	}
	if got, want := d.Clicks(), []image.Point{loadButtonCentre()}; !equalPoints(got, want) {
		t.Errorf("clicks = %v, want only LOAD at %v", got, want[0])
	}
}

func TestLoadShowSucceedsWhenBusyIsMissed(t *testing.T) {
	// A fast load can finish between two screen checks; the show line's
	// new load time still proves it happened.
	d := screen.NewDryRun(loadPNG(t, "load-before.png"), loadPNG(t, "load-after.png"))
	if err := newConsole(t, d).LoadShow(context.Background(), "Baseline", "Baseline 10.18.26"); err != nil {
		t.Fatal(err)
	}
}

func TestLoadShowFailsWhenNothingHappens(t *testing.T) {
	d := screen.NewDryRun(loadPNG(t, "load-before.png"))
	c := newConsole(t, d)
	c.LoadTimeout = 300 * time.Millisecond
	c.ClickWait = 100 * time.Millisecond
	err := c.LoadShow(context.Background(), "Baseline", "Baseline 10.18.26")
	if err == nil || !strings.Contains(err.Error(), "did not load") {
		t.Fatalf("err = %v, want did not load", err)
	}
}

func TestLoadShowRefusesWhileConsoleIsBusy(t *testing.T) {
	d := screen.NewDryRun(loadPNG(t, "load-busy.png"))
	err := newConsole(t, d).LoadShow(context.Background(), "Baseline", "Baseline 10.18.26")
	if err == nil || !strings.Contains(err.Error(), "busy") {
		t.Fatalf("err = %v, want refusal because the console is busy", err)
	}
	if got := d.Clicks(); len(got) != 0 {
		t.Errorf("clicked %v while the console was busy", got)
	}
}

func TestLoadShowSucceedsWhenLoadTimeDoesNotChange(t *testing.T) {
	// Loading again within the same minute leaves the show line as it
	// was; only BUSY followed by not busy proves the load.
	after := loadPNG(t, "load-after.png")
	d := screen.NewDryRun(after, loadPNG(t, "load-busy.png"), after)
	d.Hold(1, 3)
	c := newConsole(t, d)
	c.LoadTimeout = 2 * time.Second
	if err := c.LoadShow(context.Background(), "Baseline", "Baseline 10.18.26"); err != nil {
		t.Fatal(err)
	}
}

func TestLoadShowPressesAgainWhenFirstPressIsSwallowed(t *testing.T) {
	d := screen.NewDryRun(loadPNG(t, "load-before.png"), loadPNG(t, "load-busy.png"), loadPNG(t, "load-after.png"))
	d.Hold(1, 3)
	d.IgnoreClicks(1)
	c := newConsole(t, d)
	c.ClickWait = 200 * time.Millisecond
	if err := c.LoadShow(context.Background(), "Baseline", "Baseline 10.18.26"); err != nil {
		t.Fatal(err)
	}
	want := []image.Point{loadButtonCentre(), loadButtonCentre()}
	if got := d.Clicks(); !equalPoints(got, want) {
		t.Errorf("clicks = %v, want LOAD twice", got)
	}
}
