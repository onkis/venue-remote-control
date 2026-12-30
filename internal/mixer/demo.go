package mixer

import (
	"context"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DemoOptions tune a Demo. The zero value works.
type DemoOptions struct {
	// Seed chooses the meter animation. The same seed always gives the
	// same sequence of frames for the same control values.
	Seed uint64
	// Latency is how long each write takes, as on the real console.
	// Zero means DefaultDemoLatency; a negative value means no delay.
	Latency time.Duration
	// MeterEvery is the time between meter frames. Zero means 50 ms,
	// the rate spike 20 measured on the console.
	MeterEvery time.Duration
	// Channels is how many input channels the show uses. Zero means 38,
	// as in the reference show.
	Channels int
}

// DefaultDemoLatency is what a write costs on the real console when the
// channel is already selected: about 0.3 s to type a fader value
// (spike 20). The first write to another channel costs a select more.
const DefaultDemoLatency = 300 * time.Millisecond

// Demo is a pretend console for building and trying the UI with no
// VENUE in the room. It keeps control values and animates meters; it
// does not draw a screen. Writes run one at a time and take Latency
// each, and a newer write to a control replaces one still waiting, as
// in the Hub.
type Demo struct {
	*board
	*meterCast
	opt    DemoOptions
	strips []string // strips with meters, in frame order

	mu       sync.Mutex
	queue    []*demoWrite
	closed   bool
	snapshot int // index into demoSnapshots
	wake     chan struct{}
	stop     chan struct{}
	done     sync.WaitGroup
	seq      uint64 // meter loop only
	stopped  sync.Once
}

type demoWrite struct {
	id    string
	value any
	ctx   context.Context
	done  chan error
}

var _ Mixer = (*Demo)(nil)

// NewDemo starts a Demo. Close stops it.
func NewDemo(opt DemoOptions) *Demo {
	if opt.Latency == 0 {
		opt.Latency = DefaultDemoLatency
	}
	if opt.MeterEvery == 0 {
		opt.MeterEvery = 50 * time.Millisecond
	}
	if opt.Channels == 0 {
		opt.Channels = 38
	}
	opt.Channels = min(opt.Channels, Groups["in"])
	d := &Demo{
		board:     newBoard(),
		meterCast: newMeterCast(),
		opt:       opt,
		wake:      make(chan struct{}, 1),
		stop:      make(chan struct{}),
	}
	d.seed()
	now := time.Now()
	d.setStatus(func(s *Status) {
		*s = Status{Connected: true, Connects: 1, ConnectedAt: now, Page: PageInputs}
	})
	d.done.Add(2)
	go d.writer()
	go d.meterLoop()
	return d
}

// Names for the pretend show. Aux and VCA names are the ones on the
// reference console's screen; channel names are a typical band.
var (
	demoInputs = []string{"Kick", "Snare", "Hat", "Tom 1", "Tom 2", "Floor", "OH L", "OH R",
		"Bass", "Elec 1", "Elec 2", "Acoustic", "Keys L", "Keys R", "Synth", "Tracks",
		"Click", "Lead Vox", "Vox 2", "Vox 3", "Vox 4", "Choir L", "Choir R", "Pastor",
		"Host", "Lectern", "Handheld", "Ipod", "Video L", "Video R", "Room L", "Room R",
		"Spare 33", "Spare 34", "Spare 35", "Talkback", "Stream L", "Stream R"}
	demoFX     = []string{"VoxVrb", "RVerb", "SnrVrb", "SlapDl", "DrmVrb", "Chorus", "Delay", "Plate"}
	demoAux    = []string{"Subs", "VoxVrb", "RVerb", "SnrVrb", "SlapDl", "M-One", "Balcmx", "Keys", "DrumsL", "DrumsR", "Perc", "Stems", "Synth", "RmMcs", "DrmVrb", "RmPstr"}
	demoGroups = []string{"Drums", "Bass", "Guitars", "Keys", "Vocals", "Choir", "Speech", "Playback"}
	demoVCAs   = []string{"Drums", "Bass", "Guitars", "Keys", "Vocals", "Strings", "Speech", "All"}
)

func (d *Demo) seed() {
	add := func(group string, n int, name string, fader float64, mute, meter bool) {
		d.set(ID(group, n, "name"), name, FromConsole)
		d.set(ID(group, n, "fader"), fader, FromConsole)
		d.set(ID(group, n, "mute"), mute, FromConsole)
		if group != "main" {
			d.set(ID(group, n, "solo"), false, FromConsole)
		}
		if group == "in" || group == "fx" {
			d.set(ID(group, n, "pan"), 0.0, FromConsole)
		}
		if meter {
			d.strips = append(d.strips, StripID(group, n))
		}
	}
	for i := 1; i <= d.opt.Channels; i++ {
		name := "Ch " + strconv.Itoa(i)
		if i <= len(demoInputs) {
			name = demoInputs[i-1]
		}
		// A spread of fader positions, and the spare channels muted.
		fader := float64(-(i*7)%13) - 2
		add("in", i, name, fader, i >= 33 && i <= 35, true)
		for id, v := range demoEQ(i) {
			d.set(id, v, FromConsole)
		}
		for id, v := range demoDyn(i) {
			d.set(id, v, FromConsole)
		}
		for id, v := range demoInput(i) {
			d.set(id, v, FromConsole)
		}
		// Aux sends: a varied but repeatable spread, a few of them on.
		for a := 1; a <= Auxes; a++ {
			level, on := FaderOff, (i*5+a*3)%7 == 0
			if (i+a*2)%3 != 0 {
				level = math.Round(float64(-((i*3+a*11)%40))*10+60) / 10
			}
			d.set(SendID(i, a, "level"), level, FromConsole)
			d.set(SendID(i, a, "on"), on && level > FaderOff, FromConsole)
			d.set(SendID(i, a, "pre"), a >= 9 && a <= 14 && i%4 == 0, FromConsole)
		}
	}
	for i, name := range demoFX {
		add("fx", i+1, name, -6, false, true)
	}
	for i, name := range demoAux {
		add("aux", i+1, name, 0, false, true)
	}
	for i, name := range demoGroups {
		add("group", i+1, name, 0, false, true)
	}
	for i, name := range demoVCAs {
		add("vca", i+1, name, 0, false, false) // VCAs have no meter
	}
	add("main", 0, "Main", 0, false, false)
	d.set(SnapshotCurrent, demoSnapshots[0], FromConsole)
	d.set(SelectedControl, "in.1", FromConsole)
	d.strips = append(d.strips, "main.l", "main.r")
}

// Set changes a control after the demo latency.
func (d *Demo) Set(ctx context.Context, id string, value any) error {
	v, err := CheckValue(id, value)
	if err != nil {
		return err
	}
	if id == NamesSweep {
		return nil // the demo's names are always known
	}
	if id == SnapshotStep {
		return d.stepSnapshot(v.(string))
	}
	if id == PageControl {
		// The demo has every strip on every page; only the status changes.
		d.setStatus(func(s *Status) { s.Page = v.(string) })
		return nil
	}
	if id == SelectedControl {
		if _, ok := d.get(v.(string) + ".fader"); !ok {
			return &unknownControl{v.(string)}
		}
		d.set(id, v, FromClient) // a select is quick on the console too
		return nil
	}
	if _, ok := d.get(id); !ok {
		return &unknownControl{id}
	}
	w := &demoWrite{id: id, value: v, ctx: ctx, done: make(chan error, 1)}
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return ErrClosed
	}
	replaced := false
	for i, old := range d.queue {
		if old.id == id {
			d.queue[i] = w
			old.done <- ErrSuperseded
			replaced = true
			break
		}
	}
	if !replaced {
		d.queue = append(d.queue, w)
	}
	d.mu.Unlock()
	select {
	case d.wake <- struct{}{}:
	default:
	}
	select {
	case err := <-w.done:
		return err
	case <-ctx.Done():
		// The writer skips it when it gets there.
		return ctx.Err()
	}
}

