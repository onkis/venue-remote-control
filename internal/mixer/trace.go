package mixer

import (
	"context"
	"sync"
	"time"
)

// Trace times one Set on its way through the mixer, for finding where
// latency comes from. Put one in the context with WithTrace; a mixer
// that supports it fills it in before Set returns.
type Trace struct {
	mu       sync.Mutex
	queued   time.Time
	started  time.Time
	finished time.Time
	last     time.Time
	steps    []TraceStep
}

// TraceStep is one stage of a console write and how long it took.
type TraceStep struct {
	Name string  `json:"name"`
	MS   float64 `json:"ms"`
}

type traceKey struct{}

// WithTrace returns a context carrying a new Trace.
func WithTrace(ctx context.Context) (context.Context, *Trace) {
	t := &Trace{}
	return context.WithValue(ctx, traceKey{}, t), t
}

func traceFrom(ctx context.Context) *Trace {
	t, _ := ctx.Value(traceKey{}).(*Trace)
	return t
}

func (t *Trace) enqueue() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.queued = time.Now()
	t.mu.Unlock()
}

func (t *Trace) start() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.started = time.Now()
	t.last = t.started
	t.mu.Unlock()
}

func (t *Trace) finish() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.finished = time.Now()
	t.mu.Unlock()
}

// step records the time since the previous step (or the start) under name.
func (t *Trace) step(name string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	now := time.Now()
	t.steps = append(t.steps, TraceStep{Name: name, MS: ms(now.Sub(t.last))})
	t.last = now
	t.mu.Unlock()
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// Times reports how long the Set waited in the queue for the console,
// how long it then ran, and the stages of the run. Both are zero if the
// Set never reached the console (superseded, refused, or a mixer that
// does not trace).
func (t *Trace) Times() (queueMS, runMS float64, steps []TraceStep) {
	if t == nil {
		return 0, 0, nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.started.IsZero() || t.queued.IsZero() {
		return 0, 0, nil
	}
	end := t.finished
	if end.IsZero() {
		end = time.Now()
	}
	return ms(t.started.Sub(t.queued)), ms(end.Sub(t.started)), append([]TraceStep(nil), t.steps...)
}
