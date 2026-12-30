package mixer

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// The built-in dynamics of an input channel (specs 49 and 50). proc is
// "comp" (the Compressor/Limiter) or "gate" (the Expander/Gate):
//
//	in.N.<proc>.on                 bool
//	in.N.<proc>.threshold          dB
//	in.N.<proc>.ratio              x:1 (100 is a limiter, or a gate)
//	in.N.<proc>.attack             ms
//	in.N.<proc>.release            ms
//	in.N.comp.knee                 0 (hard) to 100 (soft)
//	in.N.comp.gain                 dB, make-up
//	in.N.gate.hold                 ms
//	in.N.gate.range                dB
//	in.N.<proc>.key.on             bool: the side-chain key in circuit
//	in.N.<proc>.key.hpf.on         bool
//	in.N.<proc>.key.hpf.freq       Hz
//	in.N.<proc>.key.lpf.on         bool
//	in.N.<proc>.key.lpf.freq       Hz
//	in.N.gate.key.source           text: the key's source ("Self")
//
// Ranges and defaults are the Profile Guide's (chapter 16).

// DynRange is one dynamics number's limits and default.
type DynRange struct{ Min, Max, Default float64 }

// DynRanges gives each number of each processor, keyed "comp.threshold",
// "gate.key.hpf.freq" and so on.
var DynRanges = map[string]DynRange{
	"comp.threshold":    {-40, 20, 0},
	"comp.ratio":        {1.25, 100, 2},
	"comp.attack":       {0.1, 200, 10},
	"comp.release":      {10, 4000, 100},
	"comp.knee":         {0, 100, 0},
	"comp.gain":         {-40, 20, 0},
	"comp.key.hpf.freq": {10, 20000, 10},
	"comp.key.lpf.freq": {10, 20000, 20000},
	"gate.threshold":    {-60, 20, 0},
	"gate.ratio":        {1.25, 100, 100},
	"gate.attack":       {0.02, 500, 1},
	"gate.release":      {10, 4000, 250},
	"gate.hold":         {10, 4000, 100},
	"gate.range":        {-80, 0, -20},
	"gate.key.hpf.freq": {10, 20000, 10},
	"gate.key.lpf.freq": {10, 20000, 20000},
}

// dynSwitches are each processor's switches, after the processor.
// LISTEN (the key on the solo bus) is left out: it is for someone at
// the console (Mike, 2026-12-30).
var dynSwitches = []string{"on", "key.on", "key.hpf.on", "key.lpf.on"}

// DynID builds a dynamics control id: DynID(6, "comp", "key.hpf.freq") is
// "in.6.comp.key.hpf.freq".
func DynID(ch int, proc, param string) string {
	return "in." + strconv.Itoa(ch) + "." + proc + "." + param
}

// KeyTabID is the control that says which processor's side-chain the
// console shows: "comp" (the C/L Sidechain tab) or "gate" (E/G). Only
// the shown one is read on the console; setting this brings the other
// tab to the front.
func KeyTabID(ch int) string { return "in." + strconv.Itoa(ch) + ".key.tab" }

// ParseDyn splits a dynamics control id. param is everything after the
// processor ("threshold", "key.hpf.freq"); KeyTabID gives proc "key"
// and param "tab". ok is false for any other id.
func ParseDyn(id string) (ch int, proc, param string, ok bool) {
	p := strings.SplitN(id, ".", 4)
	if len(p) != 4 || p[0] != "in" || (p[2] != "comp" && p[2] != "gate" && id != "in."+p[1]+".key.tab") {
		return 0, "", "", false
	}
	ch, err := strconv.Atoi(p[1])
	if err != nil || ch < 1 || ch > Groups["in"] || strconv.Itoa(ch) != p[1] {
		return 0, "", "", false
	}
	proc, param = p[2], p[3]
	if proc == "key" {
		return ch, proc, param, true
	}
	if _, known := DynRanges[proc+"."+param]; known || isDynSwitch(param) || (proc == "gate" && param == "key.source") {
		return ch, proc, param, true
	}
	return 0, "", "", false
}

func isDynSwitch(param string) bool {
	for _, s := range dynSwitches {
		if s == param {
			return true
		}
	}
	return false
}

