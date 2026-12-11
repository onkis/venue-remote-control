package screen

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"sync"
	"time"

	"github.com/mikeball/venue-remote-control/internal/vnc"
)

// DryRun is a Session that plays recorded screenshots instead of talking
// to the console. Each click, drag or pointer release moves to the next
// screenshot, staying on the last one. Actions are recorded, never sent.
type DryRun struct {
	keyAdvance map[vnc.Key]bool
	mu         sync.Mutex
	screens    []*image.RGBA
	at         int
	clicks     []image.Point
	typed      []string
	holds      map[int]int // screen index -> captures left before it advances
	ignore     int         // clicks still to ignore
	actions    []Action

	downAdvances bool
	heldMoves    bool // see AdvanceOnHeldMove
	down         bool // the button is held by PointerDown

	polled   bool
	polledAt int
}

// Action is one pointer or key action a DryRun was asked to perform.
type Action struct {
	Kind  string      // click, down, move, up, drag, type, key, keydown, keyup
	At    image.Point // click, down, move, up; drag start
	To    image.Point // drag end
	Steps int         // drag
	Hold  time.Duration
	Text  string  // type
	Key   vnc.Key // key, keydown, keyup
}

func NewDryRun(screens ...*image.RGBA) *DryRun { return &DryRun{screens: screens} }

func (d *DryRun) Size() image.Point { return d.screens[0].Bounds().Size() }

func (d *DryRun) Capture(r image.Rectangle) (*image.RGBA, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	src := d.screens[d.at]
	if left, ok := d.holds[d.at]; ok {
		if left <= 1 && d.at < len(d.screens)-1 {
			delete(d.holds, d.at)
			d.at++
		} else {
			d.holds[d.at] = left - 1
		}
	}
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(out, out.Bounds(), src, r.Min, draw.Src)
	return out, nil
}

// WaitChange reports a change only if the current screenshot differs from
// prev in r. Screens never change on their own in a dry run.
func (d *DryRun) WaitChange(r image.Rectangle, prev *image.RGBA, timeout time.Duration) (*image.RGBA, error) {
	cur, _ := d.Capture(r)
	if !bytes.Equal(cur.Pix, prev.Pix) {
		return cur, nil
	}
	return nil, fmt.Errorf("dry run: screen region %v does not change", r)
}

func (d *DryRun) Click(p image.Point) error { return d.ClickWith(p, 0) }

func (d *DryRun) ClickWith(p image.Point, hold time.Duration) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.clicks = append(d.clicks, p)
	d.actions = append(d.actions, Action{Kind: "click", At: p, Hold: hold})
	d.advance()
	return nil
}

// advance moves to the next screenshot, as a finished click or drag
// does, unless the action is being ignored. The caller holds d.mu.
func (d *DryRun) advance() {
	if d.ignore > 0 {
		d.ignore--
		return
	}
	if d.at < len(d.screens)-1 {
		d.at++
	}
}

func (d *DryRun) note(a Action) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.actions = append(d.actions, a)
	return nil
}

// AdvanceOnHeldMove makes each pointer move made with the button held
// move to the next screenshot, as a fader that follows the pointer
// does. A release then no longer advances.
func (d *DryRun) AdvanceOnHeldMove() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.heldMoves = true
}

// AdvanceOnDown makes pressing the button move to the next screenshot,
// for controls that change what they show while held.
func (d *DryRun) AdvanceOnDown() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.downAdvances = true
}

func (d *DryRun) PointerDown(p image.Point) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.down = true
	d.actions = append(d.actions, Action{Kind: "down", At: p})
	if d.downAdvances {
		d.advance()
	}
	return nil
}

func (d *DryRun) PointerMove(p image.Point) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.actions = append(d.actions, Action{Kind: "move", At: p})
	if d.heldMoves && d.down {
		d.advance()
	}
	return nil
}

// PointerUp ends a hand-built gesture, so it moves to the next
// screenshot as a click does.
func (d *DryRun) PointerUp(p image.Point) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.actions = append(d.actions, Action{Kind: "up", At: p})
	d.down = false
	if !d.heldMoves {
		d.advance()
	}
	return nil
}

// Drag is recorded as one action and moves to the next screenshot.
func (d *DryRun) Drag(from, to image.Point, steps int, hold time.Duration) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.actions = append(d.actions, Action{Kind: "drag", At: from, To: to, Steps: steps, Hold: hold})
	d.advance()
	return nil
}

func (d *DryRun) Type(s string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.typed = append(d.typed, s)
	d.actions = append(d.actions, Action{Kind: "type", Text: s})
	return nil
}

func (d *DryRun) Key(k vnc.Key) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.typed = append(d.typed, fmt.Sprintf("<key %#x>", uint32(k)))
	d.actions = append(d.actions, Action{Kind: "key", Key: k})
	if d.keyAdvance[k] {
		d.advance()
	}
	return nil
}

// AdvanceOnKey makes key k move to the next screenshot, as a key that
// changes the console page does.
func (d *DryRun) AdvanceOnKey(k vnc.Key) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.keyAdvance == nil {
		d.keyAdvance = map[vnc.Key]bool{}
	}
	d.keyAdvance[k] = true
}

func (d *DryRun) KeyDown(k vnc.Key) error { return d.note(Action{Kind: "keydown", Key: k}) }
func (d *DryRun) KeyUp(k vnc.Key) error   { return d.note(Action{Kind: "keyup", Key: k}) }

// Mirror returns region r of the current screenshot. Unlike Capture it
// never counts towards a Hold.
func (d *DryRun) Mirror(r image.Rectangle) *image.RGBA {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(out, out.Bounds(), d.screens[d.at], r.Min, draw.Src)
	return out
}

// Poll reports whether the screenshot changed since the last Poll.
func (d *DryRun) Poll(image.Rectangle, time.Duration) (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	changed := !d.polled || d.at != d.polledAt
	d.polled, d.polledAt = true, d.at
	return changed, nil
}

// Actions returns every pointer and key action asked for, in order.
func (d *DryRun) Actions() []Action {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]Action(nil), d.actions...)
}

// Clicks returns the clicks that would have been sent.
func (d *DryRun) Clicks() []image.Point {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]image.Point(nil), d.clicks...)
}

// Hold makes screen advance to the next one by itself after it has been
// captured this many times, like a "busy" screen that clears without a
// click.
func (d *DryRun) Hold(screen, captures int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.holds == nil {
		d.holds = map[int]int{}
	}
	d.holds[screen] = captures
}

// IgnoreClicks makes the next n clicks change nothing, like clicks the
// console swallows while someone touches a fader. They are still recorded.
func (d *DryRun) IgnoreClicks(n int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ignore = n
}
