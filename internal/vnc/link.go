package vnc

import (
	"context"
	"fmt"
	"net"
	"time"
)

// DefaultBackoff is how long a Link waits before each new attempt after
// a failure: 1 s, 2 s, then 5 s for every later attempt.
var DefaultBackoff = []time.Duration{time.Second, 2 * time.Second, 5 * time.Second}

// DownError is returned by Link.Client while the Link is waiting to try
// again after a failure.
type DownError struct {
	Last  error         // why the last attempt or connection failed
	Retry time.Duration // time until the next attempt
}

func (e *DownError) Error() string {
	return fmt.Sprintf("console connection is down (%v); next attempt in %v", e.Last, e.Retry.Round(100*time.Millisecond))
}

func (e *DownError) Unwrap() error { return e.Last }

// A Link keeps one Client connected to the console, replacing it after
// the connection breaks.
//
// Callers ask for the Client before each piece of work. When an
// operation fails and breaks the connection, that call returns its
// error; the next call to Client dials again, subject to Backoff. Each
// new connection reads the whole screen first, so the mirror is fresh.
//
// Like Client, a Link is not safe for concurrent use.
type Link struct {
	Addr, Password string
	// Dialer is used for each attempt. Nil means a plain net.Dialer.
	Dialer *net.Dialer
	// DialTimeout bounds one attempt, including the first screen read.
	// Zero means 20 s.
	DialTimeout time.Duration
	// Backoff lists the waits after the first, second, ... failure in a
	// row. The last entry repeats. Nil means DefaultBackoff.
	Backoff []time.Duration
	// OnConnect runs on every new connection before it is handed out,
	// the first one included. It is the place to check the console's
	// profile. If it returns an error the connection is closed and the
	// attempt counts as failed.
	OnConnect func(c *Client) error

	c        *Client
	connects int
	dials    int
	fails    int
	next     time.Time
	last     error
}

// Client returns the live Client, dialing if there is none or the last
// one broke. While waiting out a backoff it returns a *DownError without
// dialing.
func (l *Link) Client(ctx context.Context) (*Client, error) {
	if l.c != nil {
		if l.c.Err() == nil {
			return l.c, nil
		}
		l.failed(l.c.Err())
	}
	if wait := time.Until(l.next); wait > 0 {
		return nil, &DownError{Last: l.last, Retry: wait}
	}
	timeout := l.DialTimeout
	if timeout == 0 {
		timeout = 20 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	d := l.Dialer
	if d == nil {
		d = &net.Dialer{}
	}
	l.dials++
	c, err := DialWith(ctx, d, l.Addr, l.Password)
	if err != nil {
		l.failed(fmt.Errorf("connect to %s: %w", l.Addr, err))
		return nil, l.last
	}
	if l.OnConnect != nil {
		if err := l.OnConnect(c); err != nil {
			l.c = c
			l.failed(err)
			return nil, err
		}
	}
	l.c, l.fails, l.last = c, 0, nil
	l.connects++
	return c, nil
}

// failed drops the current Client and schedules the next attempt.
func (l *Link) failed(err error) {
	if l.c != nil {
		l.c.Close()
		l.c = nil
	}
	backoff := l.Backoff
	if backoff == nil {
		backoff = DefaultBackoff
	}
	wait := backoff[min(l.fails, len(backoff)-1)]
	l.fails++
	l.last = err
	l.next = time.Now().Add(wait)
}

// Connects returns how many connections have been established. A change
// between two calls to Client means the console was reconnected and any
// state read from the old connection should be read again.
func (l *Link) Connects() int { return l.connects }

// Dials returns how many connection attempts have been made.
func (l *Link) Dials() int { return l.dials }

// Close closes the current connection, if any. The Link can be used
// again afterwards.
func (l *Link) Close() error {
	if l.c == nil {
		return nil
	}
	err := l.c.Close()
	l.c = nil
	return err
}
