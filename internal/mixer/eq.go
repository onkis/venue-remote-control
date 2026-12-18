package mixer

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// EQ and high-pass filter controls of an input channel (spec 44):
//
//	in.N.eq.on, in.N.eq.analog          bool
//	in.N.eq.<band>.gain                 dB
//	in.N.eq.<band>.freq                 Hz
//	in.N.eq.<band>.q
//	in.N.eq.<band>.on                   bool
//	in.N.eq.hi.shelf, in.N.eq.lo.shelf  bool: true is shelf, false is bell
//	in.N.hpf.on                         bool
//	in.N.hpf.freq                       Hz
//
// The gain range is the console graph's. The frequency and Q limits are
// provisional until each band's are read off the console (spec 46).
const (
	EQGainMax = 18.0
	EQFreqMin = 20.0
	EQFreqMax = 20000.0
	// HPFFreqMax is the high-pass filter's highest frequency, read off
	// the console (Mike, 18 Dec 2026).
	HPFFreqMax = 500.0
	EQQMin     = 0.1
	EQQMax     = 10.0
)

// EQBands are the four bands, from the top of the console's EQ block.
var EQBands = []string{"hi", "himid", "lomid", "lo"}

// EQID builds an EQ control id: EQID(6, "hi", "gain") is
// "in.6.eq.hi.gain", and EQID(6, "", "on") is "in.6.eq.on".
func EQID(ch int, band, param string) string {
	id := "in." + strconv.Itoa(ch) + ".eq."
	if band != "" {
		id += band + "."
	}
	return id + param
}

// HPFID builds a high-pass filter control id, such as "in.6.hpf.freq".
func HPFID(ch int, param string) string { return "in." + strconv.Itoa(ch) + ".hpf." + param }

// ParseEQ splits an EQ or high-pass control id. section is "eq" or
// "hpf"; band is "" for the EQ's own switches and for the filter. ok is
// false for any other id.
func ParseEQ(id string) (ch int, section, band, param string, ok bool) {
	p := strings.Split(id, ".")
	if len(p) < 4 || len(p) > 5 || p[0] != "in" {
		return 0, "", "", "", false
	}
	ch, err := strconv.Atoi(p[1])
	if err != nil || ch < 1 || ch > Groups["in"] || strconv.Itoa(ch) != p[1] {
		return 0, "", "", "", false
	}
	switch {
	case len(p) == 4 && p[2] == "hpf" && (p[3] == "on" || p[3] == "freq"):
		return ch, "hpf", "", p[3], true
	case len(p) == 4 && p[2] == "eq" && (p[3] == "on" || p[3] == "analog"):
		return ch, "eq", "", p[3], true
	case len(p) == 5 && p[2] == "eq":
		band, param = p[3], p[4]
		known := false
		for _, b := range EQBands {
			known = known || b == band
		}
		switch param {
		case "gain", "freq", "q", "on":
		case "shelf":
			known = known && (band == "hi" || band == "lo")
		default:
			known = false
		}
		if known {
			return ch, "eq", band, param, true
		}
	}
	return 0, "", "", "", false
}

// checkEQ checks a value for an EQ control whose last part is param, and
// rounds a number as the console shows it.
func checkEQ(id, param string, value any) (any, error) {
	if param == "on" || param == "analog" || param == "shelf" {
		b, ok := value.(bool)
		if !ok {
			return nil, fmt.Errorf("%s: want true or false, got %v", id, value)
		}
		return b, nil
	}
	f, ok := number(value)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil, fmt.Errorf("%s: want a number, got %v", id, value)
	}
	switch param {
	case "gain":
		if f < -EQGainMax || f > EQGainMax {
			return nil, fmt.Errorf("%s: %v dB is outside -%v to +%v", id, f, EQGainMax, EQGainMax)
		}
		return math.Round(f*10) / 10, nil
	case "freq":
		top := EQFreqMax
		if strings.Contains(id, ".hpf.") {
			top = HPFFreqMax
		}
		if f < EQFreqMin || f > top {
			return nil, fmt.Errorf("%s: %v Hz is outside %v to %v", id, f, EQFreqMin, top)
		}
		if f >= 1000 {
			return math.Round(f/10) * 10, nil // shown as 3.48 kHz
		}
		return math.Round(f), nil
	default: // q
		if f < EQQMin || f > EQQMax {
			return nil, fmt.Errorf("%s: Q %v is outside %v to %v", id, f, EQQMin, EQQMax)
		}
		return math.Round(f*100) / 100, nil
	}
}

// demoEQ is the pretend show's EQ for channel ch: the first few channels
// shaped, the rest flat.
func demoEQ(ch int) map[string]any {
	type band struct{ gain, freq, q float64 }
	b := map[string]band{"hi": {0, 8000, 0.7}, "himid": {0, 2500, 1}, "lomid": {0, 400, 1}, "lo": {0, 100, 0.7}}
	hpf, hpfFreq := false, 80.0
	switch ch % 8 {
	case 1: // a kick
		b["lo"], b["lomid"], b["himid"] = band{4, 60, 0.9}, band{-6.5, 350, 1.4}, band{3.5, 4000, 1.2}
	case 2: // a snare
		hpf, hpfFreq = true, 90
		b["lomid"], b["hi"] = band{-3, 500, 2}, band{2.5, 10000, 0.7}
	case 5: // a voice
		hpf, hpfFreq = true, 120
		b["lomid"], b["himid"], b["hi"] = band{-2.5, 250, 1.2}, band{2, 3200, 1}, band{1.5, 12000, 0.7}
	}
	if ch > 8 && ch%8 != 5 {
		b = map[string]band{"hi": {0, 8000, 0.7}, "himid": {0, 2500, 1}, "lomid": {0, 400, 1}, "lo": {0, 100, 0.7}}
		hpf = false
	}
	out := map[string]any{EQID(ch, "", "on"): true, EQID(ch, "", "analog"): false, HPFID(ch, "on"): hpf, HPFID(ch, "freq"): hpfFreq,
		EQID(ch, "hi", "shelf"): true, EQID(ch, "lo", "shelf"): true}
	for name, v := range b {
		out[EQID(ch, name, "gain")], out[EQID(ch, name, "freq")], out[EQID(ch, name, "q")] = v.gain, v.freq, v.q
		out[EQID(ch, name, "on")] = true
	}
	return out
}
