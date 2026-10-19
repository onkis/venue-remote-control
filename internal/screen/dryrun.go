package screen

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"sync"
	"time"

	"github.com/mikeball/venue-remote-control/internal/vnc"
)

// DryRun is a Session that plays recorded screenshots instead of talking
// to the console. Each click moves to the next screenshot, staying on the
// last one. Clicks and keys are recorded, never sent.
type DryRun struct {
	mu      sync.Mutex
	screens []*image.RGBA
	at      int
	clicks  []image.Point
	typed   []string
}

func NewDryRun(screens ...*image.RGBA) *DryRun { return &DryRun{screens: screens} }

func (d *DryRun) Size() image.Point { return d.screens[0].Bounds().Size() }

func (d *DryRun) Capture(r image.Rectangle) (*image.RGBA, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	src := d.screens[d.at]
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(out, out.Bounds(), src, r.Min, draw.Src)
	return out, nil
}

// WaitChange reports a change only if the current screenshot differs from
// prev in r. Screens never change on their own in a dry run.
func (d *DryRun) WaitChange(r image.Rectangle, prev *image.RGBA, timeout time.Duration) (*image.RGBA, error) {
	cur, _ := d.Capture(r)
	if !bytes.Equal(cur.Pix, prev.Pix) {
		return cur, nil
	}
	return nil, fmt.Errorf("dry run: screen region %v does not change", r)
}

func (d *DryRun) Click(p image.Point) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.clicks = append(d.clicks, p)
	if d.at < len(d.screens)-1 {
		d.at++
	}
	return nil
}

func (d *DryRun) Type(s string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.typed = append(d.typed, s)
	return nil
}

func (d *DryRun) Key(k vnc.Key) error {
	return d.Type(fmt.Sprintf("<key %#x>", uint32(k)))
}

// Clicks returns the clicks that would have been sent.
func (d *DryRun) Clicks() []image.Point {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]image.Point(nil), d.clicks...)
}
