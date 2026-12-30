package mixer

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Mixer is what the web layer talks to. The Demo implements it now; the
// real console implements it once writes exist (spec 30).
type Mixer interface {
	// State returns a copy of every known control and the status.
	State() State
	// Subscribe returns a stream of changes to State.
	Subscribe() (<-chan Event, func())
	// Set changes one control and returns once the console has it.
	// It returns ErrSuperseded if a newer Set for the same control
	// replaced this one before it started.
	Set(ctx context.Context, id string, value any) error
	// Writable lists the strip groups ("in", "fx", ...) whose faders,
	// mutes and solos Set can change. Nil means every control.
	Writable() []string
	// MeterStrips lists the strips that have meters, in the order
	// every MeterFrame uses.
	MeterStrips() []string
	// MeterPages says which strips can be read on each console page.
	// A frame's Page names the entry that is live in it. It is nil for
	// a mixer whose frames always carry every strip.
	MeterPages() map[string][]string
	// SubscribeMeters returns a stream of meter frames. A subscriber
	// that is slow misses frames; it is never disconnected for it.
	SubscribeMeters() (<-chan MeterFrame, func())
	Close()
}

// MeterFrame is one reading of every meter. Levels, Peaks and Clip are
// indexed like MeterStrips.
type MeterFrame struct {
	Seq uint64 `json:"seq"`
	// Page is the console page the frame was read from. Only the
	// strips MeterPages lists for it are live; the rest are 0. Empty
	// means every strip is live.
	Page   string    `json:"page,omitempty"`
	At     int64     `json:"at"`     // Unix milliseconds
	Levels []float32 `json:"levels"` // bar height, 0 to 1
	Peaks  []float32 `json:"peaks"`  // peak-hold line, 0 to 1
	Clip   []bool    `json:"clip"`
	// Dyn is the selected input channel's gain reduction (specs 49 and
	// 50), absent when no input channel's panel is read.
	Dyn *DynMeter `json:"dyn,omitempty"`
}

// Control ids are "<group>.<number>.<parameter>", such as "in.6.fader"
// or "fx.2.solo". The main mix has no number: "main.fader".
//
// A fader value is in dB, from FaderMin to FaderMax, or FaderOff for
// minus infinity. Pan runs from -100 (left) to 100 (right). Mute and
// solo are bools. Name is text and cannot be set.
const (
	FaderMax = 12.0
	FaderMin = -90.0
	// FaderOff stands for minus infinity. It is the number that makes
	// the console show -INF when typed into a fader box (spike 20), and
	// unlike an infinity it survives JSON.
	FaderOff = -150.0

	PanLeft  = -100.0
	PanRight = 100.0
)

// Groups maps each strip group to how many strips it can have.
var Groups = map[string]int{"in": 48, "fx": 8, "aux": 16, "pq": 8, "matrix": 8, "group": 8, "vca": 8, "main": 0}

// Auxes is how many aux sends an input channel has.
const Auxes = 16

// SendID builds the id of one part of a channel's send to an aux, such
// as "in.6.send.3.level". The parts are "level" (dB, as a fader), "on"
// and "pre" (bools).
func SendID(ch, aux int, part string) string {
	return "in." + strconv.Itoa(ch) + ".send." + strconv.Itoa(aux) + "." + part
}

// ParseSend splits a send control id. ok is false for any other id.
func ParseSend(id string) (ch, aux int, part string, ok bool) {
	p := strings.Split(id, ".")
	if len(p) != 5 || p[0] != "in" || p[2] != "send" {
		return 0, 0, "", false
	}
	ch, err1 := strconv.Atoi(p[1])
	aux, err2 := strconv.Atoi(p[3])
	if err1 != nil || err2 != nil || ch < 1 || ch > Groups["in"] || aux < 1 || aux > Auxes ||
		strconv.Itoa(ch) != p[1] || strconv.Itoa(aux) != p[3] {
		return 0, 0, "", false
	}
	switch p[4] {
	case "level", "on", "pre":
		return ch, aux, p[4], true
	}
	return 0, 0, "", false
}

// PageControl is the control for the console page on screen. Its value
// is PageInputs or PageOutputs. Setting it changes what the operator at
// the console sees.
const PageControl = "console.page"

// SelectedControl is the control for the strip selected on the console.
// Its value is a strip id such as "in.6", or "" when no strip of the
// page on screen is marked. Setting it selects that strip, which the
// operator at the console sees (spec 42).
const SelectedControl = "console.selected"

