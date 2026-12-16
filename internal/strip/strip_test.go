package strip_test

import (
	"image"
	"math"
	"slices"
	"testing"

	"github.com/onkis/venue-remote-control/internal/strip"
)

func parse(t testing.TB, page, file string) []strip.Strip {
	t.Helper()
	return layout(t).Bands[page].Parse(loadPNG(t, screens+file))
}

// where lists the positions of the strips f picks.
func where(strips []strip.Strip, f func(strip.Strip) bool) []int {
	var out []int
	for _, s := range strips {
		if f(s) {
			out = append(out, s.N)
		}
	}
	return out
}

func span(from, to int) []int {
	var out []int
	for i := from; i <= to; i++ {
		out = append(out, i)
	}
	return out
}

func muted(s strip.Strip) bool    { return s.Mute }
func soloed(s strip.Strip) bool   { return s.Solo }
func selected(s strip.Strip) bool { return s.Selected }
func absent(s strip.Strip) bool   { return !s.Present }
func touched(s strip.Strip) bool  { return s.Touched }

func TestInputsReferenceFrame(t *testing.T) {
	// inputs.png: channel 6 ("Hat") selected at -8.1 dB; channels 1–26
	// and a few others muted; the show uses 38 channels.
	strips := parse(t, "inputs", "inputs.png")
	if len(strips) != 56 {
		t.Fatalf("%d strips, want 56 (48 channels and 8 FX returns)", len(strips))
	}
	if got := where(strips, selected); !slices.Equal(got, []int{6}) {
		t.Errorf("selected = %v, want [6]", got)
	}
	if got := where(strips, absent); !slices.Equal(got, span(39, 48)) {
		t.Errorf("absent = %v, want 39–48", got)
	}
	wantMuted := append(append(span(1, 26), 29, 36, 37, 38), span(49, 53)...)
	if got := where(strips, muted); !slices.Equal(got, wantMuted) {
		t.Errorf("muted = %v\n want %v", got, wantMuted)
	}
	if got := where(strips, soloed); got != nil {
		t.Errorf("soloed = %v, want none", got)
	}
	ch6 := strips[5]
	if !ch6.HasFader || math.Abs(ch6.FaderDB-(-8.1)) > ch6.FaderStep {
		t.Errorf("channel 6 fader = %.2f dB (step %.2f), want -8.1 as its box shows", ch6.FaderDB, ch6.FaderStep)
	}
	if s := strips[48]; s.Bank != "fx" || s.Num != 1 || !s.Present || !s.Stereo {
		t.Errorf("strip 49 = %+v, want FX 1, present, stereo", s)
	}
	if s := strips[27]; s.Bank != "in" || s.Num != 28 {
		t.Errorf("strip 28 is %s/%d, want in/28", s.Bank, s.Num)
	}
}

func TestMuteAndSoloOnChannel28(t *testing.T) {
	// Spike 20 toggled mute and solo on channel 28 and saved a frame of
	// each state. The pointer was over the cell in the muted frame.
	for _, tc := range []struct {
		file       string
		mute, solo bool
	}{
		{"inputs-ch28-clear.png", false, false},
		{"inputs-ch28-muted.png", true, false},
		{"inputs-ch28-soloed.png", false, true},
	} {
		strips := parse(t, "inputs", tc.file)
		s := strips[27]
		if s.Mute != tc.mute || s.Solo != tc.solo || !s.Selected {
			t.Errorf("%s: channel 28 mute=%v solo=%v selected=%v, want mute=%v solo=%v selected", tc.file, s.Mute, s.Solo, s.Selected, tc.mute, tc.solo)
		}
		if got := where(strips, soloed); tc.solo != (len(got) == 1) {
			t.Errorf("%s: soloed = %v", tc.file, got)
		}
	}
}

func TestFaderMatchesTheTypedValue(t *testing.T) {
	// Spike 20 typed each value into channel 28's fader box.
	for file, want := range map[string]float64{
		"inputs-ch28-fader12.png":   12,
		"inputs-ch28-fader0.png":    0,
		"inputs-ch28-clear.png":     -2.9,
		"inputs-ch28-fader-10.png":  -10,
		"inputs-ch28-fader-20.png":  -20,
		"inputs-ch28-fader-40.png":  -40,
		"inputs-ch28-fader-90.png":  -90,
		"inputs-ch28-fader-inf.png": math.Inf(-1),
	} {
		s := parse(t, "inputs", file)[27]
		if !s.HasFader {
			t.Errorf("%s: no fader found", file)
			continue
		}
		if math.IsInf(want, -1) {
			if !math.IsInf(s.FaderDB, -1) {
				t.Errorf("%s: fader = %v, want -Inf", file, s.FaderDB)
			}
			continue
		}
		if math.Abs(s.FaderDB-want) > s.FaderStep {
			t.Errorf("%s: fader = %.2f dB, want %v within one pixel (%.2f dB)", file, s.FaderDB, want, s.FaderStep)
		}
	}
}

