package strip_test

import (
	"testing"

	"github.com/onkis/venue-remote-control/internal/strip"
)

// The input-section frames of 30 Dec 2026: ch 25 (Stage 35, mono, a
// mic input) and ch 28 (Ipod, a stereo FOH line input). Each changes
// one thing from the frame before, so settings carry over.
func TestInputReadsTheFields(t *testing.T) {
	layout, font := layout(t), fieldFont(t)
	type want struct {
		stereo, phantomShown bool
		gain, offset, delay  float64 // delay in ms; offset only on stereo
	}
	mono := func(gain, delay float64) want { return want{false, true, gain, 0, delay} }
	stereo := func(offset float64) want { return want{true, false, 1.0, offset, 0} }
	for file, w := range map[string]want{
		"input/base.png":            mono(33.8, 0),
		"input/gain-main.png":       mono(10, 0),
		"input/gain-max.png":        mono(60, 0),
		"input/gain-30.png":         mono(30, 0),
		"input/phantom.png":         mono(10, 0),
		"input/phantom-off.png":     mono(10, 250),
		"input/delay-off-set.png":   mono(10, 8.85),
		"input/delay-on.png":        mono(10, 8.85),
		"input/delay-max.png":       mono(10, 250),
		"input/bus-grp8.png":        mono(10, 250),
		"input/st-base.png":         stereo(0),
		"input/st-offset-plus.png":  stereo(6),
		"input/st-offset-minus.png": stereo(-6),
		"input/st-width-50.png":     stereo(-6),
		"input/st-phase.png":        stereo(-6),
		"inputs-ch28-clear.png":     {true, false, 5.4, 0, 0},
	} {
		img := loadPNG(t, screens+file)
		in := layout.Panel.Input.Read(img, font)
		if in.Stereo != w.stereo || in.HasPhantom != w.phantomShown {
			t.Errorf("%s: stereo %v, 48V shown %v; want %v, %v", file, in.Stereo, in.HasPhantom, w.stereo, w.phantomShown)
		}
		if !in.Gain.OK || in.Gain.Value != w.gain {
			t.Errorf("%s: gain %v (read %v), want %v", file, in.Gain.Value, in.Gain.OK, w.gain)
		}
		if w.stereo && (!in.Offset.OK || in.Offset.Value != w.offset) {
			t.Errorf("%s: offset %v (read %v), want %v", file, in.Offset.Value, in.Offset.OK, w.offset)
		}
		if !in.Delay.OK || in.Delay.Value != w.delay {
			t.Errorf("%s: delay %v ms (read %v), want %v", file, in.Delay.Value, in.Delay.OK, w.delay)
		}
	}
}

func TestInputReadsTheSwitches(t *testing.T) {
	layout, font := layout(t), fieldFont(t)
	type sw struct {
		phantom, pad, phase, delayIn, direct, lr, cmono, stereoPan bool
		groups                                                     [8]bool
	}
	g := func(n ...int) (out [8]bool) {
		for _, i := range n {
			out[i-1] = true
		}
		return
	}
	// ch 25 starts with L-R and direct out on. Delay IN and Ø, once
	// switched in, stay in for the shots after.
	base := sw{lr: true, direct: true}
	with := func(f func(*sw)) sw { s := base; f(&s); return s }
	for file, w := range map[string]sw{
		"input/base.png":          base,
		"input/phantom.png":       with(func(s *sw) { s.phantom = true }),
		"input/pad.png":           with(func(s *sw) { s.pad = true }),
		"input/phase.png":         with(func(s *sw) { s.phase = true }),
		"input/delay-off-set.png": with(func(s *sw) { s.phase = true }),
		"input/delay-on.png":      with(func(s *sw) { s.phase, s.delayIn = true, true }),
		"input/bus-lr-off.png":    with(func(s *sw) { s.phase, s.delayIn, s.lr = true, true, false }),
		"input/bus-cmono.png":     with(func(s *sw) { s.phase, s.delayIn, s.lr, s.cmono = true, true, false, true }),
		"input/bus-grp1.png":      with(func(s *sw) { s.phase, s.delayIn, s.lr, s.groups = true, true, false, g(1) }),
		"input/bus-grp8.png":      with(func(s *sw) { s.phase, s.delayIn, s.lr, s.groups = true, true, false, g(8) }),
		"input/stereo-pan.png":    with(func(s *sw) { s.phase, s.delayIn, s.lr, s.groups, s.stereoPan = true, true, false, g(8), true }),
		"input/phantom-off.png":   with(func(s *sw) { s.phase, s.delayIn, s.lr, s.groups, s.stereoPan = true, true, false, g(8), true }),
		"sends-ch1.png":           {phantom: true, groups: g(2)},
		"input/st-base.png":       {lr: true, direct: true},
		"input/st-phase.png":      {lr: true, direct: true, phase: true},
	} {
		img := loadPNG(t, screens+file)
		in := layout.Panel.Input.Read(img, font)
		got := sw{in.Phantom, in.Pad, in.Phase, in.DelayIn, in.Direct, in.LR, in.CMono, in.StereoPan, in.Groups}
		if got != w {
			t.Errorf("%s:\n got %+v\nwant %+v", file, got, w)
		}
	}
}