// checkStrip reports whether v names a numbered strip, such as "in.6".
func checkStrip(v any) (string, bool) {
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	group, num, _, err := ParseID(s + ".fader")
	return s, err == nil && num > 0 && StripID(group, num) == s
}

// ID builds a control id. Use num 0 for the main mix.
func ID(group string, num int, param string) string {
	if num == 0 {
		return group + "." + param
	}
	return group + "." + strconv.Itoa(num) + "." + param
}

// StripID builds a strip id such as "in.6" or "main".
func StripID(group string, num int) string {
	if num == 0 {
		return group
	}
	return group + "." + strconv.Itoa(num)
}

// ParseID splits a control id into its parts.
func ParseID(id string) (group string, num int, param string, err error) {
	parts := strings.Split(id, ".")
	bad := fmt.Errorf("unknown control %q", id)
	switch len(parts) {
	case 2:
		group, param = parts[0], parts[1]
	case 3:
		group, param = parts[0], parts[2]
		if num, err = strconv.Atoi(parts[1]); err != nil || num < 1 || strconv.Itoa(num) != parts[1] {
			return "", 0, "", bad
		}
	default:
		return "", 0, "", bad
	}
	limit, ok := Groups[group]
	if !ok || num > limit || (num == 0) != (limit == 0) {
		return "", 0, "", bad
	}
	switch param {
	case "fader", "mute", "solo", "pan", "name":
	default:
		return "", 0, "", bad
	}
	if param == "pan" && group != "in" && group != "fx" {
		return "", 0, "", bad
	}
	if param == "solo" && group == "main" {
		return "", 0, "", bad
	}
	return group, num, param, nil
}

// ErrReadOnly is returned for a control that can be read but not set.
var ErrReadOnly = errors.New("control is read-only")

// CheckValue checks a value a client wants to set, and returns it in
// the form State stores: a float64 or a bool. Fader values below
// FaderMin become FaderOff.
func CheckValue(id string, value any) (any, error) {
	if id == NamesSweep {
		if value != true {
			return nil, fmt.Errorf("%s: want true", id)
		}
		return true, nil
	}
	if id == SnapshotStep {
		if value != SnapshotNext && value != SnapshotPrev {
			return nil, fmt.Errorf("%s: want %q or %q, got %v", id, SnapshotNext, SnapshotPrev, value)
		}
		return value, nil
	}
	if id == SnapshotCurrent {
		return nil, fmt.Errorf("%s: %w", id, ErrReadOnly)
	}
	if id == PageControl {
		if value != PageInputs && value != PageOutputs {
			return nil, fmt.Errorf("%s: want %q or %q, got %v", id, PageInputs, PageOutputs, value)
		}
		return value, nil
	}
	if id == SelectedControl {
		s, ok := checkStrip(value)
		if !ok {
			return nil, fmt.Errorf("%s: want a strip such as \"in.6\", got %v", id, value)
		}
		return s, nil
	}
	if _, _, _, param, ok := ParseEQ(id); ok {
		return checkEQ(id, param, value)
	}
	if _, proc, param, ok := ParseDyn(id); ok {
		return checkDyn(id, proc, param, value)
	}
	if ch, section, param, ok := ParseInput(id); ok {
		return checkInput(id, ch, section, param, value)
	}
	_, _, param, ok := ParseSend(id)
	switch {
	case ok && param == "level":
		param = "fader" // the same range and rounding
	case ok:
		param = "mute" // a bool
	default:
		var err error
		if _, _, param, err = ParseID(id); err != nil {
			return nil, err
		}
	}
	switch param {
	case "name":
		return nil, fmt.Errorf("%s: %w", id, ErrReadOnly)
	case "mute", "solo":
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
	if param == "pan" {
		if f < PanLeft || f > PanRight {
			return nil, fmt.Errorf("%s: pan %v is outside %v to %v", id, f, PanLeft, PanRight)
		}
		return math.Round(f), nil
	}
	if f > FaderMax {
		return nil, fmt.Errorf("%s: %v dB is above the fader's top, %+v dB", id, f, FaderMax)
	}
	if f < FaderMin {
		return FaderOff, nil
	}
	return math.Round(f*10) / 10, nil // the console shows tenths of a dB
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	}
	return 0, false
}

// Gain converts a fader value in dB to a linear gain.
func Gain(db float64) float64 {
	if db <= FaderOff {
		return 0
	}
	return math.Pow(10, db/20)
}
