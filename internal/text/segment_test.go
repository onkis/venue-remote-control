package text

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"testing"
)

const screens = "../../testdata/screens/3.1.1.286/"

func loadPNG(t *testing.T, name string) *image.RGBA {
	t.Helper()
	f, err := os.Open(screens + name)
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

// Rows of the Filing > Load "Show Folders" list (filing-load.png), 20 px
// apart, starting 2 px inside the row to skip the selected-row border.
func folderRow(i int) image.Rectangle {
	return image.Rect(15, 142+20*i, 272, 162+20*i)
}

func TestSegmentsSplitGreenRowLikeBlackRow(t *testing.T) {
	img := loadPNG(t, "filing-load.png")
	segs := Segments(NewMask(img, folderRow(1))) // "Baseline", selected (green)

	// Glyph widths of "Baseline" on a normal black row (the show list,
	// measured by hand from a fixed-threshold dump): B a s e l i n e.
	// A selected row must split the same way, or touching letters such
	// as "as" merge and fail to match the font.
	want := []int{7, 6, 5, 6, 1, 1, 6, 6}
	if len(segs) != len(want) {
		t.Fatalf("got %d segments, want %d: %v", len(segs), len(want), segs)
	}
	for i, w := range want {
		if segs[i].Width() != w {
			t.Errorf("segment %d width = %d, want %d", i, segs[i].Width(), w)
		}
	}
}

func TestSegmentsOfEmptyRow(t *testing.T) {
	img := loadPNG(t, "filing-load.png")
	if segs := Segments(NewMask(img, folderRow(12))); len(segs) != 0 {
		t.Errorf("empty row has %d segments: %v", len(segs), segs)
	}
}

func TestMaskIgnoresLowContrastRow(t *testing.T) {
	// Background gradient with no text must not become text.
	img := image.NewRGBA(image.Rect(0, 0, 50, 20))
	for x := 0; x < 50; x++ {
		for y := 0; y < 20; y++ {
			img.Pix[img.PixOffset(x, y)+1] = uint8(20 + x/2) // dim green ramp
			img.Pix[img.PixOffset(x, y)+3] = 255
		}
	}
	if segs := Segments(NewMask(img, img.Bounds())); len(segs) != 0 {
		t.Errorf("low-contrast row has %d segments", len(segs))
	}
}
