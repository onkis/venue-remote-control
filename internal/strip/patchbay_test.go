package strip_test

import (
	"math"
	"testing"

	"github.com/onkis/venue-remote-control/assets"
	"github.com/onkis/venue-remote-control/internal/strip"
)

// Spec 51: the Patchbay page's channel strip, on each of its tabs.
func TestPatchbayReadsTheStrip(t *testing.T) {
	layout, font := layout(t), fieldFont(t)
	names, err := assets.NameFont("3.1.1.286")
	if err != nil {
		t.Fatal(err)
	}
	pb := layout.Patchbay
	for _, c := range []struct {
		file  string
		name  string
		level float64
	}{
		{"base", "Ch 25", 6}, {"min", "Ch 25", math.Inf(-1)}, {"max", "Ch 25", 12}, {"neg", "Ch 25", -10},
		{"directs", "Ch 25", -10}, {"outputs", "Ch 25", -10}, {"st", "Ipod", 4.3},
	} {
		img := loadPNG(t, screens+"patchbay/"+c.file+".png")
		if got := layout.Page(img); got != "patchbay" {
			t.Errorf("%s: page %q", c.file, got)
		}
		if n := pb.ReadLevel(img, font); !n.OK || n.Value != c.level {
			t.Errorf("%s: level %v (read %v), want %v", c.file, n.Value, n.OK, c.level)
		}
		if got := names.ReadRow(img, pb.NameRect()); got != c.name {
			t.Errorf("%s: name %q, want %q", c.file, got, c.name)
		}
		if strip.FieldOpen(img, pb.LevelRect()) {
			t.Errorf("%s: the level field reads as open", c.file)
		}
	}
	open := loadPNG(t, screens+"patchbay/field-open.png")
	if !strip.FieldOpen(open, pb.LevelRect()) {
		t.Error("field-open: the level field does not read as open")
	}
	if n := pb.ReadLevel(open, font); n.OK {
		t.Errorf("field-open: an open field read as %v", n.Value)
	}
}
