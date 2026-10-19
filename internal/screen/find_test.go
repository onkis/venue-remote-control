package screen

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"testing"
)

const screens = "../../testdata/screens/3.1.1.286/"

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

func cropOf(img *image.RGBA, r image.Rectangle) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(out, out.Bounds(), img, r.Min, draw.Src)
	return out
}

// loadButton is where the LOAD button sits on the Filing > Load page,
// measured by hand from filing-load.png.
var loadButton = image.Rect(330, 676, 604, 710)

func TestFindLocatesTemplateInRealScreen(t *testing.T) {
	filing := loadPNG(t, screens+"filing-load.png")
	tmpl := Template{Name: "filing-load-button", Img: cropOf(filing, loadButton)}

	got, ok := Find(filing, tmpl, 0)
	if !ok {
		t.Fatal("LOAD button not found on the Filing page")
	}
	if got != loadButton {
		t.Errorf("Find = %v, want %v", got, loadButton)
	}
}

func TestFindReportsMissingTemplate(t *testing.T) {
	filing := loadPNG(t, screens+"filing-load.png")
	inputs := loadPNG(t, screens+"inputs.png")
	tmpl := Template{Name: "filing-load-button", Img: cropOf(filing, loadButton)}

	if got, ok := Find(inputs, tmpl, 8); ok {
		t.Errorf("found LOAD button on the Inputs page at %v", got)
	}
}

func TestFindSearchesOnlyInsideArea(t *testing.T) {
	filing := loadPNG(t, screens+"filing-load.png")
	tmpl := Template{Name: "filing-load-button", Img: cropOf(filing, loadButton), Area: image.Rect(0, 0, 1024, 600)}

	if _, ok := Find(filing, tmpl, 0); ok {
		t.Error("found the template outside its search area")
	}
}

func TestFindToleratesSmallColourDifferences(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 40, 30))
	fill(img, img.Bounds(), color.RGBA{10, 10, 10, 255})
	fill(img, image.Rect(12, 7, 20, 12), color.RGBA{200, 100, 50, 255})

	tmplImg := image.NewRGBA(image.Rect(0, 0, 8, 5))
	fill(tmplImg, tmplImg.Bounds(), color.RGBA{203, 97, 50, 255}) // off by 3
	tmpl := Template{Name: "patch", Img: tmplImg}

	if _, ok := Find(img, tmpl, 2); ok {
		t.Error("found with tolerance 2, want not found (difference is 3)")
	}
	got, ok := Find(img, tmpl, 3)
	if !ok || got != image.Rect(12, 7, 20, 12) {
		t.Errorf("Find with tolerance 3 = %v, %v; want (12,7)-(20,12), true", got, ok)
	}
}

func fill(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	draw.Draw(img, r, &image.Uniform{c}, image.Point{}, draw.Src)
}
