package mixer

import (
	"maps"
	"sync"
	"time"
)

// Origin says who last set a control's value.
type Origin string

const (
	// FromConsole marks a value read from the console screen.
	FromConsole Origin = "console"
	// FromClient marks a value a client asked for and the Hub wrote.
	FromClient Origin = "client"
	// FromCache marks a value kept from an earlier run and not yet
	// read from the console in this one.
	FromCache Origin = "cache"
)

// Control is the last known value of one console control.
type Control struct {
	ID string `json:"id"`
	// Value is a float64, a bool or a string.
	Value any       `json:"value"`
	At    time.Time `json:"at"`
	From  Origin    `json:"from"`
	// Approx marks a value read from a coarse source, such as a fader
	// position measured in screen pixels, where one pixel is 0.6 dB or
	// more. The true value can differ by about that much.
	Approx bool `json:"approx,omitempty"`
}

// Status describes the connection and what the console is showing.
type Status struct {
	Connected bool `json:"connected"`
	// Connects counts connections. Values in State older than
	// ConnectedAt were read before the last gap and may be out of date.
	Connects    int       `json:"connects"`
	ConnectedAt time.Time `json:"connected_at"`
	// Page is the console page on screen, or "" if unknown.
	Page string `json:"page"`
	// NamesDone and NamesTotal report a sweep of strip names in
	// progress; both are zero when none is.
	NamesDone  int `json:"names_done,omitempty"`
	NamesTotal int `json:"names_total,omitempty"`
	// Error is the most recent connection or restore problem.
	Error string `json:"error,omitempty"`
}

// Stale reports whether no strips can be read right now, and why: the
// console is unreachable, or it shows a page with no strip band. The
// Inputs and Outputs pages both have one.
func (s Status) Stale() (bool, string) {
	switch {
	case !s.Connected:
		return true, "console not connected"
	case s.Page != PageInputs && s.Page != PageOutputs:
		if s.Page == "" {
			return true, "console page not recognised"
		}
		return true, "console is on the " + s.Page + " page"
	}
	return false, ""
}

// State is the Hub's picture of the console.
type State struct {
	Status   Status             `json:"status"`
	Controls map[string]Control `json:"controls"`
}

// Event is one change to State. Status is set when the status changed;
// Changes lists controls whose value changed.
type Event struct {
	Status  *Status   `json:"status,omitempty"`
	Changes []Control `json:"changes,omitempty"`
}

// subscriberBuffer is how many events a subscriber may fall behind.
const subscriberBuffer = 256

// board holds a State and its subscribers. The Hub and the Demo each
// have one, so both publish changes the same way.
type board struct {
	mu     sync.Mutex
	state  State
	subs   map[chan Event]struct{}
	closed bool
}

func newBoard() *board {
	return &board{state: State{Controls: map[string]Control{}}, subs: map[chan Event]struct{}{}}
}

// State returns a copy of the current state.
func (b *board) State() State {
	b.mu.Lock()
	defer b.mu.Unlock()
	return State{Status: b.state.Status, Controls: maps.Clone(b.state.Controls)}
}

// Subscribe returns a channel of changes and a function that ends the
// subscription. Read State after subscribing to get the starting point.
//
// A subscriber that falls subscriberBuffer events behind is dropped: its
// channel is closed, and it should subscribe again and re-read State.
// The channel is also closed when the mixer closes.
func (b *board) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, subscriberBuffer)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		close(ch)
		return ch, func() {}
	}
	b.subs[ch] = struct{}{}
	return ch, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if _, ok := b.subs[ch]; ok {
			delete(b.subs, ch)
			close(ch)
		}
	}
}

// publish sends ev to every subscriber. The caller holds b.mu.
func (b *board) publish(ev Event) {
	for ch := range b.subs {
		select {
		case ch <- ev:
		default:
			delete(b.subs, ch)
			close(ch)
		}
	}
}

// set records a control's exact value and publishes it if it changed.
func (b *board) set(id string, value any, from Origin) { b.put(id, value, from, false) }

// put records a control's value and publishes it if the value, or
// whether it is approximate, changed, or a cached value was confirmed.
func (b *board) put(id string, value any, from Origin, approx bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	old, ok := b.state.Controls[id]
	c := Control{ID: id, Value: value, At: time.Now(), From: from, Approx: approx}
	b.state.Controls[id] = c
	if !ok || old.Value != value || old.Approx != approx || (old.From == FromCache && from != FromCache) {
		b.publish(Event{Changes: []Control{c}})
	}
}

func (b *board) get(id string) (Control, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	c, ok := b.state.Controls[id]
	return c, ok
}

func (b *board) setStatus(change func(*Status)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	old := b.state.Status
	change(&b.state.Status)
	if b.state.Status != old {
		s := b.state.Status
		b.publish(Event{Status: &s})
	}
}

// closeSubs ends every subscription and refuses new ones.
func (b *board) closeSubs() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	for ch := range b.subs {
		close(ch)
	}
	b.subs = map[chan Event]struct{}{}
}
