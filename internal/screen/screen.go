package screen

import (
	"context"
	"fmt"
	"image"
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
	Type(s string) error
	Key(k vnc.Key) error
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
	r, last, err := sc.waitFor(ctx, t, timeout)
	var shot image.Image
	if last != nil {
		shot = last
	}
	sc.Log.record("wait_for", t.Name, nil, err, shot)
	return r, err
}

// waitFor is WaitFor without logging. It also returns the last screen
// captured, for the log's failure screenshot.
func (sc *Screen) waitFor(ctx context.Context, t Template, timeout time.Duration) (image.Rectangle, *image.RGBA, error) {
	deadline := time.Now().Add(timeout)
	full := image.Rectangle{Max: sc.s.Size()}
	var img *image.RGBA
	for {
		var err error
		img, err = sc.s.Capture(full)
		if err != nil {
			return image.Rectangle{}, nil, fmt.Errorf("capture while waiting for %s: %w", t.Name, err)
		}
		if r, ok := Find(img, t, sc.Tolerance); ok {
			return r, img, nil
		}
		if time.Now().After(deadline) {
			return image.Rectangle{}, img, fmt.Errorf("%s not on screen within %v", t.Name, timeout)
		}
		select {
		case <-ctx.Done():
			return image.Rectangle{}, img, ctx.Err()
		case <-time.After(pollEvery):
		}
	}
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