// demoSnapshots is the pretend show's snapshot list.
var demoSnapshots = []string{"001 Walk In", "002 Song 1 Key E", "003 Song 2 Key D", "004 Welcome", "005 Song 3 Key G", "006 Message", "007 Response", "008 Walk Out"}

// stepSnapshot moves to the next or previous pretend snapshot. Only
// the name changes: the demo's snapshots hold no mix.
func (d *Demo) stepSnapshot(dir string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return ErrClosed
	}
	at := d.snapshot + 1
	if dir == SnapshotPrev {
		at = d.snapshot - 1
	}
	if at < 0 || at >= len(demoSnapshots) {
		return noSnapshot(dir)
	}
	d.snapshot = at
	d.set(SnapshotCurrent, demoSnapshots[at], FromClient)
	return nil
}

type unknownControl struct{ id string }

func (e *unknownControl) Error() string { return "the show has no control " + e.id }

// writer applies queued writes one at a time, as the console's single
// pointer does.
func (d *Demo) writer() {
	defer d.done.Done()
	for {
		d.mu.Lock()
		var w *demoWrite
		if len(d.queue) > 0 {
			w, d.queue = d.queue[0], d.queue[1:]
		}
		d.mu.Unlock()
		if w == nil {
			select {
			case <-d.stop:
				return
			case <-d.wake:
			}
			continue
		}
		if err := w.ctx.Err(); err != nil {
			w.done <- err
			continue
		}
		if d.opt.Latency > 0 {
			select {
			case <-d.stop:
				w.done <- ErrClosed
				return
			case <-time.After(d.opt.Latency):
			}
		}
		d.set(w.id, w.value, FromClient)
		if ch, section, param, ok := ParseInput(w.id); ok && param == "guess" && w.value == true {
			d.gainGuess(ch)
		} else if ok && section == "direct" && param == "read" {
			d.set(w.id, false, FromConsole) // the level is always known here
		}
		w.done <- nil
	}
}

