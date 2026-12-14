package mixer

import "sync"

// meterCast sends meter frames to subscribers. A subscriber that is not
// ready misses the frame; it is never disconnected for being slow.
type meterCast struct {
	mu     sync.Mutex
	subs   map[chan MeterFrame]struct{}
	closed bool
}

func newMeterCast() *meterCast { return &meterCast{subs: map[chan MeterFrame]struct{}{}} }

// SubscribeMeters returns a stream of meter frames and a function that
// ends it. The channel is closed when the mixer closes.
func (m *meterCast) SubscribeMeters() (<-chan MeterFrame, func()) {
	ch := make(chan MeterFrame, 4)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		close(ch)
		return ch, func() {}
	}
	m.subs[ch] = struct{}{}
	return ch, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if _, ok := m.subs[ch]; ok {
			delete(m.subs, ch)
			close(ch)
		}
	}
}

func (m *meterCast) publishFrame(f MeterFrame) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for ch := range m.subs {
		select {
		case ch <- f:
		default:
		}
	}
}

func (m *meterCast) closeMeters() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	for ch := range m.subs {
		close(ch)
	}
	m.subs = map[chan MeterFrame]struct{}{}
}
