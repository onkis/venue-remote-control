package mixer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/mikeball/venue-remote-control/internal/strip"
)

// NamesSweep is the control that starts a sweep of the strip names on
// the console page now showing. Set it to true; the answer comes at
// once and Status reports progress.
const NamesSweep = "names.sweep"

// nameTimes tune the name reader. The defaults are guesses to be
// checked on the console.
type nameTimes struct {
	// settle is how long after a selection changes an unchanged name
	// box is believed: two strips can share a name, and the console
	// redraws the panel in pieces.
	settle time.Duration
	// wait is the longest a sweep waits for one strip's name.
	wait time.Duration
	// quiet is how long writes must have stopped before a sweep moves
	// the selection again, so it never fights a finger on a fader.
	quiet time.Duration
}

var defaultNameTimes = nameTimes{settle: 700 * time.Millisecond, wait: 2 * time.Second, quiet: 2 * time.Second}

// nameReader is the state of reading the selected strip's name box.
// Owner goroutine only.
type nameReader struct {
	sel    string    // the strip the box is taken to belong to
	selAt  time.Time // when the selection became sel
	before []byte    // the box as it was when the selection changed
	pix    []byte    // the box at the last frame
	stable int       // frames the box has stayed the same
	done   bool      // pix has been read for sel
	readAt map[string]time.Time
	names  map[string]string // strip id -> name read this run or cached
	swept  map[string]bool   // pages swept since the last connect
}

// readName reads the name box when it can be trusted to belong to the
// selected strip. It runs for every frame, so a name is refreshed for
// free whenever a strip is selected, by the operator or by a write.
func (l *Live) readName(t *Turn, page string, img *image.RGBA) {
	box := l.layout.Panel.NameRect()
	if l.nameFont == nil || box.Empty() {
		return
	}
	r := &l.name
	n := l.layout.Bands[page].Selected(img)
	slots := l.bands[page]
	if n < 1 || n > len(slots) || slots[n-1].control == "" {
		r.sel = ""
		return
	}
	id := slots[n-1].control
	pix := boxPixels(img, box)
	now := time.Now()
	if id != r.sel {
		r.sel, r.selAt, r.before, r.pix, r.stable, r.done = id, now, r.pix, pix, 0, false
		t.Revisit()
		return
	}
	if !bytes.Equal(pix, r.pix) {
		r.pix, r.stable, r.done = pix, 0, false
		t.Revisit()
		return
	}
	if r.done {
		return
	}
	r.stable++
	// The box must have held still for a frame, and either have changed
	// since the selection did or have had time to.
	if changed := !bytes.Equal(pix, r.before); !changed && now.Sub(r.selAt) < l.nameTimes.settle {
		t.Revisit()
		return
	}
	name := l.nameFont.ReadRow(img, box)
	r.done = true
	r.readAt[id] = now
	t.Set(id+".name", name, FromConsole)
	if l.onName != nil {
		crop := image.NewRGBA(image.Rectangle{Max: box.Size()})
		draw.Draw(crop, crop.Bounds(), img, box.Min, draw.Src)
		l.onName(id, name, crop)
	}
	if r.names[id] != name {
		r.names[id] = name
		l.saveNames()
	}
}

func boxPixels(img *image.RGBA, r image.Rectangle) []byte {
	out := make([]byte, 0, r.Dx()*r.Dy()*4)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		i := img.PixOffset(r.Min.X, y)
		out = append(out, img.Pix[i:i+r.Dx()*4]...)
	}
	return out
}

// SweepNames selects each strip of the page now showing in turn, so
// its name is read, and returns when done. It gives way to writes
// between strips, waits while writes are going on, and leaves the Hub
// to put the operator's selection back. Only one sweep is queued at a
// time: a second call while one waits replaces it.
func (l *Live) SweepNames(ctx context.Context) error { return l.sweepNames(ctx, nil) }