func TestFaderStepGrowsDownTheTaper(t *testing.T) {
	b := layout(t).Bands["inputs"]
	top, mid, low := b.Step(b.Row(6)), b.Step(b.Row(-10)), b.Step(b.Row(-50))
	if !(top <= 1.01 && mid < 1 && low > 5) {
		t.Errorf("step at +6, -10, -50 dB = %.2f, %.2f, %.2f; want about 1, under 1, and coarse", top, mid, low)
	}
	if !math.IsInf(b.Step(b.InfRow), 1) {
		t.Error("step at minus infinity should be infinite")
	}
}

func TestRowAndDBAreInverse(t *testing.T) {
	b := layout(t).Bands["inputs"]
	for _, p := range b.Taper {
		if got := b.Row(p.DB); got != p.Row {
			t.Errorf("Row(%v) = %d, want %d", p.DB, got, p.Row)
		}
		if got := b.DB(p.Row); got != p.DB {
			t.Errorf("DB(%d) = %v, want %v", p.Row, got, p.DB)
		}
	}
	if b.Row(math.Inf(-1)) != b.InfRow || b.Row(20) != b.Taper[0].Row {
		t.Error("Row does not clamp at the ends of the travel")
	}
}

func TestHeldFaderIsReportedAsTouched(t *testing.T) {
	// Mike held channel 28's fader on the surface at +0.3 dB.
	strips := parse(t, "inputs", "inputs-ch28-held.png")
	if got := where(strips, touched); !slices.Equal(got, []int{28}) {
		t.Errorf("touched = %v, want [28]", got)
	}
	if s := strips[27]; !s.HasFader || math.Abs(s.FaderDB-0.3) > s.FaderStep {
		t.Errorf("held fader = %.2f dB, want +0.3 within one pixel", s.FaderDB)
	}
	// A selected strip at rest is not "touched".
	if got := where(parse(t, "inputs", "inputs-ch28-clear.png"), touched); got != nil {
		t.Errorf("touched at rest = %v, want none", got)
	}
}

func TestMeterShowsSignalOnTheChannelThatWasPlaying(t *testing.T) {
	// The iPod played on channel 28 (stereo) while this frame was taken.
	strips := parse(t, "inputs", "inputs-ch28-clear.png")
	s := strips[27]
	if !s.Stereo || s.Level < 0.3 || s.Level > 0.6 || s.Peak < s.Level || s.Clip {
		t.Errorf("channel 28 meter = level %.2f peak %.2f stereo %v clip %v", s.Level, s.Peak, s.Stereo, s.Clip)
	}
	if q := strips[26]; q.Stereo || q.Level != 0 || !q.HasMeter {
		t.Errorf("channel 27 (mono, silent) = %+v", q)
	}
	for _, s := range strips {
		if s.Level < 0 || s.Level > 1 || s.Peak < s.Level || s.Peak > 1 {
			t.Errorf("strip %d: level %.2f peak %.2f out of range", s.N, s.Level, s.Peak)
		}
	}
}

func TestOutputsBand(t *testing.T) {
	// outputs.png: VCA 6 ("Strings") selected; matrix 5 and 6, VCA 6
	// and 7, and the centre master muted.
	b := layout(t).Bands["outputs"]
	strips := b.Parse(loadPNG(t, screens+"outputs.png"))
	pos := func(name string, num int) int {
		n, ok := b.Find(name, num)
		if !ok {
			t.Fatalf("no %s %d in the outputs band", name, num)
		}
		return n
	}
	if got := where(strips, selected); !slices.Equal(got, []int{pos("vca", 6)}) {
		t.Errorf("selected = %v, want VCA 6", got)
	}
	want := []int{pos("matrix", 5), pos("matrix", 6), pos("vca", 6), pos("vca", 7), pos("lmr", 2)}
	if got := where(strips, muted); !slices.Equal(got, want) {
		t.Errorf("muted = %v, want %v", got, want)
	}
	if got := where(strips, absent); got != nil {
		t.Errorf("absent = %v, want none", got)
	}
	vca := strips[pos("vca", 6)-1]
	if vca.HasMeter || !vca.HasFader {
		t.Errorf("VCA 6 = %+v, want a fader and no meter", vca)
	}
	if main := strips[pos("lmr", 1)-1]; !main.HasMeter || main.Level == 0 || !main.HasFader {
		t.Errorf("main left = %+v, want a meter with signal and a fader", main)
	}
	if n, ok := b.Find("aux", 12); !ok || n != 12 {
		t.Errorf("aux 12 is at %d, want 12", n)
	}
}

