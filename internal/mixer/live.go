package mixer

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"time"

	"github.com/onkis/venue-remote-control/internal/screen"
	"github.com/onkis/venue-remote-control/internal/strip"
	"github.com/onkis/venue-remote-control/internal/text"
	"github.com/onkis/venue-remote-control/internal/vnc"
)

// Live is the Mixer for a real console. So far it mostly reads: each
// screen image the Hub sees on the Inputs or Outputs page becomes a
// meter frame for that page's strips, and the faders, mutes and solos
// in the strip band go into State. The console shows one of the two
// bands at a time, so a frame carries one page's meters.
//
// Set changes mutes, solos and faders of the Inputs page's strips
// (write.go), and the console page (PageControl).
type Live struct {
	*Hub
	*meterCast
	layout strip.Layout
	strips []string // every meter, inputs band then outputs band
	bands  map[string][]slot
	pages  map[string][]string
	where  map[string]where // strip id -> its place in a band
	settle time.Duration
	times  writeTimes
	log    *screen.ActionLog
	// Names (names.go). lastWrite is when a write last ran.
	nameFont  *text.Font
	nameCache string
	autoNames bool
	nameTimes nameTimes
	name      nameReader
	lastWrite time.Time
	sweepStep func(id string) // test hook: called before each strip of a sweep
	onName    func(id, name string, box *image.RGBA)
	// Aux sends (sends.go). Owner goroutine only.
	valueFont *text.Font
	sendCache string
	send      sendReader
	fieldFont *text.Font
	eq        eqReader
	fieldSide bool // which of two spots the next click on a number field uses
	// patchbaySeen is the Patchbay strip as last read (readPatchbay).
	patchbaySeen string
	// tr times the write now running, or is nil. Owner goroutine only.
	tr *Trace
	// holdFaders: see Options.HoldFaders. grip is the fader the mouse
	// button is held on, or nil; released is when each fader was last
	// let go. Owner goroutine only, as is gripTimer.
	holdFaders bool
	// miniFaders: see Options.MiniFaders.
	miniFaders bool
	// noSel counts the frames running that showed no selected strip.
	noSel int
	// lastUp and heldShot explain a refused write in the log: see noteHeld.
	lastUp    buttonUp
	heldShot  *image.RGBA
	grip      *grip
	gripTimer *time.Timer
	released  map[string]time.Time
	// typeFaders: see Options.TypeFaders.
	typeFaders bool
	// boxHold is how long the click on the fader box is held.
	boxHold time.Duration
	// exact holds fader values this program typed. The band can only
	// show a fader to the pixel; while the cap stays where a typed
	// value put it, State keeps the typed value. Owner goroutine only.
	exact map[string]float64

	// Owner goroutine only.
	seq      uint64
	lastPage string
	pageAt   time.Time // when lastPage was first seen
	// snapshotsOnMain is whether the Snapshots page showed its MAIN
	// sub-tab when last seen. False also means not seen yet.
	snapshotsOnMain bool
	snapshotPix     []byte // the status bar's last-recalled row as last published; owner goroutine only
}

// pageSettle is how long a page must have been showing before its band
// is read. The console redraws a page in pieces: for a moment the tab
// can say Outputs while the band still shows inputs. Reading then put
// output strips into input channels (seen on the console).
const pageSettle = 250 * time.Millisecond

// slot says what one position of a strip band feeds.
type slot struct {
	meter   int    // index into strips, or -1 for a strip with no meter
	control string // strip id for fader, mute and solo, or "" for none
}

var _ Mixer = (*Live)(nil)

// ErrNoWrites is returned by Live.Set for a control it cannot change yet.
var ErrNoWrites = errors.New("not built")

// pageKeys are the console's own shortcuts for its pages. They are not
// in the manual; each was pressed on the console and the page watched.
var pageKeys = map[string]vnc.Key{PageInputs: vnc.KeyF1, PageOutputs: vnc.KeyF2, PageSnapshots: vnc.KeyF4}

