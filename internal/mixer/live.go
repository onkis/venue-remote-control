package mixer

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"time"

	"github.com/mikeball/venue-remote-control/internal/strip"
	"github.com/mikeball/venue-remote-control/internal/vnc"
)

// Live is the Mixer for a real console. So far it mostly reads: each
// screen image the Hub sees on the Inputs or Outputs page becomes a
// meter frame for that page's strips, and the faders, mutes and solos
// in the strip band go into State. The console shows one of the two
// bands at a time, so a frame carries one page's meters.
//
// The only thing Set can change is PageControl; the rest wait for
// console writes (spec 30).
type Live struct {
	*Hub
	*meterCast
	layout strip.Layout
	strips []string // every meter, inputs band then outputs band
	bands  map[string][]slot
	pages  map[string][]string
	settle time.Duration

	// Owner goroutine only.
	seq      uint64
	lastPage string
	pageAt   time.Time // when lastPage was first seen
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

// ErrNoWrites is returned by Live.Set.
var ErrNoWrites = errors.New("console writes are not built yet (spec 30)")

// pageKeys are the console's own shortcuts for the two strip pages.
var pageKeys = map[string]vnc.Key{PageInputs: vnc.KeyF1, PageOutputs: vnc.KeyF2}

// pageWait is how long a page may take to appear after its key. The
// Outputs page took up to 1.6 s on the console.
const pageWait = 4 * time.Second

// NewLive starts a Hub on src and reads the strip bands described by
// layout. Options.OnFrame is replaced.
func NewLive(src Source, layout strip.Layout, opt Options) (*Live, error) {
	l := &Live{meterCast: newMeterCast(), layout: layout, bands: map[string][]slot{}, pages: map[string][]string{}, settle: pageSettle}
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
			}
		}
	}
	opt.OnFrame = l.onFrame
	l.Hub = New(src, ScreenConsole{Layout: layout}, opt)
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

// Set changes the console page for PageControl and refuses the rest.
func (l *Live) Set(ctx context.Context, id string, value any) error {
	if id != PageControl {
		return fmt.Errorf("%s: %w", id, ErrNoWrites)
	}
	page, _ := value.(string)
	key, ok := pageKeys[page]
	if !ok || l.bands[page] == nil {
		return fmt.Errorf("%s: cannot show page %v", id, value)
	}
	// The key is pressed directly, not through Turn.ShowPage: this is a
	// person choosing a page, so the Hub must not put the old one back.
	return l.Do(ctx, Command{Name: "show " + page + " page", Key: PageControl, Priority: Write, Run: func(t *Turn) error {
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

// Close stops the Hub and ends the meter streams.
func (l *Live) Close() {
	l.Hub.Close()
	l.closeMeters()
}

// onFrame runs on the Hub's goroutine for each new screen image.
func (l *Live) onFrame(t *Turn, img *image.RGBA) {
	page := l.layout.Page(img)
	if page != l.lastPage {
		l.lastPage, l.pageAt = page, time.Now()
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
			// Read from the cap's pixel row: good to about a pixel.
			t.SetApprox(id+".fader", faderValue(s.FaderDB), FromConsole)
		}
		t.Set(id+".mute", s.Mute, FromConsole)
		t.Set(id+".solo", s.Solo, FromConsole)
	}
	l.publishFrame(f)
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
