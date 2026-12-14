package vnc

import (
	"context"
	"image"
	"image/color"
	"strings"
	"testing"
	"time"
)

var red = color.RGBA{255, 0, 0, 255}

func dialFake(t *testing.T, s *fakeServer) *Client {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	c, err := Dial(ctx, s.Addr(), "hunter2")
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestDialReportsScreenSize(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	c := dialFake(t, s)
	if got, want := c.Size(), image.Pt(64, 48); got != want {
		t.Errorf("Size() = %v, want %v", got, want)
	}
}

func TestDialRejectsWrongPassword(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	_, err := Dial(context.Background(), s.Addr(), "wrong")
	if err == nil || !strings.Contains(err.Error(), "authentication failed") {
		t.Fatalf("Dial with wrong password: err = %v, want authentication failed", err)
	}
}

func TestDialUsesSharedMode(t *testing.T) {
	// A person using another viewer must not be disconnected.
	s := newFakeServer(t, 64, 48)
	dialFake(t, s)
	if got := s.Shared(); len(got) != 1 || got[0] != 1 {
		t.Errorf("shared flags = %v, want [1]", got)
	}
}

func TestCaptureReturnsScreenPixels(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	s.Paint(image.Rect(10, 5, 11, 6), red)
	s.cache = cloneRGBA(s.live) // as if painted before we connected
	c := dialFake(t, s)

	img, err := c.Capture(image.Rect(8, 4, 16, 8))
	if err != nil {
		t.Fatal(err)
	}
	if got := img.RGBAAt(2, 1); got != red {
		t.Errorf("pixel at (10,5) = %v, want red", got)
	}
	if got := img.RGBAAt(0, 0); got == red {
		t.Errorf("pixel at (8,4) is red, want background")
	}
}

func TestCaptureSeesChangesAfterConnect(t *testing.T) {
	// UltraVNC answers non-incremental requests from a stale cache, so a
	// capture taken after the screen changed must still show the change.
	s := newFakeServer(t, 64, 48)
	c := dialFake(t, s)
	s.Paint(image.Rect(0, 0, 64, 48), red)

	img, err := c.Capture(image.Rect(0, 0, 64, 48))
	if err != nil {
		t.Fatal(err)
	}
	if got := img.RGBAAt(30, 30); got != red {
		t.Errorf("pixel after change = %v, want red", got)
	}
}

func TestClickPressesAndReleasesAtPoint(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	c := dialFake(t, s)
	if err := c.Click(image.Pt(20, 10)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return len(s.Pointer()) >= 2 })
	ev := s.Pointer()
	press, release := ev[len(ev)-2], ev[len(ev)-1]
	if press != (pointerEvent{Mask: 1, At: image.Pt(20, 10)}) {
		t.Errorf("press = %+v, want left button down at (20,10)", press)
	}
	if release != (pointerEvent{Mask: 0, At: image.Pt(20, 10)}) {
		t.Errorf("release = %+v, want button up at (20,10)", release)
	}
}

func TestWaitChangeReturnsChangedRegion(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	s.onClick = func(p image.Point, live *image.RGBA) { fill(live, image.Rect(0, 0, 64, 8), red) }
	c := dialFake(t, s)
	strip := image.Rect(0, 0, 64, 8)
	before, err := c.Capture(strip)
	if err != nil {
		t.Fatal(err)
	}

	if err := c.Click(image.Pt(5, 5)); err != nil {
		t.Fatal(err)
	}
	after, err := c.WaitChange(strip, before, 2*time.Second)
	if err != nil {
		t.Fatalf("WaitChange: %v", err)
	}
	if got := after.RGBAAt(5, 5); got != red {
		t.Errorf("changed pixel = %v, want red", got)
	}
}

func TestWaitChangeTimesOutWhenNothingChanges(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	c := dialFake(t, s)
	strip := image.Rect(0, 0, 64, 8)
	before, err := c.Capture(strip)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, err = c.WaitChange(strip, before, 300*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "did not change") {
		t.Fatalf("err = %v, want did not change", err)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("WaitChange took %v, want about 300ms", d)
	}
}

func TestWaitChangeIgnoresChangesOutsideRegion(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	c := dialFake(t, s)
	strip := image.Rect(0, 0, 64, 8)
	before, err := c.Capture(strip)
	if err != nil {
		t.Fatal(err)
	}
	s.Paint(image.Rect(0, 40, 64, 48), red) // meters moving elsewhere
	if _, err := c.WaitChange(strip, before, 300*time.Millisecond); err == nil {
		t.Fatal("WaitChange returned a change outside the region")
	}
}

func TestTypeSendsKeysymsDownThenUp(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	c := dialFake(t, s)
	if err := c.Type("Ab"); err != nil {
		t.Fatal(err)
	}
	if err := c.Key(KeyEnter); err != nil {
		t.Fatal(err)
	}
	want := []keyEvent{{true, 0x41}, {false, 0x41}, {true, 0x62}, {false, 0x62}, {true, 0xff0d}, {false, 0xff0d}}
	waitFor(t, func() bool { return len(s.Keys()) >= len(want) })
	got := s.Keys()
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("key event %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met within 2s")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
