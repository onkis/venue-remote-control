package vnc

import (
	"image"
	"testing"
	"time"
)

// assertIncrementalAfterFirst fails if any connection sent a
// non-incremental request after its first one. UltraVNC answers those
// from a stale cache.
func assertIncrementalAfterFirst(t *testing.T, s *fakeServer) {
	t.Helper()
	time.Sleep(30 * time.Millisecond) // let the server log the last request
	for conn, reqs := range s.Requests() {
		for i, r := range reqs {
			if (i == 0) == r.incremental {
				t.Errorf("connection %d request %d: incremental = %v", conn, i, r.incremental)
			}
		}
	}
}

func TestPollRequestsExactlyTheRegionIncrementally(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	c := dialFake(t, s)
	r := image.Rect(8, 16, 40, 32)

	if _, err := c.Poll(r, 20*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	time.Sleep(30 * time.Millisecond)
	reqs := s.Requests()[0]
	if len(reqs) != 2 {
		t.Fatalf("got %d requests, want the first read and one poll", len(reqs))
	}
	if got := reqs[1]; !got.incremental || got.r != r {
		t.Errorf("poll request = %+v, want incremental %v", got, r)
	}
}

func TestPollReportsNoChangeWhenServerSendsNothing(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	c := dialFake(t, s)

	start := time.Now()
	changed, err := c.Poll(image.Rect(0, 0, 64, 48), 50*time.Millisecond)
	if err != nil || changed {
		t.Fatalf("Poll = %v, %v; want false, nil", changed, err)
	}
	if d := time.Since(start); d > 500*time.Millisecond {
		t.Errorf("Poll took %v, want about the 50 ms wait", d)
	}
	if c.Err() != nil {
		t.Errorf("a quiet poll broke the connection: %v", c.Err())
	}
}

func TestPollAppliesAPartialUpdate(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	c := dialFake(t, s)
	r := image.Rect(0, 24, 64, 48)
	s.Paint(image.Rect(10, 30, 11, 31), red) // inside r
	s.Paint(image.Rect(10, 5, 11, 6), red)   // outside r

	changed, err := c.Poll(r, time.Second)
	if err != nil || !changed {
		t.Fatalf("Poll = %v, %v; want true, nil", changed, err)
	}
	full := c.Mirror(image.Rect(0, 0, 64, 48))
	if got := full.RGBAAt(10, 30); got != red {
		t.Errorf("pixel inside the polled region = %v, want red", got)
	}
	if got := full.RGBAAt(10, 5); got == red {
		t.Errorf("pixel outside the polled region was updated")
	}
	assertIncrementalAfterFirst(t, s)
}

func TestErrIsSetWhenTheServerHangsUpMidUpdate(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	c := dialFake(t, s)
	s.TruncateNextUpdate()
	s.Paint(image.Rect(0, 0, 64, 48), red)

	if _, err := c.Poll(image.Rect(0, 0, 64, 48), time.Second); err == nil {
		t.Fatal("Poll returned no error for a truncated update")
	}
	if c.Err() == nil {
		t.Fatal("Err() is nil after a truncated update")
	}
	// Later calls fail at once instead of touching the dead socket.
	if err := c.Pointer(image.Pt(1, 1), 0); err == nil {
		t.Error("Pointer succeeded on a broken connection")
	}
}
