package screen

import (
	"image"
	"strings"
	"testing"
)

// statusMode is the MODE label in the status bar, the same on every page
// of VENUE 3.1.1.286 (checked across all reference screenshots).
var statusMode = image.Rect(866, 726, 914, 744)

func testProfile(t *testing.T) Profile {
	ref := loadPNG(t, screens+"inputs.png")
	return Profile{
		Version:     "3.1.1.286",
		Size:        image.Pt(1024, 768),
		Fingerprint: []Template{{Name: "status-mode", Img: cropOf(ref, statusMode), Area: statusMode}},
	}
}

func TestProfileAcceptsEveryKnownPage(t *testing.T) {
	p := testProfile(t)
	for _, page := range []string{"inputs", "filing-load", "patchbay", "options", "channel-presets"} {
		if err := p.Check(loadPNG(t, screens+page+".png")); err != nil {
			t.Errorf("%s: %v", page, err)
		}
	}
}

func TestProfileRejectsOtherResolution(t *testing.T) {
	p := testProfile(t)
	err := p.Check(image.NewRGBA(image.Rect(0, 0, 1280, 1024)))
	if err == nil || !strings.Contains(err.Error(), "1280x1024") {
		t.Fatalf("err = %v, want rejection naming 1280x1024", err)
	}
}

func TestProfileRejectsUnfamiliarScreen(t *testing.T) {
	p := testProfile(t)
	err := p.Check(image.NewRGBA(image.Rect(0, 0, 1024, 768)))
	if err == nil || !strings.Contains(err.Error(), "3.1.1.286") {
		t.Fatalf("err = %v, want rejection naming the expected version", err)
	}
}

func TestOpenRefusesMismatchedConsole(t *testing.T) {
	d := NewDryRun(image.NewRGBA(image.Rect(0, 0, 1280, 1024)))
	if _, err := Open(d, testProfile(t)); err == nil {
		t.Fatal("Open accepted a 1280x1024 screen")
	}
}

func TestOpenAcceptsMatchingConsole(t *testing.T) {
	d := NewDryRun(loadPNG(t, screens+"patchbay.png"))
	if _, err := Open(d, testProfile(t)); err != nil {
		t.Fatalf("Open: %v", err)
	}
}