func TestInputFeet(t *testing.T) {
	for _, c := range []struct{ ms, ft float64 }{{0, 0}, {250, 282.5}, {10, 11.3}, {4.2, 4.7}} {
		if got := strip.MsToFeet(c.ms); got != c.ft {
			t.Errorf("MsToFeet(%v) = %v, want %v", c.ms, got, c.ft)
		}
	}
	if got := strip.FeetToMs(282.5); got != 250 {
		t.Errorf("FeetToMs(282.5) = %v", got)
	}
}

func TestInputFieldOpen(t *testing.T) {
	l := layout(t).Panel.Input
	for file, want := range map[string]bool{"input/field-gain-open.png": true, "input/base.png": false} {
		if got := strip.FieldOpen(loadPNG(t, screens+file), l.GainRect(false)); got != want {
			t.Errorf("%s: gain field open = %v", file, got)
		}
	}
	for file, want := range map[string]bool{"input/field-delay-open.png": true, "input/delay-max.png": false} {
		if got := strip.FieldOpen(loadPNG(t, screens+file), l.Fields()[3]); got != want {
			t.Errorf("%s: delay field open = %v", file, got)
		}
	}
}

func TestInputReadsPanAndWidth(t *testing.T) {
	layout, font := layout(t), fieldFont(t)
	type want struct{ pan, width float64 }
	for file, w := range map[string]want{
		"input/base.png":                {0, 0},
		"input/pan-left.png":            {-100, 0},
		"input/pan-right.png":           {100, 0},
		"input/st-base.png":             {0, 0},
		"input/st-width-mono.png":       {0, 0},
		"input/st-width-stereo.png":     {0, 100},
		"input/st-width-rwr-stereo.png": {0, -100},
		"input/st-width-50.png":         {0, 50},
	} {
		in := layout.Panel.Input.Read(loadPNG(t, screens+file), font)
		if !in.Pan.OK || in.Pan.Value != w.pan {
			t.Errorf("%s: pan %v (read %v), want %v", file, in.Pan.Value, in.Pan.OK, w.pan)
		}
		if in.Stereo && (!in.Width.OK || in.Width.Value != w.width) {
			t.Errorf("%s: width %v (read %v), want %v", file, in.Width.Value, in.Width.OK, w.width)
		}
	}
}

// The width box of ch 33 (ProToolsStream, stereo) left open for typing,
// from the server's log of 30 Dec 2026: its white border is the box's
// left edge, three columns left of the field.
func TestWidthBoxOpen(t *testing.T) {
	l := layout(t).Panel.Input
	img := loadPNG(t, screens+"input/width-open.png")
	if !strip.FieldOpen(img, l.Fields()[6]) {
		t.Error("the open width box is not seen open")
	}
	if strip.FieldOpen(loadPNG(t, screens+"input/st-width-50.png"), l.Fields()[6]) {
		t.Error("a closed width box is seen open")
	}
}

func TestBalanceBoxOpen(t *testing.T) {
	l := layout(t).Panel.Input
	if !strip.FieldOpen(loadPNG(t, screens+"input/balance-open.png"), l.PanBox(true)) {
		t.Error("the open balance box is not seen open")
	}
	if strip.FieldOpen(loadPNG(t, screens+"input/st-base.png"), l.PanBox(true)) {
		t.Error("a closed balance box is seen open")
	}
}
