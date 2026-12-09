package strip_test

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"testing"

	"github.com/mikeball/venue-remote-control/assets"
	"github.com/mikeball/venue-remote-control/internal/strip"
)

const screens = "../../testdata/screens/3.1.1.286/"

func layout(t testing.TB) strip.Layout {
	t.Helper()
	l, err := assets.Layout("3.1.1.286")
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func loadPNG(t testing.TB, path string) *image.RGBA {
	t.Helper()
	f, err := os.Open(path)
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