// pageWait is how long a page may take to appear after its key. The
// Outputs page took up to 1.6 s on the console.
const pageWait = 4 * time.Second

// NewLive starts a Hub on src and reads the strip bands described by
// layout. Options.OnFrame is replaced.
func NewLive(src Source, layout strip.Layout, opt Options) (*Live, error) {
	l := &Live{meterCast: newMeterCast(), layout: layout, bands: map[string][]slot{}, pages: map[string][]string{}, settle: pageSettle,
		where: map[string]where{}, times: defaultWriteTimes, log: opt.Log, boxHold: vnc.HoldFast, typeFaders: opt.TypeFaders, holdFaders: opt.HoldFaders, miniFaders: opt.MiniFaders && !opt.TypeFaders, released: map[string]time.Time{}, exact: map[string]float64{}}
	for _, page := range []string{PageInputs, PageOutputs} {
		band, ok := layout.Bands[page]
		if !ok {
			if page == PageInputs {
				return nil, errors.New("the layout has no inputs band")
			}
			continue
		}
		for _, bank := range band.Banks {
			for i := 0; i < bank.Count; i++ {
				s, err := bankSlot(bank.Name, bank.First+i)
				if err != nil {
					return nil, fmt.Errorf("%s band: %w", page, err)
				}
				id := s.control
				if s.meter >= 0 {
					if id == "" {
						id = "main." + string("lcr"[i])
					}
					s.meter = len(l.strips)
					l.strips = append(l.strips, id)
					l.pages[page] = append(l.pages[page], id)
				}
				l.bands[page] = append(l.bands[page], s)
				if s.control != "" {
					l.where[s.control] = where{page: page, n: len(l.bands[page])}
				}
			}
		}
	}
	l.nameFont, l.nameCache, l.autoNames, l.nameTimes = opt.NameFont, opt.NameCache, !opt.NoNameSweep, defaultNameTimes
	l.onName = opt.OnName
	l.name = nameReader{readAt: map[string]time.Time{}, names: map[string]string{}, swept: map[string]bool{}}
	l.valueFont, l.sendCache = opt.ValueFont, opt.SendCache
	l.fieldFont = opt.FieldFont
	if opt.FieldRest != nil {
		l.times.fieldRest = *opt.FieldRest
	}
	l.send = sendReader{readAt: map[string]time.Time{}, exact: map[string]float64{}, saved: map[string]savedSend{}, times: defaultSendTimes}
	cached := l.loadNames() // before the Hub's goroutine starts
	cachedSends := l.loadSends()
	opt.OnFrame = l.onFrame
	l.Hub = New(src, ScreenConsole{Layout: layout}, opt)
	for _, id := range cached {
		l.Hub.set(id+".name", l.name.names[id], FromCache)
	}
	for _, id := range cachedSends {
		c := l.send.saved[id]
		l.Hub.put(id, c.Value, FromCache, c.Approx)
	}
	return l, nil
}

// bankSlot maps a strip of a layout bank to its meter and controls.
// The meter index is 0 for "has a meter" and -1 for "has none".
func bankSlot(bank string, num int) (slot, error) {
	switch bank {
	case "vca":
		return slot{meter: -1, control: StripID(bank, num)}, nil // VCAs have no meter
	case "lmr":
		if num < 1 || num > 3 {
			return slot{}, fmt.Errorf("bank lmr has no strip %d", num)
		}
		// Left, centre and right of the main mix: meters only for now.
		return slot{meter: 0}, nil
	}
	if _, ok := Groups[bank]; !ok {
		return slot{}, fmt.Errorf("bank %q has no control group", bank)
	}
	return slot{meter: 0, control: StripID(bank, num)}, nil
}

// MeterStrips lists every strip position with a meter: channels 1–48
// and FX 1–8 from the Inputs page, then the Outputs page's auxes, PQs,
// matrixes, groups and main left, centre and right. A strip the show
// does not use reads 0.
func (l *Live) MeterStrips() []string { return append([]string(nil), l.strips...) }