// Close stops the Demo and fails writes still waiting.
func (d *Demo) Close() {
	d.stopped.Do(func() {
		d.mu.Lock()
		d.closed = true
		left := d.queue
		d.queue = nil
		d.mu.Unlock()
		for _, w := range left {
			w.done <- ErrClosed
		}
		close(d.stop)
		d.done.Wait()
		d.closeSubs()
		d.closeMeters()
	})
}

func (d *Demo) MeterStrips() []string { return append([]string(nil), d.strips...) }

// Writable is nil: the demo accepts every control.
func (d *Demo) Writable() []string { return nil }

// MeterPages is nil: the demo's frames carry every strip.
func (d *Demo) MeterPages() map[string][]string { return nil }

func (d *Demo) meterLoop() {
	defer d.done.Done()
	tick := time.NewTicker(d.opt.MeterEvery)
	defer tick.Stop()
	for {
		select {
		case <-d.stop:
			return
		case <-tick.C:
		}
		d.publishFrame(d.Frame(d.seq))
		d.seq++
	}
}

// peakHold is how many frames a peak line stays up.
const peakHold = 20

// Frame returns meter frame number seq. It depends only on the seed,
// seq and the current control values.
func (d *Demo) Frame(seq uint64) MeterFrame {
	st := d.State().Controls
	n := len(d.strips)
	f := MeterFrame{Seq: seq, At: time.Now().UnixMilli(), Levels: make([]float32, n), Peaks: make([]float32, n), Clip: make([]bool, n)}
	fader := func(strip string) float64 {
		if c, ok := st[strip+".mute"]; ok && c.Value == true {
			return 0
		}
		db, _ := st[strip+".fader"].Value.(float64)
		return Gain(db)
	}
	// levels fills the levels for one moment and returns them.
	levels := func(k uint64) []float64 {
		out := make([]float64, n)
		var mix float64
		for i, strip := range d.strips {
			switch {
			case i < d.opt.Channels:
				// Input meters are before the fader and the mute, as on
				// the console: a muted channel still shows its signal.
				out[i] = d.signal(uint64(i), k)
				post := out[i] * fader(strip)
				mix += post * post
			case strip == "main.l" || strip == "main.r":
				side := 1.0
				if strip == "main.r" {
					side = 0.94
				}
				out[i] = math.Min(1, math.Sqrt(mix)*0.55*side*fader("main"))
			default:
				// Returns and buses: a share of the mix through their fader.
				share := 0.25 + 0.5*hash01(d.opt.Seed, uint64(i), 0)
				out[i] = math.Min(1, math.Sqrt(mix)*share*0.6*fader(strip))
			}
		}
		return out
	}
	now := levels(seq)
	peaks := append([]float64(nil), now...)
	for back := uint64(1); back <= peakHold && back <= seq; back++ {
		for i, v := range levels(seq - back) {
			peaks[i] = math.Max(peaks[i], v)
		}
	}
	for i := range now {
		f.Levels[i], f.Peaks[i] = float32(now[i]), float32(peaks[i])
		f.Clip[i] = peaks[i] >= 0.97
	}
	// The selected channel's gain reduction, from its level and settings.
	if sel, _ := st[SelectedControl].Value.(string); strings.HasPrefix(sel, "in.") {
		for i, strip := range d.strips {
			if strip != sel {
				continue
			}
			ch, _ := strconv.Atoi(strings.TrimPrefix(sel, "in."))
			num := func(proc, param string) float64 { v, _ := st[DynID(ch, proc, param)].Value.(float64); return v }
			on := func(proc string) bool { return st[DynID(ch, proc, "on")].Value == true }
			level := meterDB(now[i])
			m := &DynMeter{Strip: sel}
			if on("comp") {
				m.Comp = math.Round(compGR(level, num("comp", "threshold"), num("comp", "ratio"), num("comp", "knee"))*10) / 10
			}
			if on("gate") {
				m.Gate = math.Round(gateGR(level, num("gate", "threshold"), num("gate", "ratio"), num("gate", "range"))*10) / 10
			}
			f.Dyn = m
		}
	}
	return f
}

