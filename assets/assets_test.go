package assets

import (
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mikeball/venue-remote-control/internal/screen"
)

func TestProfileAcceptsAllReferenceScreens(t *testing.T) {
	p, err := Profile("3.1.1.286")
	if err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob("../testdata/screens/3.1.1.286/*.png")
	if len(files) == 0 {
		t.Fatal("no reference screenshots found")
	}
	for _, f := range files {
		if err := p.Check(loadPNG(t, f)); err != nil {
			t.Errorf("%s: %v", filepath.Base(f), err)
		}
	}
}

func TestProfileUnknownVersion(t *testing.T) {
	_, err := Profile("9.9.9")
	if err == nil || !strings.Contains(err.Error(), "9.9.9") {
		t.Fatalf("err = %v, want error naming 9.9.9", err)
	}
}

func TestTemplateSearchesWhereItWasCropped(t *testing.T) {
	tmpl, err := Template("3.1.1.286", "status-mode")
	if err != nil {
		t.Fatal(err)
	}
	if want := image.Rect(866, 726, 914, 744); tmpl.Area != want {
		t.Errorf("Area = %v, want %v", tmpl.Area, want)
	}
	if got := tmpl.Img.Bounds().Size(); got != image.Pt(48, 18) {
		t.Errorf("template size = %v, want 48x18", got)
	}
}

func loadPNG(t *testing.T, path string) *image.RGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	out := image.NewRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out
}

func TestFontReadsReferenceLists(t *testing.T) {
	f, err := Font("3.1.1.286")
	if err != nil {
		t.Fatal(err)
	}
	filing := loadPNG(t, "../testdata/screens/3.1.1.286/filing-load.png")
	presets := loadPNG(t, "../testdata/screens/3.1.1.286/channel-presets.png")
	tests := []struct {
		name string
		img  *image.RGBA
		area image.Rectangle
		want []string
	}{
		{"show folders", filing, image.Rect(15, 142, 272, 620),
			[]string{"Andy Ortiz Setup", "Baseline", "Demo Shows", "Nate Stuff", "Services", "Stephen Stay Out", "Stephen's Mixes", "You can come in and do whatever"}},
		{"shows", filing, image.Rect(330, 142, 587, 620),
			[]string{"Baseline 10.16.26", "Baseline 10.18.26", "Baseline 6.5.25", "Baseline 6.8.25", "Member Meeting"}},
		{"channel presets", presets, image.Rect(26, 176, 250, 376),
			[]string{"Acoustic", "Acoustic_1", "Bass", "E Guitar", "Godwin", "HandHeld", "josh", "Justin", "Justin_1", "Kick test"}},
	}
	for _, tt := range tests {
		got := f.ReadRows(tt.img, tt.area, 20)
		if strings.Join(got, "|") != strings.Join(tt.want, "|") {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestTemplatesAppearOnlyWhereExpected(t *testing.T) {
	tests := []struct {
		template string
		present  []string
		absent   []string
	}{
		{"tab-filing-inactive", []string{"inputs", "patchbay", "options", "channel-presets"}, []string{"filing-load", "filing-save"}},
		{"subtab-load-active", []string{"filing-load"}, []string{"filing-save", "inputs", "patchbay"}},
		{"subtab-load-inactive", []string{"filing-save"}, []string{"filing-load", "inputs", "patchbay"}},
		{"load-button", []string{"filing-load"}, []string{"filing-save", "inputs", "patchbay", "options"}},
		{"status-busy", []string{"load-busy"}, []string{"load-before", "load-after", "filing-load", "inputs"}},
	}
	for _, tt := range tests {
		tmpl, err := Template("3.1.1.286", tt.template)
		if err != nil {
			t.Fatal(err)
		}
		for _, page := range tt.present {
			if _, ok := screen.Find(loadPNG(t, "../testdata/screens/3.1.1.286/"+page+".png"), tmpl, 4); !ok {
				t.Errorf("%s not found on %s", tt.template, page)
			}
		}
		for _, page := range tt.absent {
			if r, ok := screen.Find(loadPNG(t, "../testdata/screens/3.1.1.286/"+page+".png"), tmpl, 4); ok {
				t.Errorf("%s wrongly found on %s at %v", tt.template, page, r)
			}
		}
	}
}

func TestFontReadsEveryFolderShowList(t *testing.T) {
	f, err := Font("3.1.1.286")
	if err != nil {
		t.Fatal(err)
	}
	// Show lists of each folder, captured 2026-10-22, read by eye.
	folders := map[int][]string{
		1: {"1.31.17 Andy matrix", "1.31.17 Andy1", "1.31.17 delayed, eqd Andy", "2.5.17 last save", "Andy Matrix EQ'd", "last", "post tune", "saturday", "Sunday"},
		2: {"48 Channel FOH LCR", "48 Channel FOH LR+Mono", "48 Channel Monitors", "96 Channel FOH LCR", "96 Channel FOH LR+Mono", "96 Channel Monitors", "Basic System with Plug-Ins", "Clear Console with Plug-Ins", "SC48 Console with Plug-Ins", "SC48 FOH & Monitors", "Tap Tempo Examples", "VCA Spill Example"},
		3: {"Drum mix with new cage (bad..)", "Nate Drum mix with In-ear", "Nate Drums", "nov 29", "Untitled 1"},
		4: {"11-23-25", "oct 5th", "Sun 2-1-26 AB", "Sunday 11-16-25", "Sunday 9-25-25"},
		5: {"9.8.24", "Sun 18"},
		6: {"I told you not to open Hinders", "Mark's Last Sunday", "Stephen 06.14.26", "Stephen 07.26.26", "Stephen 08.23.26", "Stephen 09.20.26"},
		7: {"08.2.26 sunday", "Austen 10.11.26-don't reuse", "Austen 5-10", "Austen 8.9.26", "Austen 9.6.26", "Sup bro- from Austen 3-29"},
	}
	for n, want := range folders {
		img := loadPNG(t, fmt.Sprintf("../testdata/screens/3.1.1.286/folder-%d.png", n))
		got := f.ReadRows(img, image.Rect(330, 142, 587, 622), 20)
		if len(got) != len(want) {
			t.Errorf("folder-%d: read %d rows %q, want %d", n, len(got), got, len(want))
			continue
		}
		for i := range want {
			if !f.Equal(got[i], want[i]) {
				t.Errorf("folder-%d row %d: read %q, want %q", n, i, got[i], want[i])
			}
		}
	}
}
