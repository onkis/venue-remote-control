// Package mixer owns the console connection for the life of the server.
//
// A Hub runs one goroutine, the owner, which is the only code that
// touches the VNC session. Everything else asks the Hub: commands are
// queued with Do, state is read with State and Subscribe. Nothing else
// may use the session, because the console has one pointer and the VNC
// client is not safe for concurrent use.
package mixer

import (
	"context"
	"errors"
	"fmt"
	"image"
	"sync"
	"time"

	"github.com/onkis/venue-remote-control/internal/screen"
	"github.com/onkis/venue-remote-control/internal/text"
)

// Session is what the Hub needs from a console connection. *vnc.Client
// and *screen.DryRun implement it.
type Session interface {
	screen.Session
	// Poll asks for changes to region r and applies any that start
	// within wait. It reports whether an update arrived.
	Poll(r image.Rectangle, wait time.Duration) (bool, error)
	// Mirror returns region r of the last known screen.
	Mirror(r image.Rectangle) *image.RGBA
}

// Source hands the Hub its Session and replaces it when it breaks.
// LinkSource adapts a *vnc.Link.
type Source interface {
	// Session returns the live session, connecting if needed. While the
	// console is unreachable it returns an error without blocking long.
	Session(ctx context.Context) (Session, error)
	// Connects counts the connections made so far. A change means the
	// session returned by Session is a new one.
	Connects() int
}

// Console knows how to read and change what the console screen is
// showing. The Hub uses it to look after the operator's selection.
// Its methods are only ever called on the owner goroutine.
type Console interface {
	// Page names the page shown in img, such as PageInputs. It returns
	// "" for a screen it does not recognise.
	Page(img *image.RGBA) string
	// Selected returns the selected strip on the page shown in img,
	// counted from 1. It returns 0 when it cannot tell: no strip is
	// marked, or the screen is part-way through a change.
	Selected(img *image.RGBA) int
	// Select selects strip n on the current page and returns once the
	// screen shows it.
	Select(t *Turn, n int) error
	// ShowPage switches to page and returns once the screen shows it.
	ShowPage(t *Turn, page string) error
}

// lookWait is how long a look at the screen waits for news. The
// background poll keeps the mirror within PollWait of the console, so
// this only needs to catch an update already on its way.
const lookWait = 20 * time.Millisecond

// PageInputs is the page whose bottom band shows the input strips.
const PageInputs = "inputs"

// PageOutputs is the page whose bottom band shows the output strips.
const PageOutputs = "outputs"

// Priority orders the queue. Lower values run first.
type Priority int

const (
	// Write is for changes to the console asked for by a person.
	Write Priority = iota
	// Read is for reads someone is waiting on.
	Read
	// Background is for long jobs such as sweeps. They must call
	// Turn.Yield between steps.
	Background
)

// Command is one piece of work for the owner goroutine.
type Command struct {
	// Name appears in the action log and in errors.
	Name     string
	Priority Priority
	// Key, if not empty, makes the command replace an earlier command
	// with the same Key that has not started yet. Use it for a stream
	// of values for one control, such as a fader being dragged.
	Key string
	// Run does the work. It runs on the owner goroutine and may use
	// the Turn until it returns.
	Run func(t *Turn) error
}

var (
	// ErrSuperseded is returned by Do when a newer command with the
	// same Key replaced this one before it started.
	ErrSuperseded = errors.New("superseded by a newer command")
	// ErrClosed is returned by Do after Close.
	ErrClosed = errors.New("mixer hub is closed")
)

