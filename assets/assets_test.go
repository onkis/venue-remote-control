package assets

import (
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