func TestPageFromTheLitTab(t *testing.T) {
	l := layout(t)
	for file, want := range map[string]string{
		"inputs.png":          "inputs",
		"channel-presets.png": "inputs",
		"outputs.png":         "outputs",
		"snapshots.png":       "snapshots",
		"filing-load.png":     "filing",
		"load-busy.png":       "filing",
		"patchbay.png":        "patchbay",
		"options.png":         "options",
	} {
		if got := l.Page(loadPNG(t, screens+file)); got != want {
			t.Errorf("%s: page = %q, want %q", file, got, want)
		}
	}
}

func TestSelectedAndClickPoint(t *testing.T) {
	b := layout(t).Bands["inputs"]
	if got := b.Selected(loadPNG(t, screens+"inputs-ch28-clear.png")); got != 28 {
		t.Errorf("Selected = %d, want 28", got)
	}
	clear := loadPNG(t, screens+"inputs-ch28-clear.png")
	if !b.IsSelected(clear, 28) || b.IsSelected(clear, 27) || b.IsSelected(clear, 0) {
		t.Error("IsSelected is wrong for channel 28's frame")
	}
	// Part-way through a change two strips can be marked: paint channel
	// 6's marker onto the frame where 28 is selected.
	both := loadPNG(t, screens+"inputs-ch28-clear.png")
	x6, _ := b.X(6)
	x28, _ := b.X(28)
	both.SetRGBA(x6+6, b.SelectY, both.RGBAAt(x28+6, b.SelectY))
	if got := b.Selected(both); got != 0 {
		t.Errorf("Selected with two markers = %d, want 0 (cannot tell)", got)
	}
	if !b.IsSelected(both, 28) || !b.IsSelected(both, 6) {
		t.Error("IsSelected should see both markers")
	}
	if got := b.Selected(loadPNG(t, screens+"options.png")); got != 0 {
		t.Errorf("Selected on a page with no band = %d, want 0", got)
	}
	// Spike 20 selected channel 30 by clicking (482, 540).
	p, ok := b.ClickPoint(30)
	if !ok || p.X != 482 || p.Y != 540 {
		t.Errorf("ClickPoint(30) = %v, %v", p, ok)
	}
	if _, ok := b.ClickPoint(57); ok {
		t.Error("ClickPoint(57) should not exist")
	}
	if _, ok := b.ClickPoint(0); ok {
		t.Error("ClickPoint(0) should not exist")
	}
}

func TestBandBoundsCoverEveryPixelTheParserReads(t *testing.T) {
	for name, b := range layout(t).Bands {
		r := b.Bounds()
		last, _ := b.X(b.Strips())
		for _, p := range [][2]int{{b.Banks[0].X, b.MeterTop}, {last + b.Pitch, b.FaderBottom}, {last, b.SelectY}} {
			if p[0] < r.Min.X || p[0] > r.Max.X || p[1] < r.Min.Y || p[1] >= r.Max.Y {
				t.Errorf("%s band: point %v is outside its rect %v", name, p, r)
			}
		}
	}
}

func BenchmarkParseBand(b *testing.B) {
	band := layout(b).Bands["inputs"]
	img := loadPNG(b, screens+"inputs-ch28-clear.png")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		band.Parse(img)
	}
}

// Channel 10 on the console, 13 Dec 2026. In the first screen its peak
// line sits at the top of the meter, still yellow: loud, not clipping.
// In the second the console has turned the bar red: clipping.
func TestClipFollowsTheConsolesRedMeter(t *testing.T) {
	hot := parse(t, "inputs", "inputs-ch10-hot.png")[9]
	if hot.Clip || hot.Peak < 0.95 || hot.Level < 0.7 || hot.Level > 0.8 {
		t.Errorf("hot channel = level %.3f peak %.3f clip %v, want a high peak and no clip", hot.Level, hot.Peak, hot.Clip)
	}
	clip := parse(t, "inputs", "inputs-ch10-clip.png")[9]
	if !clip.Clip || clip.Level < 0.9 {
		t.Errorf("clipping channel = level %.3f peak %.3f clip %v", clip.Level, clip.Peak, clip.Clip)
	}
	for _, s := range parse(t, "inputs", "inputs-ch10-clip.png") {
		if s.N != 10 && s.Clip {
			t.Errorf("strip %d reads as clipping", s.N)
		}
	}
}

func TestCapRowAndFaderPoint(t *testing.T) {
	b := strip.Band{Banks: []strip.Bank{{Name: "in", First: 25, Count: 8, X: 401}}, Pitch: 15}
	if p := b.FaderPoint(4, 624); p != image.Pt(452, 635) {
		t.Errorf("FaderPoint = %v, want (452,635)", p)
	}
	if _, _, ok := b.CapRow(image.NewRGBA(image.Rect(0, 0, 10, 10)), 9); ok {
		t.Error("CapRow found a cap on a strip the band does not have")
	}
}
