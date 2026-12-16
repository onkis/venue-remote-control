package mixer

import (
	"fmt"
	"image"
	"time"

	"github.com/onkis/venue-remote-control/internal/strip"
	"github.com/onkis/venue-remote-control/internal/vnc"
)

// ScreenConsole is the Console for a real VENUE screen. It reads the
// page from the lit tab and the selection from the strip band, and
// changes them by clicking, as measured in spike 20.
//
// Selecting a channel makes the console redraw the whole selected-channel
// panel, about 2 MB of Raw pixels. Measured on the console, the new
// selection marker shows in about 0.2 s when only the band is asked for,
// and about 0.5 s when the whole screen is, because the panel arrives
// first. Select therefore watches the band only. The panel is fetched
// by the next whole-screen refresh.
type ScreenConsole struct {
	Layout strip.Layout
	// Wait is how long to wait for the screen to show a click's effect
	// before clicking again. Zero means 700 ms. Spike 20 saw a selection
	// appear within 300 ms of every click.
	Wait time.Duration
	// Attempts is how many times to click. Zero means 3. Selecting a
	// strip and showing a page are safe to repeat.
	Attempts int
	// NoPageKeys makes ShowPage click the page's tab without trying the
	// page's key first.
	NoPageKeys bool
}

func (c ScreenConsole) Page(img *image.RGBA) string { return c.Layout.Page(img) }

func (c ScreenConsole) Selected(img *image.RGBA) int {
	band, ok := c.Layout.Bands[c.Layout.Page(img)]
	if !ok {
		return 0
	}
	return band.Selected(img)
}

// Select clicks strip n's meter and waits for its highlight.
func (c ScreenConsole) Select(t *Turn, n int) error {
	img := t.Frame()
	if img == nil {
		var err error
		if img, err = t.Refresh(); err != nil {
			return err
		}
	}
	page := c.Layout.Page(img)
	band, ok := c.Layout.Bands[page]
	if !ok {
		return fmt.Errorf("select strip %d: the %q page has no strips", n, page)
	}
	p, ok := band.ClickPoint(n)
	if !ok {
		return fmt.Errorf("select strip %d: the %s page has %d strips", n, page, band.Strips())
	}
	name := fmt.Sprintf("select %s strip %d", page, n)
	return c.clickUntil(t, name, p, vnc.HoldFast, band.Bounds(), func(img *image.RGBA) bool {
		return band.IsSelected(img, n)
	})
}

// ShowPage presses the page's key, or clicks its tab, and waits for the
// tab to light.
func (c ScreenConsole) ShowPage(t *Turn, page string) error {
	p, ok := c.Layout.TabPoint(page)
	if !ok {
		return fmt.Errorf("show page: no tab known for %q", page)
	}
	seen := func(img *image.RGBA) bool { return c.Layout.Page(img) == page }
	// The page's key is faster than its tab: no 150 ms hold, and the
	// pointer stays where it is. It is pressed once only: on the
	// Snapshots page a second press may switch to RECALL SAFE, as the
	// surface's Snapshots switch does. If the page does not show, the
	// tab is clicked instead.
	if key, ok := pageKeys[page]; ok && !c.NoPageKeys {
		if err := t.Screen().Key("page "+page, key); err != nil {
			return err
		}
		wait := c.Wait
		if wait == 0 {
			wait = 700 * time.Millisecond
		}
		for deadline := time.Now().Add(wait); time.Now().Before(deadline); {
			img, err := t.RefreshRect(c.Layout.TabsRect())
			if err != nil {
				return err
			}
			if seen(img) {
				return nil
			}
			if err := t.Context().Err(); err != nil {
				return err
			}
		}
	}
	// Page tabs get the slow click that spike 00 found reliable.
	// Only the tabs are watched: the rest of the new page is about 3 MB
	// and is not needed to know the page changed.
	return c.clickUntil(t, "page "+page, p, vnc.HoldSlow, c.Layout.TabsRect(), seen)
}

// clickUntil clicks p and waits for done, clicking again if the screen
// does not respond: the console sometimes ignores a remote click. While
// waiting it asks for changes to region only; an empty region means the
// whole screen.
func (c ScreenConsole) clickUntil(t *Turn, name string, p image.Point, hold time.Duration, region image.Rectangle, done func(*image.RGBA) bool) error {
	wait, attempts := c.Wait, c.Attempts
	if wait == 0 {
		wait = 700 * time.Millisecond
	}
	if attempts == 0 {
		attempts = 3
	}
	for i := 0; i < attempts; i++ {
		if err := t.Screen().ClickAtWith(name, p, hold); err != nil {
			return err
		}
		for deadline := time.Now().Add(wait); ; {
			img, err := t.RefreshRect(region)
			if err != nil {
				return err
			}
			if done(img) {
				return nil
			}
			if err := t.Context().Err(); err != nil {
				return err
			}
			if time.Now().After(deadline) {
				break
			}
		}
	}
	return fmt.Errorf("%s: the screen did not respond to %d clicks", name, attempts)
}

var _ Console = ScreenConsole{}