// MeterPages says which of MeterStrips each page shows.
func (l *Live) MeterPages() map[string][]string {
	out := map[string][]string{}
	for page, ids := range l.pages {
		out[page] = append([]string(nil), ids...)
	}
	return out
}

// Set changes one control on the console and returns once the screen
// shows it.
func (l *Live) Set(ctx context.Context, id string, value any) error {
	if id == NamesSweep {
		if value != true {
			return fmt.Errorf("%s: want true", id)
		}
		go l.SweepNames(context.Background()) // long; Status reports progress
		return nil
	}
	if id == SnapshotStep {
		v, err := CheckValue(id, value)
		if err != nil {
			return err
		}
		return l.stepSnapshot(ctx, v.(string))
	}
	if id == SelectedControl {
		v, err := CheckValue(id, value)
		if err != nil {
			return err
		}
		return l.selectStrip(ctx, v.(string))
	}
	if id != PageControl {
		return l.set(ctx, id, value)
	}
	page, _ := value.(string)
	key, ok := pageKeys[page]
	if !ok || l.bands[page] == nil {
		return fmt.Errorf("%s: cannot show page %v", id, value)
	}
	// The key is pressed directly, not through Turn.ShowPage: this is a
	// person choosing a page, so the Hub must not put the old one back.
	return l.Do(ctx, Command{Name: "show " + page + " page", Key: PageControl, Priority: Write, Run: func(t *Turn) error {
		l.letGo(t)
		img, err := t.Refresh()
		if err != nil {
			return err
		}
		if l.layout.Page(img) == page {
			return nil
		}
		if err := t.Screen().Key("page "+page, key); err != nil {
			return err
		}
		for deadline := time.Now().Add(pageWait); ; {
			if img, err = t.Refresh(); err != nil {
				return err
			}
			if l.layout.Page(img) == page {
				return nil
			}
			if err := t.Context().Err(); err != nil {
				return err
			}
			if time.Now().After(deadline) {
				return fmt.Errorf("the console did not show the %s page", page)
			}
		}
	}})
}

// selectStrip selects a strip on the console because a person asked
// for it, so the Hub keeps it selected (spec 42).
func (l *Live) selectStrip(ctx context.Context, id string) error {
	loc, ok := l.where[id]
	if !ok {
		return fmt.Errorf("%s: this console layout has no strip %s", SelectedControl, id)
	}
	return l.Do(ctx, Command{Name: "select " + id, Key: SelectedControl, Priority: Write, Run: func(t *Turn) error {
		l.letGo(t) // the pointer is needed for the click
		s, _, err := l.read(t, loc)
		if err != nil {
			return fmt.Errorf("%s: %w", id, err)
		}
		if !s.Selected {
			if err := t.Select(loc.n); err != nil {
				return fmt.Errorf("%s: %w", id, err)
			}
		}
		t.Keep()
		l.noSel = 0
		t.Set(SelectedControl, id, FromClient)
		return nil
	}})
}

// Close stops the Hub and ends the meter streams.
func (l *Live) Close() {
	// Never leave the console with the mouse button down on a fader.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	l.Do(ctx, Command{Name: "release fader", Priority: Write, Run: func(t *Turn) error { l.letGo(t); return nil }})
	cancel()
	l.Hub.Close()
	l.closeMeters()
}

