package vnc

import (
	"context"
	"errors"
	"image"
	"testing"
	"time"
)

func newLink(s *fakeServer) *Link {
	return &Link{Addr: s.Addr(), Password: "hunter2", DialTimeout: 2 * time.Second, Backoff: []time.Duration{40 * time.Millisecond}}
}

func mustClient(t *testing.T, l *Link) *Client {
	t.Helper()
	c, err := l.Client(context.Background())
	if err != nil {
		t.Fatalf("Client: %v", err)
	}
	return c
}

func TestLinkReusesAHealthyConnection(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	l := newLink(s)
	defer l.Close()

	a, b := mustClient(t, l), mustClient(t, l)
	if a != b || l.Connects() != 1 || l.Dials() != 1 {
		t.Errorf("same client %v, connects %d, dials %d; want true, 1, 1", a == b, l.Connects(), l.Dials())
	}
}

func TestLinkReconnectsAfterAMidReadHangUp(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	l := newLink(s)
	defer l.Close()
	full := image.Rect(0, 0, 64, 48)

	c := mustClient(t, l)
	s.TruncateNextUpdate()
	s.Paint(image.Rect(0, 0, 32, 48), red)
	if _, err := c.Poll(full, time.Second); err == nil {
		t.Fatal("the failed call returned no error")
	}
	// The screen changes again while we are away.
	green := red
	green.R, green.G = 0, 255
	s.Paint(image.Rect(32, 0, 64, 48), green)

	// The next call is inside the backoff: no dial yet.
	var down *DownError
	if _, err := l.Client(context.Background()); !errors.As(err, &down) {
		t.Fatalf("Client during backoff: err = %v, want *DownError", err)
	}
	if l.Dials() != 1 {
		t.Fatalf("dialed during backoff: %d dials", l.Dials())
	}

	time.Sleep(60 * time.Millisecond)
	c2 := mustClient(t, l)
	if c2 == c || l.Connects() != 2 {
		t.Fatalf("no new connection: same client %v, connects %d", c2 == c, l.Connects())
	}
	got := c2.Mirror(full)
	if got.RGBAAt(5, 5) != red || got.RGBAAt(40, 5) != green {
		t.Errorf("mirror after reconnect = %v, %v; want the server's screen (red, green)", got.RGBAAt(5, 5), got.RGBAAt(40, 5))
	}
	if _, err := c2.Poll(full, 20*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	assertIncrementalAfterFirst(t, s)
}

func TestLinkBacksOffBetweenFailedAttempts(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	l := newLink(s)
	l.Password = "wrong"
	l.Backoff = []time.Duration{30 * time.Millisecond, 200 * time.Millisecond}
	defer l.Close()
	ctx := context.Background()

	if _, err := l.Client(ctx); err == nil {
		t.Fatal("wrong password connected")
	}
	var down *DownError
	if _, err := l.Client(ctx); !errors.As(err, &down) || l.Dials() != 1 {
		t.Fatalf("second call: err = %v, dials = %d; want *DownError and 1 dial", err, l.Dials())
	}
	time.Sleep(40 * time.Millisecond)
	if _, err := l.Client(ctx); err == nil || l.Dials() != 2 {
		t.Fatalf("after first backoff: err = %v, dials = %d; want a failed second dial", err, l.Dials())
	}
	// The second wait is the longer one.
	time.Sleep(40 * time.Millisecond)
	if _, err := l.Client(ctx); !errors.As(err, &down) || l.Dials() != 2 {
		t.Fatalf("inside second backoff: err = %v, dials = %d; want *DownError and 2 dials", err, l.Dials())
	}

	l.Password = "hunter2"
	time.Sleep(200 * time.Millisecond)
	mustClient(t, l)
	if l.Connects() != 1 {
		t.Errorf("connects = %d, want 1", l.Connects())
	}
	// Success resets the backoff to its first step.
	s.DropConnections()
	c := mustClient(t, l)
	for i := 0; i < 50 && c.Err() == nil; i++ {
		c.Poll(image.Rect(0, 0, 64, 48), 10*time.Millisecond)
	}
	if c.Err() == nil {
		t.Fatal("dropped connection was not noticed")
	}
	if _, err := l.Client(ctx); !errors.As(err, &down) || down.Retry > 30*time.Millisecond {
		t.Errorf("after a success the wait should restart at 30 ms: err = %v", err)
	}
}

func TestLinkOnConnectRunsOnEveryConnectionAndCanRefuse(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	l := newLink(s)
	defer l.Close()
	calls := 0
	refuse := errors.New("wrong console")
	l.OnConnect = func(c *Client) error {
		calls++
		if calls == 1 {
			return refuse
		}
		return nil
	}

	if _, err := l.Client(context.Background()); !errors.Is(err, refuse) {
		t.Fatalf("err = %v, want the OnConnect error", err)
	}
	if l.Connects() != 0 {
		t.Errorf("a refused connection was counted")
	}
	time.Sleep(60 * time.Millisecond)
	mustClient(t, l)
	if calls != 2 || l.Connects() != 1 {
		t.Errorf("calls = %d, connects = %d; want 2, 1", calls, l.Connects())
	}
}