// meterScale is the console meter's scale, bar height to dB, as the
// browser's meters.js has it.
var meterScale = [][2]float64{
	{0, -60}, {0.07, -50}, {0.133, -40}, {0.187, -30}, {0.303, -21}, {0.402, -15},
	{0.502, -9}, {0.602, -3}, {0.701, 0}, {0.801, 3}, {0.9, 9}, {1, 15},
}

// meterDB is the level in dB at a meter height, 0 to 1. Nothing is -80.
func meterDB(level float64) float64 {
	if level <= 0 {
		return -80
	}
	for i := 1; i < len(meterScale); i++ {
		if level <= meterScale[i][0] {
			a, b := meterScale[i-1], meterScale[i]
			return a[1] + (level-a[0])/(b[0]-a[0])*(b[1]-a[1])
		}
	}
	return 15
}

// signal is the pretend input level of channel ch at frame k: a steady
// level per channel shaped by a slow swell and a faster pulse. Some
// channels are silent.
func (d *Demo) signal(ch, k uint64) float64 {
	base := hash01(d.opt.Seed, ch, 1)
	if base < 0.25 {
		return 0 // nothing plugged in
	}
	swell := 0.75 + 0.25*math.Sin(float64(k)/(40+60*hash01(d.opt.Seed, ch, 2))+6.28*hash01(d.opt.Seed, ch, 3))
	beat := 8 + uint64(24*hash01(d.opt.Seed, ch, 4))
	pulse := 1 - 0.6*float64(k%beat)/float64(beat) // a hit that decays
	jitter := 0.9 + 0.1*hash01(d.opt.Seed, ch, 100+k)
	return math.Min(1, 0.2+0.7*base) * swell * pulse * jitter
}

// hash01 is a fixed pseudo-random number in [0, 1) for (seed, a, b).
func hash01(seed, a, b uint64) float64 {
	x := seed ^ (a+1)*0x9e3779b97f4a7c15 ^ (b+1)*0xc2b2ae3d27d4eb4f
	x ^= x >> 33
	x *= 0xff51afd7ed558ccd
	x ^= x >> 33
	x *= 0xc4ceb9fe1a85ec53
	x ^= x >> 33
	return float64(x>>11) / float64(1<<53)
}
