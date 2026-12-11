package strip_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/mikeball/venue-remote-control/internal/strip"
)

func TestSendsOfChannel1(t *testing.T) {
	s := layout(t).Panel.Sends
	got := s.Read(loadPNG(t, screens+"sends-ch1.png"))
	if len(got) != 16 {
		t.Fatalf("%d sends, want 16", len(got))
	}
	want := map[int]strip.Send{
		1:  {Present: true, On: true, Lit: 12},
		4:  {Present: true, Lit: 5},
		5:  {Present: true, Lit: 1},
		6:  {Present: true, On: true},
		7:  {Present: true, On: true},
		9:  {Present: true, Stereo: true, On: true, Pre: true, Lit: 10},
		10: {}, // the pair's second aux has no knob
		15: {Present: true, On: true, Lit: 10},
	}
	for n := 1; n <= 16; n++ {
		w, ok := want[n]
		if !ok {
			w = strip.Send{Present: true}
		}
		if got[n-1] != w {
			t.Errorf("aux %d = %+v, want %+v", n, got[n-1], w)
		}
	}
}

func TestSendOnAndPre(t *testing.T) {
	s := layout(t).Panel.Sends
	for file, want := range map[string]strip.Send{
		"sends-ch25.png":        {Present: true},
		"sends-ch25-on.png":     {Present: true, On: true, Lit: 10},
		"sends-ch25-on-pre.png": {Present: true, On: true, Pre: true, Lit: 10},
	} {
		if got := s.Read(loadPNG(t, screens+file))[15]; got != want {
			t.Errorf("%s: aux 16 = %+v, want %+v", file, got, want)
		}
	}
}

// The recorded sweep of one knob: sends/knob-NN.png is the knob NN
// pixels up from minus infinity, cut out with the knob's point at (40,30).
func TestSendRingFollowsTheKnob(t *testing.T) {
	s := layout(t).Panel.Sends
	s.Origin, s.Count = [2]int{40, 30}, 1
	for p := 0; p <= s.Positions(); p++ {
		got := s.Read(loadPNG(t, fmt.Sprintf("%ssends/knob-%02d.png", screens, p)))[0]
		lo, hi := s.LitRange(got.Lit)
		if !got.Present || p < lo || p > hi {
			t.Errorf("position %d: %+v, whose lights mean positions %d to %d", p, got, lo, hi)
		}
	}
}

func TestSendTaper(t *testing.T) {
	s := layout(t).Panel.Sends
	if s.Positions() != 60 || s.DB(60) != 12 || s.DB(40) != -3.6 || !math.IsInf(s.DB(0), -1) {
		t.Fatalf("taper: %d positions, top %v", s.Positions(), s.DB(60))
	}
	for db, want := range map[float64]int{12: 60, -3.6: 40, -3.3: 40, -3.2: 41, 0: 45, -103: 1, -110: 1, -150: 0, -80: 3} {
		if got := s.Position(db); got != want {
			t.Errorf("Position(%v) = %d, want %d", db, got, want)
		}
	}
	if got := s.LitDB(0); !math.IsInf(got, -1) {
		t.Errorf("LitDB(0) = %v", got)
	}
	if got := s.LitDB(15); got != 12 {
		t.Errorf("LitDB(15) = %v, want 12", got)
	}
}