// Options tune a Hub. The zero value works.
type Options struct {
	// Log receives one entry per Write command, plus the clicks, drags
	// and typing made through Turn.Screen. Nil means no log.
	Log *screen.ActionLog
	// PollWait is how long one background poll waits for the screen to
	// change. It is also the longest a new command waits for the owner
	// to notice it. Zero means 50 ms.
	PollWait time.Duration
	// RestoreAfter is how long the queue must be quiet before the Hub
	// puts the operator's page and selection back. Zero means 2 s.
	RestoreAfter time.Duration
	// OnFrame is called on the owner goroutine with each new screen
	// image the background poll sees. It is where the strip parser
	// turns pixels into state (specs 24 and 27).
	OnFrame func(t *Turn, img *image.RGBA)
	// TypeFaders makes Live set a fader by typing its value into the
	// panel's box: exact, but about 0.7 s a write. The default drags the
	// panel's large fader: faster, and good to a pixel of its travel.
	TypeFaders bool
	// NameFont reads the selected strip's name box; nil leaves names
	// unread. NameCache is the file names are kept in between runs, or
	// "". NoNameSweep stops Live sweeping the names of a page the first
	// time it sees it.
	NameFont    *text.Font
	NameCache   string
	NoNameSweep bool
	// ValueFont reads the level an aux send's name field shows while
	// its knob is held; nil means send levels cannot be set. SendCache
	// is the file send readings are kept in between runs, or "".
	ValueFont *text.Font
	SendCache string
	// FieldFont reads the number fields of the EQ block and the
	// high-pass filter; nil means the EQ is not read.
	FieldFont *text.Font
	// FieldRest, if not nil, is how long the pointer rests on an EQ
	// number field before the click that opens it.
	FieldRest *time.Duration
	// OnName, if set, is called on the owner goroutine each time a
	// strip's name is read, with a copy of the name box as it was read.
	OnName func(id, name string, box *image.RGBA)
	// HoldFaders keeps the mouse button down on a dragged fader between
	// writes, so each further value is a single pointer move. The
	// button is released when another control is written, the page is
	// changed, no value has come for a short while, or on Close.
	HoldFaders bool
	// MiniFaders drags the band's small fader instead of the selected
	// channel's large one: no select is needed, but a pixel is worth
	// about 0.75 dB rather than 0.23. Ignored with TypeFaders. The
	// commands turn this and HoldFaders on by default.
	MiniFaders bool
}

type place struct {
	page string
	sel  int
}

type item struct {
	cmd     Command
	ctx     context.Context
	done    chan error
	started bool
}

// Hub is the owner of the console session.
type Hub struct {
	src     Source
	console Console
	opt     Options

	ctx    context.Context
	cancel context.CancelFunc
	wake   chan struct{}
	exited chan struct{}

	*board // the shadow state and its subscribers

	mu     sync.Mutex
	queue  [3][]*item
	closed bool

	// The fields below belong to the owner goroutine.
	sess     Session
	sc       *screen.Screen
	connects int
	restore  *place    // where the operator was before the Hub moved
	lastSet  place     // where the Hub last put the console
	active   time.Time // when a Write or Read command last finished
	lastPoll time.Time // when tick last polled the console
	frame    *image.RGBA
	unseen   bool // a command refreshed the mirror; OnFrame has not seen it
}

// New starts a Hub on src. Close stops it.
func New(src Source, console Console, opt Options) *Hub {
	if opt.PollWait == 0 {
		opt.PollWait = 50 * time.Millisecond
	}
	if opt.RestoreAfter == 0 {
		opt.RestoreAfter = 2 * time.Second
	}
	ctx, cancel := context.WithCancel(context.Background())
	h := &Hub{
		src: src, console: console, opt: opt,
		ctx: ctx, cancel: cancel,
		wake:   make(chan struct{}, 1),
		exited: make(chan struct{}),
		board:  newBoard(),
	}
	go h.run()
	return h
}

// Close stops the owner goroutine and fails everything still queued.
// It does not close the Source.
func (h *Hub) Close() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	var left []*item
	for p := range h.queue {
		left = append(left, h.queue[p]...)
		h.queue[p] = nil
	}
	h.mu.Unlock()
	for _, it := range left {
		it.done <- ErrClosed
	}
	h.cancel()
	<-h.exited
	h.closeSubs()
}

// Do queues cmd and waits for it to finish. If ctx ends before the
// command starts, the command is dropped and Do returns ctx's error.
// Once a command has started, Do waits for it.
func (h *Hub) Do(ctx context.Context, cmd Command) error {
	if cmd.Priority < Write || cmd.Priority > Background {
		return fmt.Errorf("command %q: bad priority %d", cmd.Name, cmd.Priority)
	}
	it := &item{cmd: cmd, ctx: ctx, done: make(chan error, 1)}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return ErrClosed
	}
	q := h.queue[cmd.Priority]
	replaced := false
	if cmd.Key != "" {
		for i, old := range q {
			if old.cmd.Key == cmd.Key {
				// Keep the old place in the queue so a steady stream
				// of values cannot starve itself.
				q[i] = it
				old.done <- ErrSuperseded
				replaced = true
				break
			}
		}
	}
	if !replaced {
		h.queue[cmd.Priority] = append(q, it)
	}
	h.mu.Unlock()
	select {
	case h.wake <- struct{}{}:
	default:
	}

	select {
	case err := <-it.done:
		return err
	case <-ctx.Done():
	}
	h.mu.Lock()
	if !it.started {
		q := h.queue[cmd.Priority]
		for i, x := range q {
			if x == it {
				h.queue[cmd.Priority] = append(q[:i:i], q[i+1:]...)
				h.mu.Unlock()
				return ctx.Err()
			}
		}
	}
	h.mu.Unlock()
	return <-it.done
}

