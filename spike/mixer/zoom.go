package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
)

func load(path string) *image.RGBA {
	f, err := os.Open(path)
	check(err)
	defer f.Close()
	src, err := png.Decode(f)
	check(err)
	im := image.NewRGBA(src.Bounds())
	for y := 0; y < im.Rect.Dy(); y++ {
		for x := 0; x < im.Rect.Dx(); x++ {
			im.Set(x, y, src.At(x, y))
		}
	}
	return im
}

// zoom writes region r of im scaled by k.
func zoom(im *image.RGBA, r image.Rectangle, k int, path string) {
	o := image.NewRGBA(image.Rect(0, 0, r.Dx()*k, r.Dy()*k))
	for y := 0; y < o.Rect.Dy(); y++ {
		for x := 0; x < o.Rect.Dx(); x++ {
			o.Set(x, y, im.At(r.Min.X+x/k, r.Min.Y+y/k))
		}
	}
	f, err := os.Create(path)
	check(err)
	defer f.Close()
	check(png.Encode(f, o))
}

// column prints the pixels of column x from y0 to y1.
func column(im *image.RGBA, x, y0, y1 int) {
	for y := y0; y < y1; y++ {
		c := im.RGBAAt(x, y)
		fmt.Printf("%d:%02x%02x%02x ", y, c.R, c.G, c.B)
	}
	fmt.Println()
}
