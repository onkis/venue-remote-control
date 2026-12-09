package mixer

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"time"

	"github.com/mikeball/venue-remote-control/internal/strip"
)

// Live is the Mixer for a real console. So far it only reads: each
// screen image the Hub sees on the Inputs page becomes a meter frame,
// and the faders, mutes and solos in the strip band go into State.
// Set is refused until console writes are built (spec 30).
type Live struct {
	*Hub
	*meterCast
	layout strip.Layout
	band   strip.Band
	strips []string
	seq    uint64 // owner goroutine only
}

var _ Mixer = (*Live)(nil)

// ErrNoWrites is returned by Live.Set.
var ErrNoWrites = errors.New("console writes are not built yet (spec 30)")

// NewLive starts a Hub on src and reads the strip band described by
// layout. Options.OnFrame is replaced.
func NewLive(src Source, layout strip.Layout, opt Options) (*Live, error) {
	band, ok := layout.Bands[PageInputs]
	if !ok {
		return nil, errors.New("the layout has no inputs band")
	}
	l := &Live{meterCast: newMeterCast(), layout: layout, band: band}
	for _, bank := range band.Banks {
		if _, ok := Groups[bank.Name]; !ok {
			return nil, fmt.Errorf("the inputs band has a bank %q with no control group", bank.Name)
		}
		for i := 0; i < bank.Count; i++ {
			l.strips = append(l.strips, StripID(bank.Name, bank.First+i))
		}
	}
	opt.OnFrame = l.onFrame
	l.Hub = New(src, ScreenConsole{Layout: layout}, opt)
	return l, nil
}

// MeterStrips lists every strip position in the inputs band: channels
// 1–48 and FX 1–8. A channel the show does not use reads 0.
func (l *Live) MeterStrips() []string { return append([]string(nil), l.strips...) }

func (l *Live) Set(_ context.Context, id string, _ any) error {
	return fmt.Errorf("%s: %w", id, ErrNoWrites)
}

// Close stops the Hub and ends the meter streams.
func (l *Live) Close() {
	l.Hub.Close()
	l.closeMeters()
}

// onFrame runs on the Hub's goroutine for each new screen image.
func (l *Live) onFrame(t *Turn, img *image.RGBA) {
	if l.layout.Page(img) != PageInputs {
		return // the band is not showing inputs; Status says why
	}
	parsed := l.band.Parse(img)
	n := len(l.strips)
	f := MeterFrame{Seq: l.seq, At: time.Now().UnixMilli(), Levels: make([]float32, n), Peaks: make([]float32, n), Clip: make([]bool, n)}
	l.seq++
	for i, s := range parsed {
		if i >= n || !s.Present {
			continue
		}
		if s.HasMeter {
			f.Levels[i], f.Peaks[i], f.Clip[i] = float32(s.Level), float32(s.Peak), s.Clip
		}
		id := l.strips[i]
		if s.HasFader {
			t.Set(id+".fader", faderValue(s.FaderDB), FromConsole)
		}
		t.Set(id+".mute", s.Mute, FromConsole)
		t.Set(id+".solo", s.Solo, FromConsole)
	}
	l.publishFrame(f)
}

// faderValue turns a parsed fader level into a control value.
func faderValue(db float64) float64 {
	if math.IsInf(db, -1) || db < FaderMin {
		return FaderOff
	}
	return math.Round(db*10) / 10
}