// next takes the first queued command with a priority below limit.
func (h *Hub) next(limit Priority) *item {
	h.mu.Lock()
	defer h.mu.Unlock()
	for p := Write; p < limit; p++ {
		if q := h.queue[p]; len(q) > 0 {
			it := q[0]
			h.queue[p] = q[1:]
			it.started = true
			return it
		}
	}
	return nil
}

func (h *Hub) run() {
	defer close(h.exited)
	pollGap := h.opt.PollWait * 7 / 10
	for h.ctx.Err() == nil {
		// People first.
		if it := h.next(Background); it != nil {
			h.exec(it)
			continue
		}
		// Pace background polls so the owner goroutine spends most of
		// its idle time listening on h.wake instead of blocked in a
		// VNC read: writes start immediately instead of waiting out
		// PollWait, while meter polling keeps the same overall cadence.
		if h.sess != nil && h.frame != nil && pollGap > 0 {
			if wait := pollGap - time.Since(h.lastPoll); wait > 0 {
				t := time.NewTimer(wait)
				select {
				case <-h.ctx.Done():
					t.Stop()
					return
				case <-h.wake:
					t.Stop()
					continue
				case <-t.C:
				}
			}
		}
		if !h.tick(true) {
			// Not connected: wait for a command or the next attempt.
			select {
			case <-h.ctx.Done():
			case <-h.wake:
			case <-time.After(250 * time.Millisecond):
			}
			continue
		}
		// One background job between polls. Its Yield calls keep the
		// polls and the people's commands going while it runs.
		if it := h.next(Background + 1); it != nil {
			h.exec(it)
		}
	}
}

// connect makes sure h.sess is the live session. It reports false, and
// records why, when the console cannot be reached.
func (h *Hub) connect(ctx context.Context) error {
	sess, err := h.src.Session(ctx)
	if err != nil {
		h.sess, h.sc, h.frame = nil, nil, nil
		h.setStatus(func(s *Status) { s.Connected, s.Error = false, err.Error() })
		return err
	}
	if n := h.src.Connects(); sess != h.sess || n != h.connects {
		// A new connection: anything remembered about the screen, and
		// any plan to put the selection back, belongs to the old one.
		h.sess, h.connects = sess, n
		h.sc = screen.New(sess)
		h.sc.Log = h.opt.Log
		h.restore, h.frame = nil, nil
		now := time.Now()
		h.setStatus(func(s *Status) {
			s.Connected, s.Error, s.Connects, s.ConnectedAt = true, "", n, now
			s.Page = ""
		})
	}
	return nil
}

// exec runs one command on the owner goroutine.
func (h *Hub) exec(it *item) {
	err := h.runCommand(it)
	if it.cmd.Priority == Write {
		h.opt.Log.Record("command", it.cmd.Name, err)
	}
	if it.cmd.Priority != Background {
		h.active = time.Now()
	}
	it.done <- err
}