// onFrame runs on the Hub's goroutine for each new screen image.
func (l *Live) onFrame(t *Turn, img *image.RGBA) {
	page := l.layout.Page(img)
	if page != l.lastPage {
		l.lastPage, l.pageAt = page, time.Now()
	}
	l.readSnapshot(t, img) // the status bar is on every page
	if page == PageSnapshots {
		l.snapshotsOnMain = l.layout.Snapshots.MainShowing(img)
	}
	if page == PagePatchbay {
		l.readPatchbay(t, img) // the direct out level shows only there
	}
	slots := l.bands[page]
	if slots == nil {
		return // this page has no strip band; Status says so
	}
	parsed := l.layout.Bands[page].Parse(img)
	if time.Since(l.pageAt) < l.settle || !l.bandMatches(page, parsed, img) {
		// Part-way through a page change. Look again at the next poll,
		// whether or not the screen changes.
		t.Revisit()
		return
	}
	n := len(l.strips)
	f := MeterFrame{Seq: l.seq, Page: page, At: time.Now().UnixMilli(), Levels: make([]float32, n), Peaks: make([]float32, n), Clip: make([]bool, n)}
	l.seq++
	for i, s := range parsed {
		if i >= len(slots) || !s.Present {
			continue
		}
		if m := slots[i].meter; m >= 0 && s.HasMeter {
			f.Levels[m], f.Peaks[m], f.Clip[m] = float32(s.Level), float32(s.Peak), s.Clip
		}
		id := slots[i].control
		if id == "" {
			continue
		}
		if s.HasFader {
			shown := faderValue(s.FaderDB)
			if e, ok := l.exact[id+".fader"]; ok && sameSpot(l.layout.Bands[page], e, shown) {
				// Still where a typed value put it: keep the exact value.
			} else {
				delete(l.exact, id+".fader")
				// Read from the cap's pixel row: good to about a pixel.
				t.SetApprox(id+".fader", shown, FromConsole)
			}
		}
		t.Set(id+".mute", s.Mute, FromConsole)
		t.Set(id+".solo", s.Solo, FromConsole)
	}
	l.readSelected(t, page, img)
	l.readName(t, page, img)
	l.readSends(t, page, img)
	l.readEQ(t, page, img)
	if page == PageInputs && l.name.done && l.readsEQ(l.name.sel) {
		f.Dyn = l.dynMeter(l.name.sel, img) // the selected channel's gain reduction
	}
	l.autoSweep(page)
	l.publishFrame(f)
}

// readSelected publishes which strip the band marks as selected. No
// mark, or two, is believed only once it has lasted a few frames: the
// console clears the old mark and draws the new one in separate pieces.
func (l *Live) readSelected(t *Turn, page string, img *image.RGBA) {
	id := ""
	if n, slots := l.layout.Bands[page].Selected(img), l.bands[page]; n >= 1 && n <= len(slots) {
		id = slots[n-1].control
	}
	if id == "" {
		if l.noSel++; l.noSel < 3 {
			t.Revisit()
			return
		}
	} else {
		l.noSel = 0
	}
	t.Set(SelectedControl, id, FromConsole)
}

// bandMatches reports whether the band on screen is really page's. The
// two bands share most strip positions and differ at the right-hand
// end: FX 1–8 on Inputs, left-centre-right on Outputs. The band is
// page's if its own last bank is drawn and no other page's last bank is
// drawn where this page has no strip.
func (l *Live) bandMatches(page string, parsed []strip.Strip, img *image.RGBA) bool {
	band := l.layout.Bands[page]
	if !present(parsed, lastBankStart(band)) {
		return false
	}
	own := map[int]bool{}
	for n := 1; n <= band.Strips(); n++ {
		if x, ok := band.X(n); ok {
			own[x] = true
		}
	}
	for other, ob := range l.layout.Bands {
		if other == page || l.bands[other] == nil {
			continue
		}
		n := lastBankStart(ob)
		if x, ok := ob.X(n + 1); !ok || own[x] {
			continue // the same position in both bands tells nothing
		}
		if present(ob.Parse(img), n) {
			return false
		}
	}
	return true
}

// lastBankStart is the index of the first strip of a band's last bank.
func lastBankStart(b strip.Band) int {
	return b.Strips() - b.Banks[len(b.Banks)-1].Count
}

func present(parsed []strip.Strip, i int) bool {
	return i >= 0 && i < len(parsed) && parsed[i].Present
}

// faderValue turns a parsed fader level into a control value.
func faderValue(db float64) float64 {
	if math.IsInf(db, -1) || db < FaderMin {
		return FaderOff
	}
	return math.Round(db*10) / 10
}