// sweepNames sweeps the strips only accepts, or all of them if it is nil.
func (l *Live) sweepNames(ctx context.Context, only func(id string) bool) error {
	if l.nameFont == nil {
		return errors.New("names cannot be read: no name font for this console version")
	}
	return l.Do(ctx, Command{Name: "read strip names", Key: NamesSweep, Priority: Background, Run: func(t *Turn) error {
		l.letGo(t)
		// Just after a page change the band is drawn in pieces: wait for
		// the whole of it, as onFrame does, or strips would be missed.
		var page string
		var slots []slot
		var parsed []strip.Strip
		for deadline := time.Now().Add(pageWait); ; {
			if err := t.Yield(); err != nil { // one poll, so onFrame has seen the page
				return err
			}
			img, err := t.Refresh()
			if err != nil {
				return err
			}
			page = l.layout.Page(img)
			if slots = l.bands[page]; slots == nil {
				return errors.New("the console is not on the Inputs or Outputs page")
			}
			parsed = l.layout.Bands[page].Parse(img)
			if l.lastPage == page && time.Since(l.pageAt) >= l.settle && l.bandMatches(page, parsed, img) {
				break
			}
			if time.Now().After(deadline) {
				return fmt.Errorf("the %s page's strips did not finish drawing", page)
			}
		}
		var todo []int
		for i, s := range parsed {
			if i < len(slots) && s.Present && slots[i].control != "" && (only == nil || only(slots[i].control)) {
				todo = append(todo, i+1)
			}
		}
		progress := func(done, total int) {
			l.setStatus(func(s *Status) { s.NamesDone, s.NamesTotal = done, total })
		}
		progress(0, len(todo))
		defer progress(0, 0)
		r := &l.name
		for i, n := range todo {
			id := slots[n-1].control
			if l.sweepStep != nil {
				l.sweepStep(id)
			}
			// Waiting writes go first, before every strip.
			if err := t.Yield(); err != nil {
				return err
			}
			// Then hold off while someone is changing things.
			for time.Since(l.lastWrite) < l.nameTimes.quiet {
				if err := t.Yield(); err != nil {
					return err
				}
				time.Sleep(20 * time.Millisecond)
			}
			if l.lastPage != page {
				return fmt.Errorf("the console left the %s page; names read so far are kept", page)
			}
			start := time.Now()
			if r.sel == id && r.done {
				r.readAt[id] = start // already selected and read
				if !l.send.readAt[id].IsZero() {
					l.send.readAt[id] = start
				}
			} else if err := t.Select(n); err != nil {
				return err
			}
			// An input channel's aux sends are read from the same panel.
			unread := func() bool {
				return r.readAt[id].Before(start) || (l.readsSends(id) && l.send.readAt[id].Before(start))
			}
			for unread() && time.Since(start) < l.nameTimes.wait && l.lastPage == page {
				// Yield runs waiting writes and one poll, which reads
				// the name box when it has settled.
				if err := t.Yield(); err != nil {
					return err
				}
			}
			progress(i+1, len(todo))
		}
		r.swept[page] = true
		l.saveNames()
		return nil
	}})
}

// autoSweep starts a sweep the first time a page is shown after the
// program starts, unless told not to.
func (l *Live) autoSweep(page string) {
	if !l.autoNames || l.nameFont == nil || l.name.swept[page] {
		return
	}
	l.name.swept[page] = true // one try per page; the UI can ask again
	go l.SweepNames(context.Background())
}

// namesFile is var/names.json. Shows is keyed by show name; until the
// show name is read from the console's status bar the only key is "".
type namesFile struct {
	Shows map[string]map[string]string `json:"shows"`
}

// loadNames reads the cached names and returns their strip ids in
// order. NewLive publishes them marked FromCache until read again.
func (l *Live) loadNames() []string {
	if l.nameCache == "" {
		return nil
	}
	data, err := os.ReadFile(l.nameCache)
	if err != nil {
		return nil
	}
	var f namesFile
	if json.Unmarshal(data, &f) != nil {
		return nil
	}
	ids := make([]string, 0, len(f.Shows[""]))
	for id := range f.Shows[""] {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var out []string
	for _, id := range ids {
		if _, ok := l.where[id]; !ok {
			continue // not a strip of this layout
		}
		l.name.names[id] = f.Shows[""][id]
		out = append(out, id)
	}
	return out
}

// saveNames writes the names read so far. Errors are not fatal: the
// cache only saves a sweep at the next start.
func (l *Live) saveNames() {
	if l.nameCache == "" {
		return
	}
	data, err := json.MarshalIndent(namesFile{Shows: map[string]map[string]string{"": l.name.names}}, "", "  ")
	if err != nil {
		return
	}
	tmp := l.nameCache + ".tmp"
	if os.MkdirAll(filepath.Dir(l.nameCache), 0o755) != nil || os.WriteFile(tmp, append(data, '\n'), 0o644) != nil {
		return
	}
	os.Rename(tmp, l.nameCache)
}