func (h *Hub) runCommand(it *item) error {
	if err := it.ctx.Err(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(it.ctx)
	defer cancel()
	defer context.AfterFunc(h.ctx, cancel)()
	// A command never waits for the console to come back: a fader move
	// applied ten seconds late is worse than one that fails.
	if err := h.connect(ctx); err != nil {
		return fmt.Errorf("%s: %w", it.cmd.Name, err)
	}
	t := &Turn{h: h, ctx: ctx, pri: it.cmd.Priority}
	if err := it.cmd.Run(t); err != nil {
		return fmt.Errorf("%s: %w", it.cmd.Name, err)
	}
	return nil
}

// tick is one background poll: refresh the mirror, note the page, hand
// the frame to OnFrame, and put the operator's selection back if the
// queue has been quiet. It reports false when the console is down.
func (h *Hub) tick(mayRestore bool) bool {
	if err := h.connect(h.ctx); err != nil {
		return false
	}
	wait := h.opt.PollWait
	if h.frame != nil {
		wait = max(h.opt.PollWait-h.opt.PollWait*7/10, time.Millisecond)
	}
	changed, err := h.sess.Poll(h.bounds(), wait)
	h.lastPoll = time.Now()
	if err != nil {
		// The next connect call will find out whether it is gone.
		h.setStatus(func(s *Status) { s.Error = err.Error() })
		return false
	}
	if changed || h.frame == nil || h.unseen {
		h.unseen = false
		h.frame = h.sess.Mirror(h.bounds())
		page := h.console.Page(h.frame)
		h.setStatus(func(s *Status) { s.Page = page })
		if h.opt.OnFrame != nil {
			h.opt.OnFrame(h.ownTurn(), h.frame)
		}
	}
	if mayRestore && h.restore != nil && time.Since(h.active) >= h.opt.RestoreAfter {
		h.putBack()
	}
	return true
}

// ownTurn is a Turn for work the Hub does for itself.
func (h *Hub) ownTurn() *Turn { return &Turn{h: h, ctx: h.ctx, pri: Background + 1} }

func (h *Hub) bounds() image.Rectangle { return image.Rectangle{Max: h.sess.Size()} }

// look refreshes the mirror and reports where the console is.
func (h *Hub) look() (place, error) {
	if err := h.refresh(h.bounds()); err != nil {
		return place{}, err
	}
	return place{h.console.Page(h.frame), h.console.Selected(h.frame)}, nil
}

// refresh asks for changes to region r and copies the mirror.
func (h *Hub) refresh(r image.Rectangle) error {
	changed, err := h.sess.Poll(r, lookWait)
	if err != nil {
		return err
	}
	if changed {
		// A command saw this change; the next tick must still hand it
		// to OnFrame.
		h.unseen = true
	}
	h.frame = h.sess.Mirror(h.bounds())
	return nil
}

// leaving is called before the Hub moves the page or selection away
// from cur. It remembers where to come back to, unless the operator has
// moved since the Hub's last move, in which case their new place wins.
func (h *Hub) leaving(cur place) {
	if h.restore != nil && h.moved(cur) {
		h.restore = nil
	}
	if h.restore == nil && cur.sel != 0 {
		h.restore = &cur
	}
}

// moved reports whether the console is somewhere other than where the
// Hub last put it, which means the operator moved it. A selection that
// cannot be read (cur.sel == 0) is not evidence of a move.
func (h *Hub) moved(cur place) bool {
	if cur.page != h.lastSet.page {
		return true
	}
	return cur.sel != 0 && cur.sel != h.lastSet.sel
}

// putBack returns the console to where the operator left it, unless
// they have moved it since.
func (h *Hub) putBack() {
	cur, err := h.look()
	if err == nil && cur.sel == 0 && cur.page == h.lastSet.page && cur.page == h.restore.page {
		return // cannot read the selection yet; try on the next poll
	}
	// On another page than the one to go back to, an unreadable
	// selection is no reason to wait: a page such as Snapshots has no
	// strips to select, and would never be left.
	want := *h.restore
	h.restore = nil
	if err != nil || h.moved(cur) {
		return // the operator moved; leave their choice alone
	}
	if cur.page != want.page && want.page != "" {
		if err := h.console.ShowPage(h.ownTurn(), want.page); err != nil {
			h.setStatus(func(s *Status) { s.Error = "restore page: " + err.Error() })
			return
		}
		if cur, err = h.look(); err != nil {
			return
		}
	}
	if want.sel != 0 && cur.sel != want.sel {
		if err := h.console.Select(h.ownTurn(), want.sel); err != nil {
			h.setStatus(func(s *Status) { s.Error = "restore selection: " + err.Error() })
		}
	}
}

// Turn is a command's access to the console while it runs. It must not
// be kept after Run returns or used from another goroutine.
type Turn struct {
	h     *Hub
	ctx   context.Context
	pri   Priority
	fresh bool // h.frame was refreshed in full during this turn with no action since
}

// Context ends when the caller gives up or the Hub closes.
func (t *Turn) Context() context.Context { return t.ctx }

// Session is the raw connection. Prefer Screen, which logs.
func (t *Turn) Session() Session { return t.h.sess }

// Screen clicks, drags and types on the console, writing each action to
// the Hub's action log.
func (t *Turn) Screen() *screen.Screen { return t.h.sc }

// Frame returns the last refreshed whole screen without polling again.
func (t *Turn) Frame() *image.RGBA { return t.h.frame }

// Refresh brings the mirror up to date and returns the whole screen.
func (t *Turn) Refresh() (*image.RGBA, error) {
	if _, err := t.h.look(); err != nil {
		return nil, err
	}
	t.fresh = true
	return t.h.frame, nil
}

// SetApprox is Set for a value read from a coarse source: see
// Control.Approx.
func (t *Turn) SetApprox(id string, value any, origin Origin) { t.h.put(id, value, origin, true) }

// Revisit asks the Hub to hand the current screen to OnFrame again at
// the next poll even if nothing changes, for an OnFrame that chose not
// to read it yet.
func (t *Turn) Revisit() { t.h.unseen = true }

// RefreshRect asks the console for changes to region r only, and
// returns the whole screen as last known. Outside r the image may be
// out of date. An empty r means the whole screen.
func (t *Turn) RefreshRect(r image.Rectangle) (*image.RGBA, error) {
	full := r.Empty()
	if full {
		r = t.h.bounds()
	}
	if err := t.h.refresh(r); err != nil {
		return nil, err
	}
	t.fresh = full
	return t.h.frame, nil
}

// look returns the current page and selection, reusing the frame if it
// was already refreshed in full during this turn.
func (t *Turn) look() (place, error) {
	if t.fresh && t.h.frame != nil {
		return place{t.h.console.Page(t.h.frame), t.h.console.Selected(t.h.frame)}, nil
	}
	cur, err := t.h.look()
	if err == nil {
		t.fresh = true
	}
	return cur, err
}

// Select selects strip n on the current page. The Hub remembers what
// was selected before and puts it back once the queue has been quiet,
// unless the operator selects something else in the meantime.
func (t *Turn) Select(n int) error {
	h := t.h
	cur, err := t.look()
	if err != nil {
		return err
	}
	if cur.sel == n {
		if h.restore != nil && h.moved(cur) {
			h.restore = nil // the operator chose this strip themselves
		}
		h.lastSet = cur
		return nil
	}
	if cur.sel == 0 && cur.page == h.lastSet.page && h.lastSet.sel == n && h.restore != nil {
		// The Hub's own selection of n is still settling on screen.
		return nil
	}
	h.leaving(cur)
	if err := h.console.Select(t, n); err != nil {
		t.fresh = false
		return err
	}
	t.fresh = false
	h.lastSet = place{cur.page, n}
	return nil
}

// Keep makes the page and selection this turn has set the place to
// stay: the Hub will not put the earlier ones back. It is for a person
// choosing a strip, which the Hub treats as it treats the operator's
// own choice at the console.
func (t *Turn) Keep() { t.h.restore = nil }

// ShowPage switches the console to page, with the same care as Select.
func (t *Turn) ShowPage(page string) error {
	h := t.h
	cur, err := t.look()
	if err != nil {
		return err
	}
	if cur.page == page {
		return nil
	}
	h.leaving(cur)
	t.fresh = false
	if err := h.console.ShowPage(t, page); err != nil {
		return err
	}
	if cur, err = h.look(); err != nil {
		return err
	}
	t.fresh = true
	h.lastSet = cur
	h.setStatus(func(s *Status) { s.Page = cur.page })
	return nil
}

// Visit shows page, runs fn, and goes straight back to the page the
// console was on. It is for a short job on a page with no strips to
// select, such as Snapshots. Neither page is read in full: only the
// tabs are watched, so Frame is out of date elsewhere and fn must
// refresh the regions it needs. The page in Status does not change, and
// the Hub's memory of the operator's place is left as it was.
//
// If the console is already on page, fn runs and the page stays. If the
// way back fails, the Hub tries again once the queue is quiet.
func (t *Turn) Visit(page string, fn func() error) error {
	h := t.h
	cur, err := t.look()
	if err != nil {
		return err
	}
	if cur.page == page {
		return fn()
	}
	lastSet, restore := h.lastSet, h.restore
	t.fresh = false
	if err := h.console.ShowPage(t, page); err != nil {
		return err
	}
	ferr := fn()
	h.unseen = true // whatever fn changed, the next poll must look
	if cur.page != "" && h.console.ShowPage(t, cur.page) == nil {
		h.lastSet, h.restore = lastSet, restore
		return ferr
	}
	// Still on the visited page: leave putBack a place to return to.
	h.lastSet = place{page: page}
	if h.restore = restore; h.restore == nil && cur.page != "" {
		h.restore = &cur
	}
	h.active = time.Now()
	h.setStatus(func(s *Status) { s.Page = page })
	return ferr
}

// Yield lets waiting work of a higher priority run, and for a
// Background command one poll as well, so meters keep moving during a
// sweep. Call it between the steps of a long command. After Yield the
// selection and page may have changed.
func (t *Turn) Yield() error {
	t.fresh = false
	h := t.h
	for {
		it := h.next(t.pri)
		if it == nil {
			break
		}
		h.exec(it)
	}
	if t.pri == Background {
		h.tick(false)
	}
	if err := t.ctx.Err(); err != nil {
		return err
	}
	// A command that ran meanwhile may have lost the connection.
	return h.connect(t.ctx)
}

// Set records the value of a control and tells subscribers if it
// changed.
func (t *Turn) Set(id string, value any, from Origin) { t.h.set(id, value, from) }

// Get returns the last known value of a control.
func (t *Turn) Get(id string) (Control, bool) { return t.h.get(id) }
