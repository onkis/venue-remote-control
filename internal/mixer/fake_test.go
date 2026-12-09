package mixer

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"sync"
	"testing"
	"time"

	"github.com/mikeball/venue-remote-control/internal/vnc"
)

var pages = []string{"", PageInputs, "outputs"}

// fakeSess is a console reduced to two facts: the page and the selected
// strip. Its screen is two pixels that encode them. A click at (n, 0)
// selects strip n; a click at (i, 1) shows pages[i].
type fakeSess struct {
	mu      sync.Mutex
	page    int
	sel     int
	dirty   bool
	clicks  []image.Point
	pollErr error
	blur    bool // the selection cannot be read, as during a change
}

func newFakeSess(page string, sel int) *fakeSess {
	s := &fakeSess{sel: sel, dirty: true}
	for i, p := range pages {
		if p == page {
			s.page = i
		}
	}
	return s
}

func (f *fakeSess) Size() image.Point { return image.Pt(2, 1) }

func (f *fakeSess) Mirror(image.Rectangle) *image.RGBA {
	f.mu.Lock()
	defer f.mu.Unlock()
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.SetRGBA(0, 0, color.RGBA{R: uint8(f.page), A: 255})
	if !f.blur {
		img.SetRGBA(1, 0, color.RGBA{R: uint8(f.sel), A: 255})
	}
	return img
}

func (f *fakeSess) Poll(_ image.Rectangle, wait time.Duration) (bool, error) {
	f.mu.Lock()
	if f.pollErr != nil {
		defer f.mu.Unlock()
		return false, f.pollErr
	}
	if f.dirty {
		f.dirty = false
		f.mu.Unlock()
		return true, nil
	}
	f.mu.Unlock()
	time.Sleep(min(wait, 2*time.Millisecond))
	return false, nil
}

func (f *fakeSess) ClickWith(p image.Point, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clicks = append(f.clicks, p)
	if p.Y == 0 {
		f.sel = p.X
	} else {
		f.page = p.X
	}
	f.dirty = true
	return nil
}

// operator changes the console as a person at the surface would.
func (f *fakeSess) operator(page string, sel int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, p := range pages {
		if p == page {
			f.page = i
		}
	}
	f.sel, f.dirty = sel, true
}

func (f *fakeSess) setBlur(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.blur, f.dirty = on, true
}

func (f *fakeSess) at() (string, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return pages[f.page], f.sel
}

func (f *fakeSess) clickCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.clicks)
}

func (f *fakeSess) Click(p image.Point) error { return f.ClickWith(p, 0) }
func (f *fakeSess) Capture(r image.Rectangle) (*image.RGBA, error) {
	return f.Mirror(r), nil
}
func (f *fakeSess) WaitChange(image.Rectangle, *image.RGBA, time.Duration) (*image.RGBA, error) {
	return nil, errors.New("not used")
}
func (f *fakeSess) PointerDown(image.Point) error                       { return nil }
func (f *fakeSess) PointerMove(image.Point) error                       { return nil }
func (f *fakeSess) PointerUp(image.Point) error                         { return nil }
func (f *fakeSess) Drag(_, _ image.Point, _ int, _ time.Duration) error { return nil }
func (f *fakeSess) Type(string) error                                   { return nil }
func (f *fakeSess) Key(vnc.Key) error                                   { return nil }
func (f *fakeSess) KeyDown(vnc.Key) error                               { return nil }
func (f *fakeSess) KeyUp(vnc.Key) error                                 { return nil }

type fakeConsole struct{}

func (fakeConsole) Page(img *image.RGBA) string  { return pages[img.RGBAAt(0, 0).R] }
func (fakeConsole) Selected(img *image.RGBA) int { return int(img.RGBAAt(1, 0).R) }
func (fakeConsole) Select(t *Turn, n int) error {
	return t.Screen().ClickAtWith(fmt.Sprintf("select %d", n), image.Pt(n, 0), 0)
}
func (fakeConsole) ShowPage(t *Turn, page string) error {
	for i, p := range pages {
		if p == page {
			return t.Screen().ClickAtWith("page "+page, image.Pt(i, 1), 0)
		}
	}
	return errors.New("no such page")
}

type fakeSource struct {
	mu       sync.Mutex
	sess     *fakeSess
	connects int
	err      error
}

func (s *fakeSource) Session(context.Context) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return nil, s.err
	}
	return s.sess, nil
}

func (s *fakeSource) Connects() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.connects
}

func (s *fakeSource) down(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err = err
}

func (s *fakeSource) reconnect(sess *fakeSess) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sess, s.err = sess, nil
	s.connects++
}

const quiet = 40 * time.Millisecond // RestoreAfter in tests

func newHub(t *testing.T, sess *fakeSess, opt Options) (*Hub, *fakeSource) {
	t.Helper()
	src := &fakeSource{sess: sess, connects: 1}
	if opt.PollWait == 0 {
		opt.PollWait = 2 * time.Millisecond
	}
	if opt.RestoreAfter == 0 {
		opt.RestoreAfter = quiet
	}
	h := New(src, fakeConsole{}, opt)
	t.Cleanup(h.Close)
	return h, src
}

// queued reports how many commands are waiting.
func (h *Hub) queued() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.queue[0]) + len(h.queue[1]) + len(h.queue[2])
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// hold blocks the owner goroutine inside a command until the returned
// function is called, so a test can fill the queue behind it.
func hold(t *testing.T, h *Hub) (release func()) {
	t.Helper()
	gate, in := make(chan struct{}), make(chan struct{})
	go h.Do(context.Background(), Command{Name: "hold", Priority: Write, Run: func(*Turn) error {
		close(in)
		<-gate
		return nil
	}})
	<-in
	return func() { close(gate) }
}

// enqueue starts Do in a goroutine and returns once it is queued.
func enqueue(t *testing.T, h *Hub, cmd Command) <-chan error {
	t.Helper()
	before := h.queued()
	done := make(chan error, 1)
	go func() { done <- h.Do(context.Background(), cmd) }()
	if cmd.Key == "" {
		eventually(t, "command to be queued", func() bool { return h.queued() > before })
	} else {
		time.Sleep(10 * time.Millisecond) // a replacement does not grow the queue
	}
	return done
}

// recorder collects the order things ran in.
type recorder struct {
	mu  sync.Mutex
	got []string
}

func (r *recorder) add(s string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.got = append(r.got, s)
}

func (r *recorder) list() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.got...)
}

func (r *recorder) cmd(name string, p Priority) Command {
	return Command{Name: name, Priority: p, Run: func(*Turn) error { r.add(name); return nil }}
}
