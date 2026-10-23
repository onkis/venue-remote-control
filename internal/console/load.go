package console

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/draw"
	"time"

	"github.com/mikeball/venue-remote-control/internal/screen"
)

// showLine is the "Show: <folder>\<show> / <load time>" text under the
// INFO panel on Filing > Load. Its time changes on every load.
var showLine = image.Rect(645, 673, 1012, 712)

// LoadShow loads a show file: it opens Filing > Load, selects the folder
// and show, presses LOAD, and waits until the load has finished.
//
// VENUE asks nothing when LOAD is pressed (recorded 2026-10-22): the
// status bar shows STATUS BUSY for a few seconds and the show line's
// load time changes. A load counts as done once the console is not busy
// and either BUSY was seen or the show line changed; either sign alone
// can be missed (a fast load between checks, or two loads in the same
// minute).
func (c *Console) LoadShow(ctx context.Context, folder, show string) error {
	img, err := c.sc.Capture()
	if err != nil {
		return err
	}
	if c.busy(img) {
		return fmt.Errorf("console is busy; not loading %s / %s", folder, show)
	}
	if err := c.OpenFilingLoad(ctx); err != nil {
		return err
	}
	if err := c.SelectFolder(ctx, folder); err != nil {
		return err
	}
	if err := c.SelectShow(ctx, show); err != nil {
		return err
	}

	before, err := c.sc.Capture()
	if err != nil {
		return err
	}
	lineBefore := crop(before, showLine)
	r, err := c.sc.WaitFor(ctx, c.tmpl["load-button"], stepTimeout)
	if err != nil {
		return err
	}
	// Press LOAD again only if the console showed no sign of loading:
	// neither BUSY nor a new load time.
	sawBusy := false
	started := func(img *image.RGBA) bool {
		if c.busy(img) {
			sawBusy = true
			return true
		}
		return !bytes.Equal(crop(img, showLine).Pix, lineBefore.Pix)
	}
	if err := c.sc.ClickAndWait(ctx, "load-button", centre(r), started, 2, c.ClickWait); err != nil {
		return fmt.Errorf("%s / %s did not load: no BUSY status or new load time after pressing LOAD (%w)", folder, show, err)
	}

	deadline := time.Now().Add(c.LoadTimeout)
	for {
		img, err := c.sc.Capture()
		if err != nil {
			return fmt.Errorf("while loading %s / %s: %w", folder, show, err)
		}
		switch {
		case c.busy(img):
			sawBusy = true
		case sawBusy || !bytes.Equal(crop(img, showLine).Pix, lineBefore.Pix):
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s / %s did not load within %v (no BUSY status and no new load time)", folder, show, c.LoadTimeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func (c *Console) busy(img *image.RGBA) bool {
	_, ok := screen.Find(img, c.tmpl["status-busy"], c.sc.Tolerance)
	return ok
}

func crop(img *image.RGBA, r image.Rectangle) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(out, out.Bounds(), img, r.Min, draw.Src)
	return out
}
