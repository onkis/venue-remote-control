package vnc

import (
	"errors"
	"image"
	"net"
	"sync"
	"testing"
	"time"
)

func TestDragSendsPressStepsAndRelease(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	c := dialFake(t, s)

	if err := c.Drag(image.Pt(10, 10), image.Pt(10, 30), 4, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	want := []pointerEvent{
		{0, image.Pt(10, 10)}, // arrive with the button up
		{1, image.Pt(10, 10)}, // press
		{1, image.Pt(10, 15)},
		{1, image.Pt(10, 20)},
		{1, image.Pt(10, 25)},
		{1, image.Pt(10, 30)},
		{0, image.Pt(10, 30)}, // release
	}
	waitFor(t, func() bool { return len(s.Pointer()) >= len(want) })
	got := s.Pointer()
	if len(got) != len(want) {
		t.Fatalf("got %d pointer events, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("event %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestDragEndsExactlyAtTargetWhenStepsDoNotDivide(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	c := dialFake(t, s)
	if err := c.Drag(image.Pt(0, 0), image.Pt(10, 7), 3, 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return len(s.Pointer()) >= 6 })
	ev := s.Pointer()
	if last := ev[len(ev)-1]; last != (pointerEvent{0, image.Pt(10, 7)}) {
		t.Errorf("last event = %+v, want release at (10,7)", last)
	}
	if lastHeld := ev[len(ev)-2]; lastHeld != (pointerEvent{1, image.Pt(10, 7)}) {
		t.Errorf("last held move = %+v, want (10,7) with the button down", lastHeld)
	}
}

func TestPointerMoveKeepsTheButtonState(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	c := dialFake(t, s)
	c.PointerMove(image.Pt(1, 1))
	c.PointerDown(image.Pt(2, 2))
	c.PointerMove(image.Pt(3, 3))
	c.PointerUp(image.Pt(4, 4))
	c.PointerMove(image.Pt(5, 5))

	want := []byte{0, 1, 1, 0, 0}
	waitFor(t, func() bool { return len(s.Pointer()) >= len(want) })
	for i, ev := range s.Pointer() {
		if ev.Mask != want[i] || ev.At != image.Pt(i+1, i+1) {
			t.Errorf("event %d = %+v, want mask %d at (%d,%d)", i, ev, want[i], i+1, i+1)
		}
	}
}

func TestCtrlHeldClickOrdersKeyAndPointerEvents(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	var mu sync.Mutex
	var order []string
	s.onEvent = func(kind string) {
		mu.Lock()
		order = append(order, kind)
		mu.Unlock()
	}
	c := dialFake(t, s)

	if err := c.KeyDown(KeyCtrl); err != nil {
		t.Fatal(err)
	}
	if err := c.ClickWith(image.Pt(20, 10), time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if err := c.KeyUp(KeyCtrl); err != nil {
		t.Fatal(err)
	}

	waitFor(t, func() bool { return len(s.Keys()) >= 2 })
	if got, want := s.Keys(), []keyEvent{{true, 0xffe3}, {false, 0xffe3}}; got[0] != want[0] || got[1] != want[1] {
		t.Errorf("keys = %+v, want Ctrl down then up", got)
	}
	mu.Lock()
	defer mu.Unlock()
	want := []string{"key", "pointer", "pointer", "pointer", "pointer", "key"}
	if len(order) != len(want) {
		t.Fatalf("event order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("event order = %v, want %v", order, want)
		}
	}
	ev := s.Pointer()
	if ev[2] != (pointerEvent{1, image.Pt(20, 10)}) || ev[3] != (pointerEvent{0, image.Pt(20, 10)}) {
		t.Errorf("click events = %+v, want press and release at (20,10)", ev)
	}
}

func TestClickWithUsesTheGivenHold(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	c := dialFake(t, s)

	start := time.Now()
	if err := c.ClickWith(image.Pt(5, 5), HoldFast); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d < 4*HoldFast || d > 4*HoldFast+200*time.Millisecond {
		t.Errorf("fast click took %v, want about %v", d, 4*HoldFast)
	}
	if c.ClickHold != HoldSlow {
		t.Errorf("default ClickHold = %v, want HoldSlow", c.ClickHold)
	}
}

// failingConn fails every write from the failAt-th on and records each
// message the client tried to send.
type failingConn struct {
	net.Conn
	mu     sync.Mutex
	failAt int
	tried  [][]byte
}

func (f *failingConn) Write(b []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tried = append(f.tried, append([]byte(nil), b...))
	if len(f.tried) >= f.failAt {
		return 0, errors.New("link down")
	}
	return f.Conn.Write(b)
}

func TestDragTriesToReleaseTheButtonWhenAWriteFails(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	c := dialFake(t, s)
	// Writes: 1 arrive, 2 press, 3 first move, 4 second move (fails).
	fc := &failingConn{Conn: c.conn, failAt: 4}
	c.conn = fc

	err := c.Drag(image.Pt(10, 10), image.Pt(10, 30), 4, 0)
	if err == nil {
		t.Fatal("Drag returned no error")
	}
	if c.Err() == nil {
		t.Error("the failed write did not mark the connection broken")
	}
	fc.mu.Lock()
	defer fc.mu.Unlock()
	last := fc.tried[len(fc.tried)-1]
	if len(fc.tried) != 5 || last[0] != 5 || last[1] != 0 {
		t.Fatalf("tried %d writes, last %v; want a fifth write that is a pointer event with no button", len(fc.tried), last)
	}
	// The release is sent where the pointer last was, not at the target.
	if at := image.Pt(int(last[2])<<8|int(last[3]), int(last[4])<<8|int(last[5])); at != image.Pt(10, 20) {
		t.Errorf("release attempted at %v, want (10,20)", at)
	}
}

func TestClickTriesToReleaseWhenTheReleaseWriteFails(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	c := dialFake(t, s)
	fc := &failingConn{Conn: c.conn, failAt: 4} // move, move, press, release (fails)
	c.conn = fc

	if err := c.ClickWith(image.Pt(7, 7), 0); err == nil {
		t.Fatal("ClickWith returned no error")
	}
	fc.mu.Lock()
	defer fc.mu.Unlock()
	if last := fc.tried[len(fc.tried)-1]; len(fc.tried) != 5 || last[1] != 0 {
		t.Fatalf("tried %d writes, last %v; want one more button-up attempt", len(fc.tried), last)
	}
}

func TestArrowAndModifierKeysyms(t *testing.T) {
	for k, want := range map[Key]uint32{KeyLeft: 0xff51, KeyUp: 0xff52, KeyRight: 0xff53, KeyDown: 0xff54, KeyShift: 0xffe1, KeyCtrl: 0xffe3, KeyAlt: 0xffe9} {
		if uint32(k) != want {
			t.Errorf("keysym %#x, want %#x", uint32(k), want)
		}
	}
}
