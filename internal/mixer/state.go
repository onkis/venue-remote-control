package mixer

import (
	"maps"
	"time"
)

// Origin says who last set a control's value.
type Origin string

const (
	// FromConsole marks a value read from the console screen.
	FromConsole Origin = "console"
	// FromClient marks a value a client asked for and the Hub wrote.
	FromClient Origin = "client"
)

// Control is the last known value of one console control.
type Control struct {
	ID string `json:"id"`
	// Value is a float64, a bool or a string.
	Value any       `json:"value"`
	At    time.Time `json:"at"`
	From  Origin    `json:"from"`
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
	// Error is the most recent connection or restore problem.
	Error string `json:"error,omitempty"`
}

// Stale reports whether the input strips cannot be read right now, and
// why: the console is unreachable, or another page is showing.
func (s Status) Stale() (bool, string) {
	switch {
	case !s.Connected:
		return true, "console not connected"
	case s.Page != PageInputs:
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

// State returns a copy of the current state.
func (h *Hub) State() State {
	h.mu.Lock()
	defer h.mu.Unlock()
	return State{Status: h.state.Status, Controls: maps.Clone(h.state.Controls)}
}

// Subscribe returns a channel of changes and a function that ends the
// subscription. Read State after subscribing to get the starting point.
//
// A subscriber that falls subscriberBuffer events behind is dropped: its
// channel is closed, and it should subscribe again and re-read State.
// The channel is also closed when the Hub closes.
func (h *Hub) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, subscriberBuffer)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		close(ch)
		return ch, func() {}
	}
	h.subs[ch] = struct{}{}
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if _, ok := h.subs[ch]; ok {
			delete(h.subs, ch)
			close(ch)
		}
	}
}

// publish sends ev to every subscriber. The caller holds h.mu.
func (h *Hub) publish(ev Event) {
	for ch := range h.subs {
		select {
		case ch <- ev:
		default:
			delete(h.subs, ch)
			close(ch)
		}
	}
}

func (h *Hub) set(id string, value any, from Origin) {
	h.mu.Lock()
	defer h.mu.Unlock()
	old, ok := h.state.Controls[id]
	c := Control{ID: id, Value: value, At: time.Now(), From: from}
	h.state.Controls[id] = c
	if !ok || old.Value != value {
		h.publish(Event{Changes: []Control{c}})
	}
}

func (h *Hub) setStatus(change func(*Status)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	old := h.state.Status
	change(&h.state.Status)
	if h.state.Status != old {
		s := h.state.Status
		h.publish(Event{Status: &s})
	}
}
