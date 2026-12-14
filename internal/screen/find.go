// Package screen finds UI elements on the console screen and acts on them.
package screen

import "image"

// Template is a picture of a UI element, cropped from a reference
// screenshot of a known VENUE version and resolution.
type Template struct {
	Name string
	Img  *image.RGBA
	// Area limits the search to part of the screen. Empty means anywhere.
	Area image.Rectangle
}

// Find returns where t appears in img: the first position, scanning top
// to bottom and left to right, where every pixel channel is within
// tolerance of the template. The screen is a fixed-resolution UI, so no
// scaling or rotation is needed.
func Find(img *image.RGBA, t Template, tolerance uint8) (image.Rectangle, bool) {
	area := img.Bounds()
	if !t.Area.Empty() {
		area = area.Intersect(t.Area)
	}
	tw, th := t.Img.Bounds().Dx(), t.Img.Bounds().Dy()
	for y := area.Min.Y; y+th <= area.Max.Y; y++ {
		for x := area.Min.X; x+tw <= area.Max.X; x++ {
			if matchAt(img, t.Img, x, y, tolerance) {
				return image.Rect(x, y, x+tw, y+th), true
			}
		}
	}
	return image.Rectangle{}, false
}

func matchAt(img, tmpl *image.RGBA, x, y int, tolerance uint8) bool {
	tw, th := tmpl.Bounds().Dx(), tmpl.Bounds().Dy()
	for ty := 0; ty < th; ty++ {
		row := img.Pix[img.PixOffset(x, y+ty):]
		trow := tmpl.Pix[tmpl.PixOffset(tmpl.Bounds().Min.X, tmpl.Bounds().Min.Y+ty):]
		for i := 0; i < tw*4; i++ {
			if i%4 == 3 {
				continue // alpha
			}
			d := int(row[i]) - int(trow[i])
			if d < -int(tolerance) || d > int(tolerance) {
				return false
			}
		}
	}
	return true
}
