package screen

import (
	"context"
	"fmt"
	"image"
	"strings"
	"time"

	"github.com/mikeball/venue-remote-control/internal/vnc"
)

// Session is a live connection to the console screen. *vnc.Client
// implements it, and so does the dry-run session.
type Session interface {
	Size() image.Point
	Capture(r image.Rectangle) (*image.RGBA, error)
	WaitChange(r image.Rectangle, prev *image.RGBA, timeout time.Duration) (*image.RGBA, error)
	Click(p image.Point) error
	// ClickWith is Click with a chosen hold per pointer state.
	ClickWith(p image.Point, hold time.Duration) error
	PointerDown(p image.Point) error
	PointerMove(p image.Point) error
	PointerUp(p image.Point) error
	// Drag presses at from, moves to to in steps steps and releases.
	Drag(from, to image.Point, steps int, hold time.Duration) error
	Type(s string) error
	Key(k vnc.Key) error
	KeyDown(k vnc.Key) error
	KeyUp(k vnc.Key) error
}

var _ Session = (*vnc.Client)(nil)

// pollEvery is the pause between screen checks while waiting.
const pollEvery = 50 * time.Millisecond

// Screen finds templates on a Session and clicks them.
type Screen struct {
	s Session
	// Tolerance is the per-channel colour difference Find accepts.
	Tolerance uint8
	// Log records every action. Nil means no log.
	Log *ActionLog
}

func New(s Session) *Screen { return &Screen{s: s, Tolerance: 4} }

// WaitFor waits until t is on screen and returns where it is.
func (sc *Screen) WaitFor(ctx context.Context, t Template, timeout time.Duration) (image.Rectangle, error) {
	_, r, err := sc.WaitForAny(ctx, []Template{t}, timeout)
	return r, err
}

// WaitForAny waits until one of ts is on screen and returns its index
// and where it is. Earlier templates win when several are visible.
func (sc *Screen) WaitForAny(ctx context.Context, ts []Template, timeout time.Duration) (int, image.Rectangle, error) {
	names := make([]string, len(ts))
	for i, t := range ts {
		names[i] = t.Name
	}
	label := strings.Join(names, " or ")
	i, r, last, err := sc.waitForAny(ctx, ts, label, timeout)
	var shot image.Image
	if last != nil {
		shot = last
	}
	sc.Log.record("wait_for", label, nil, err, shot)
	return i, r, err
}

// waitForAny is WaitForAny without logging. It also returns the last
// screen captured, for the log's failure screenshot.
func (sc *Screen) waitForAny(ctx context.Context, ts []Template, label string, timeout time.Duration) (int, image.Rectangle, *image.RGBA, error) {
	deadline := time.Now().Add(timeout)
	for {
		img, err := sc.Capture()
		if err != nil {
			return -1, image.Rectangle{}, nil, fmt.Errorf("capture while waiting for %s: %w", label, err)
		}
		for i, t := range ts {
			if r, ok := Find(img, t, sc.Tolerance); ok {
				return i, r, img, nil
			}
		}
		if time.Now().After(deadline) {
			return -1, image.Rectangle{}, img, fmt.Errorf("%s not on screen within %v", label, timeout)
		}
		select {
		case <-ctx.Done():
			return -1, image.Rectangle{}, img, ctx.Err()
		case <-time.After(pollEvery):
		}
	}
}

// Capture returns the whole current screen.
func (sc *Screen) Capture() (*image.RGBA, error) {
	return sc.s.Capture(image.Rectangle{Max: sc.s.Size()})
}

// ClickAt clicks point p, logged under name. Use it for things found by
// reading the screen, such as list rows, rather than by template.
func (sc *Screen) ClickAt(name string, p image.Point) error {
	err := sc.s.Click(p)
	sc.Log.record("click", name, &p, err, nil)
	return err
}

// ClickAtWith is ClickAt with a chosen hold per pointer state, such as
// vnc.HoldFast for the channel band.
func (sc *Screen) ClickAtWith(name string, p image.Point, hold time.Duration) error {
	err := sc.s.ClickWith(p, hold)
	sc.Log.record("click", name, &p, err, nil)
	return err
}

// Drag drags from one point to another, logged under name as one entry.
func (sc *Screen) Drag(name string, from, to image.Point, steps int, hold time.Duration) error {
	err := sc.s.Drag(from, to, steps, hold)
	sc.Log.recordDrag(name, from, to, steps, err)
	return err
}

// Type types text, logged under name. The text itself is in the log.
func (sc *Screen) Type(name, text string) error {
	err := sc.s.Type(text)
	sc.Log.record("type", name+": "+text, nil, err, nil)
	return err
}

// Key presses and releases key k, logged under name.
func (sc *Screen) Key(name string, k vnc.Key) error {
	err := sc.s.Key(k)
	sc.Log.record("key", name, nil, err, nil)
	return err
}

// WithKey runs fn with key k held down, and releases it afterwards even
// if fn fails. Use it for modified clicks such as Ctrl-click.
func (sc *Screen) WithKey(k vnc.Key, fn func() error) error {
	if err := sc.s.KeyDown(k); err != nil {
		return err
	}
	err := fn()
	if uerr := sc.s.KeyUp(k); err == nil {
		err = uerr
	}
	return err
}

// ClickOn clicks the centre of target, then waits until expect is on
// screen. It does not click if target is not on screen.
func (sc *Screen) ClickOn(ctx context.Context, target, expect Template, timeout time.Duration) error {
	r, err := sc.WaitFor(ctx, target, timeout)
	if err != nil {
		return err
	}
	centre := image.Pt((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2)
	err = sc.s.Click(centre)
	sc.Log.record("click", target.Name, &centre, err, nil)
	if err != nil {
		return fmt.Errorf("click %s: %w", target.Name, err)
	}
	if _, err := sc.WaitFor(ctx, expect, timeout); err != nil {
		return fmt.Errorf("after clicking %s: %w", target.Name, err)
	}
	return nil
}

// ClickAndWait clicks p until done reports the screen has responded,
// waiting up to wait after each click, for at most attempts clicks. The
// console occasionally swallows a remote click (for example while someone
// touches a fader), so only use it for clicks that are safe to repeat.
func (sc *Screen) ClickAndWait(ctx context.Context, name string, p image.Point, done func(*image.RGBA) bool, attempts int, wait time.Duration) error {
	for attempt := 1; attempt <= attempts; attempt++ {
		if err := sc.ClickAt(name, p); err != nil {
			return err
		}
		deadline := time.Now().Add(wait)
		for {
			img, err := sc.Capture()
			if err != nil {
				return err
			}
			if done(img) {
				return nil
			}
			if time.Now().After(deadline) {
				break
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(pollEvery):
			}
		}
	}
	return fmt.Errorf("screen did not respond to %d clicks on %s", attempts, name)
}
