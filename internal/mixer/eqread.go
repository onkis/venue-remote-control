package mixer

import (
	"image"
	"maps"
	"strconv"
	"strings"

	"github.com/onkis/venue-remote-control/internal/strip"
)

// eqReader is the state of reading the EQ block and the high-pass
// filter of the selected channel's panel (spec 44). Owner goroutine
// only.
type eqReader struct {
	sel       string         // the strip the last reading belongs to
	last      map[string]any // that reading, by control id
	published bool           // last has already been published for sel
}

// readsEQ reports whether selecting strip id shows an EQ block this
// program reads: input channels only.
func (l *Live) readsEQ(id string) bool {
	return l.layout.Panel.EQ.Present() && l.fieldFont != nil && l.nameFont != nil && strings.HasPrefix(id, "in.")
}

// readEQ reads the EQ block and the high-pass filter once the name
// reader trusts the panel to belong to the selected channel, and
// publishes a reading it has seen on two frames running, as readSends
// does. A field that cannot be read (open for typing, covered, or not
// shown in analog mode) keeps the value it had.
func (l *Live) readEQ(t *Turn, page string, img *image.RGBA) {
	r := &l.eq
	id := l.name.sel
	if page != PageInputs || !l.name.done || !l.readsEQ(id) {
		r.sel, r.last, r.published = "", nil, false
		return
	}
	ch, _ := strconv.Atoi(strings.TrimPrefix(id, "in."))
	panel := l.layout.Panel
	got := eqControls(ch, panel.EQ.Read(img, l.fieldFont), panel.HPF.Read(img, l.fieldFont))
	if id != r.sel || !maps.Equal(got, r.last) {
		r.sel, r.last, r.published = id, got, false
		t.Revisit()
		return
	}
	if r.published {
		return
	}
	r.published = true
	for cid, v := range got {
		t.Set(cid, v, FromConsole)
	}
}

// eqControls lists what a reading of the panel says, by control id.
func eqControls(ch int, eq strip.EQ, hpf strip.HPF) map[string]any {
	out := map[string]any{
		EQID(ch, "", "on"):     eq.On,
		EQID(ch, "", "analog"): eq.Analog,
		HPFID(ch, "on"):        hpf.On,
	}
	number := func(id string, n strip.Number) {
		if n.OK {
			out[id] = n.Value
		}
	}
	number(HPFID(ch, "freq"), hpf.Freq)
	for name, b := range eq.Bands {
		out[EQID(ch, name, "on")] = b.On
		number(EQID(ch, name, "gain"), b.Gain)
		number(EQID(ch, name, "q"), b.Q)
		number(EQID(ch, name, "freq"), b.Freq)
		if b.ShelfOK {
			out[EQID(ch, name, "shelf")] = b.Shelf
		}
	}
	return out
}
