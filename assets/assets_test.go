package assets

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