// checkDyn checks a value for a dynamics control, and rounds a number as
// the console shows it.
func checkDyn(id, proc, param string, value any) (any, error) {
	if proc == "key" {
		if value != "comp" && value != "gate" {
			return nil, fmt.Errorf("%s: want \"comp\" or \"gate\", got %v", id, value)
		}
		return value, nil
	}
	if param == "key.source" {
		return nil, fmt.Errorf("%s: %w", id, ErrReadOnly)
	}
	if isDynSwitch(param) {
		b, ok := value.(bool)
		if !ok {
			return nil, fmt.Errorf("%s: want true or false, got %v", id, value)
		}
		return b, nil
	}
	r := DynRanges[proc+"."+param]
	f, ok := number(value)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil, fmt.Errorf("%s: want a number, got %v", id, value)
	}
	if f < r.Min || f > r.Max {
		return nil, fmt.Errorf("%s: %v is outside %v to %v", id, f, r.Min, r.Max)
	}
	switch param {
	case "threshold", "gain", "range":
		return math.Round(f*10) / 10, nil
	case "knee":
		return math.Round(f), nil
	}
	return math.Min(r.Max, math.Max(r.Min, dynStep(param, f))), nil
}

// dynStep rounds a time or ratio to what the console takes when it is
// typed: attack to whole microseconds, release and hold to whole
// milliseconds (typing 66.5 gives "66.0 ms"; 2026-12-30), and every
// value to the three figures the console shows.
func dynStep(param string, f float64) float64 {
	switch param {
	case "attack":
		return sig3(math.Round(f*1000)) / 1000
	case "release", "hold":
		return sig3(math.Round(f))
	}
	return sig3(f)
}

// sig3 rounds to three significant figures, as the console shows times,
// ratios and frequencies ("1.33 ms", "12.6:1", "4.97 kHz").
func sig3(f float64) float64 {
	if f == 0 {
		return 0
	}
	p := math.Pow(10, 2-math.Floor(math.Log10(math.Abs(f))))
	return math.Round(f*p) / p
}

// demoDyn is the pretend show's dynamics for channel ch: the defaults,
// with the vocals, kick and snare compressed and the toms gated.
func demoDyn(ch int) map[string]any {
	out := map[string]any{}
	for key, r := range DynRanges {
		proc, param, _ := strings.Cut(key, ".")
		out[DynID(ch, proc, param)] = r.Default
	}
	for _, proc := range []string{"comp", "gate"} {
		for _, s := range dynSwitches {
			out[DynID(ch, proc, s)] = false
		}
	}
	out[DynID(ch, "gate", "key.source")] = "Self"
	out[KeyTabID(ch)] = "comp"
	switch {
	case ch == 1 || ch == 2: // kick, snare
		out[DynID(ch, "comp", "on")] = true
		out[DynID(ch, "comp", "threshold")] = -18.0
		out[DynID(ch, "comp", "ratio")] = 4.0
		out[DynID(ch, "comp", "attack")] = 5.0
		out[DynID(ch, "comp", "release")] = 120.0
		out[DynID(ch, "comp", "gain")] = 3.0
	case ch >= 4 && ch <= 6: // toms
		out[DynID(ch, "gate", "on")] = true
		out[DynID(ch, "gate", "threshold")] = -35.0
		out[DynID(ch, "gate", "hold")] = 80.0
		out[DynID(ch, "gate", "key.hpf.on")] = true
		out[DynID(ch, "gate", "key.hpf.freq")] = 120.0
	case ch >= 17 && ch <= 20: // vocals
		out[DynID(ch, "comp", "on")] = true
		out[DynID(ch, "comp", "threshold")] = -22.0
		out[DynID(ch, "comp", "ratio")] = 3.0
		out[DynID(ch, "comp", "knee")] = 40.0
		out[DynID(ch, "comp", "gain")] = 4.0
		out[DynID(ch, "comp", "key.hpf.on")] = true
		out[DynID(ch, "comp", "key.hpf.freq")] = 150.0
	}
	return out
}

// DynMeter is the selected channel's gain reduction, for the meter feed
// (specs 49 and 50): dB, 0 when nothing is reduced.
type DynMeter struct {
	Strip string  `json:"strip"`
	Comp  float64 `json:"comp"`
	Gate  float64 `json:"gate"`
}

// compGR is a static compressor's gain reduction, in dB, for a signal at
// level dB: the same hard-knee curve the browser draws, softened over a
// knee width of knee/5 dB.
func compGR(level, threshold, ratio, knee float64) float64 {
	w := knee / 5
	over := level - threshold
	switch {
	case 2*over <= -w:
		return 0
	case w > 0 && 2*math.Abs(over) < w:
		x := over + w/2
		return (1 - 1/ratio) * x * x / (2 * w)
	}
	return over * (1 - 1/ratio)
}

// gateGR is an expander/gate's gain reduction, in dB, for a signal at
// level dB, no deeper than -rng.
func gateGR(level, threshold, ratio, rng float64) float64 {
	under := threshold - level
	if under <= 0 {
		return 0
	}
	return math.Min(-rng, under*(ratio-1))
}
