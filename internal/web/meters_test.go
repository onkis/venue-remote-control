package web

import (
	"bufio"
	"context"
	"encoding/json"
	"image"
	"image/draw"
	"image/png"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/mikeball/venue-remote-control/assets"
	"github.com/mikeball/venue-remote-control/internal/mixer"
	"github.com/mikeball/venue-remote-control/internal/screen"
	"github.com/mikeball/venue-remote-control/internal/vnc"
)

// mmsg is any meter-feed message.
type mmsg struct {
	Type   string              `json:"type"`
	Strips []string            `json:"strips"`
	Seq    uint64              `json:"seq"`
	At     int64               `json:"at"`
	Levels []float32           `json:"levels"`
	Peaks  []float32           `json:"peaks"`
	Clip   []bool              `json:"clip"`
	Reason string              `json:"reason"`
	Page   string              `json:"page"`
	Pages  map[string][]string `json:"pages"`
}

func fastDemo(t *testing.T) *mixer.Demo {
	t.Helper()
	d := mixer.NewDemo(mixer.DemoOptions{Latency: -1, MeterEvery: 5 * time.Millisecond})
	t.Cleanup(d.Close)
	return d
}

func dialMeters(t *testing.T, url string, origin string) *websocket.Conn {
	t.Helper()
	opt := &websocket.DialOptions{}
	if origin != "" {
		opt.HTTPHeader = http.Header{"Origin": {origin}}
	}
	conn, _, err := websocket.Dial(bg, "ws"+strings.TrimPrefix(url, "http")+"/ws/meters", opt)
	if err != nil {
		t.Fatal(err)
	}
	conn.SetReadLimit(1 << 20)
	t.Cleanup(func() { conn.CloseNow() })
	return conn
}

// readMeter reads one message. If it times out the connection is dead:
// the library closes it when a read's context ends.
func readMeter(t *testing.T, conn *websocket.Conn, wait time.Duration) (mmsg, bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(bg, wait)
	defer cancel()
	_, data, err := conn.Read(ctx)
	if err != nil {
		return mmsg{}, false
	}
	var m mmsg
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("bad JSON: %s", data)
	}
	return m, true
}

func mustMeter(t *testing.T, conn *websocket.Conn) mmsg {
	t.Helper()
	m, ok := readMeter(t, conn, 2*time.Second)
	if !ok {
		t.Fatal("no meter message")
	}
	return m
}

func TestAPIMetersReturnsEveryStrip(t *testing.T) {
	s, hs := serve(t, fastDemo(t), Options{})
	eventually(t, "a first frame", func() bool { return s.latest.Load() != nil })
	res, err := http.Get(hs.URL + "/api/meters")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var snap metersSnapshot
	if err := json.NewDecoder(res.Body).Decode(&snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Strips) != 72 || snap.Strips[0] != "in.1" || snap.Strips[71] != "main.r" {
		t.Errorf("strips = %v", snap.Strips)
	}
	if snap.Stale || snap.Frame == nil || len(snap.Frame.Levels) != 72 || len(snap.Frame.Peaks) != 72 || len(snap.Frame.Clip) != 72 {
		t.Errorf("snapshot = %+v", snap)
	}
	if res.Header.Get("Access-Control-Allow-Origin") != "*" || !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
		t.Errorf("headers = %v", res.Header)
	}
	if res, _ := http.Get(hs.URL + "/api/meters?stream=xml"); res.StatusCode != http.StatusBadRequest {
		t.Errorf("unknown stream gave %d", res.StatusCode)
	}
}

func TestSSEDeliversHeaderThenFramesInOrder(t *testing.T) {
	s, hs := serve(t, fastDemo(t), Options{})
	ctx, cancel := context.WithCancel(bg)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", hs.URL+"/api/meters?stream=sse", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	var event string
	var last uint64
	frames, header := 0, false
	for frames < 10 && sc.Scan() {
		line := sc.Text()
		if name, ok := strings.CutPrefix(line, "event: "); ok {
			event = name
			continue
		}
		data, ok := strings.CutPrefix(line, "data: ")
		if !ok {
			continue
		}
		var m mmsg
		if err := json.Unmarshal([]byte(data), &m); err != nil {
			t.Fatalf("bad data line: %s", data)
		}
		if m.Type != event {
			t.Errorf("event %q carries type %q", event, m.Type)
		}
		switch {
		case !header && m.Type == "meters":
			if len(m.Strips) != 72 {
				t.Errorf("header lists %d strips", len(m.Strips))
			}
			header = true
			continue
		case !header:
			t.Fatalf("first event is %q, want meters", m.Type)
		case m.Type != "frame":
			t.Fatalf("unexpected event %q", m.Type)
		}
		if frames > 0 && m.Seq <= last {
			t.Errorf("frame %d came after %d", m.Seq, last)
		}
		last = m.Seq
		if len(m.Levels) != 72 {
			t.Errorf("frame has %d levels", len(m.Levels))
		}
		frames++
	}
	if frames < 10 {
		t.Fatalf("only %d frames: %v", frames, sc.Err())
	}
	cancel()
	eventually(t, "the stream to be released", func() bool { return s.MeterClients() == 0 })
}

func TestWSMetersSendsTheHeaderFirstAndAllowsAnyOrigin(t *testing.T) {
	s, hs := serve(t, fastDemo(t), Options{})
	conn := dialMeters(t, hs.URL, "https://overlay.example")
	if m := mustMeter(t, conn); m.Type != "meters" || len(m.Strips) != 72 {
		t.Fatalf("first message = %+v", m)
	}
	var last uint64
	for i := 0; i < 10; i++ {
		m := mustMeter(t, conn)
		if m.Type != "frame" || len(m.Levels) != 72 || m.At == 0 {
			t.Fatalf("message %d = %+v", i, m)
		}
		if i > 0 && m.Seq <= last {
			t.Errorf("frame %d came after %d", m.Seq, last)
		}
		last = m.Seq
	}
	conn.Close(websocket.StatusNormalClosure, "")
	eventually(t, "the stream to be released", func() bool { return s.MeterClients() == 0 })
}

func TestMeterStreamSaysStaleAndResumes(t *testing.T) {
	f := newFake()
	s, hs := serve(t, f, Options{})
	conn := dialMeters(t, hs.URL, "")
	if m := mustMeter(t, conn); m.Type != "meters" {
		t.Fatalf("first = %+v", m)
	}
	eventually(t, "the stream to subscribe", func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return len(f.meters) == 2 // the stream and the server's own tracker
	})
	f.emitFrame(mixer.MeterFrame{Seq: 1, Levels: []float32{0.5, 0}, Peaks: []float32{0.6, 0}, Clip: []bool{false, false}})
	if m := mustMeter(t, conn); m.Type != "frame" || m.Seq != 1 || m.Levels[0] != 0.5 {
		t.Fatalf("frame = %+v", m)
	}

	f.emit(mixer.Event{Status: &mixer.Status{Connected: true, Connects: 1, Page: "filing"}})
	if m := mustMeter(t, conn); m.Type != "stale" || m.Reason != "console is on the filing page" {
		t.Fatalf("after the page changed: %+v", m)
	}
	// The same reason is not repeated; a new one is sent.
	f.emit(mixer.Event{Status: &mixer.Status{Connected: true, Connects: 1, Page: "filing", Error: "x"}})
	f.emit(mixer.Event{Status: &mixer.Status{Connected: false, Connects: 1}})
	if m := mustMeter(t, conn); m.Type != "stale" || m.Reason != "console not connected" {
		t.Fatalf("after the connection dropped: %+v", m)
	}
	var snap metersSnapshot
	res, err := http.Get(hs.URL + "/api/meters")
	if err != nil {
		t.Fatal(err)
	}
	json.NewDecoder(res.Body).Decode(&snap)
	res.Body.Close()
	if !snap.Stale || snap.StaleReason != "console not connected" || snap.Frame != nil {
		t.Errorf("snapshot while stale = %+v, want stale and no frame", snap)
	}

	f.emit(mixer.Event{Status: &mixer.Status{Connected: true, Connects: 2, Page: mixer.PageInputs}})
	f.emitFrame(mixer.MeterFrame{Seq: 2, Levels: []float32{0.1, 0}, Peaks: []float32{0.1, 0}, Clip: []bool{false, false}})
	if m := mustMeter(t, conn); m.Type != "frame" || m.Seq != 2 {
		t.Fatalf("after returning: %+v", m)
	}
	_ = s
}

func TestMeterStreamStartsWithStaleWhenTheConsoleIsDown(t *testing.T) {
	f := newFake()
	f.state.Status = mixer.Status{}
	_, hs := serve(t, f, Options{})
	conn := dialMeters(t, hs.URL, "")
	mustMeter(t, conn)
	if m := mustMeter(t, conn); m.Type != "stale" || m.Reason != "console not connected" {
		t.Errorf("second message = %+v", m)
	}
}

// The real read path, end to end: recorded console screens through the
// hub and parser to /ws/meters.

type recorded struct{ d *screen.DryRun }

func (r recorded) Session(context.Context) (mixer.Session, error) { return r.d, nil }
func (r recorded) Connects() int                                  { return 1 }

func loadScreen(t *testing.T, name string) *image.RGBA {
	t.Helper()
	f, err := os.Open("../../testdata/screens/3.1.1.286/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(src.Bounds())
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
	return img
}

func TestRecordedConsoleScreensReachTheMeterFeed(t *testing.T) {
	layout, err := assets.Layout("3.1.1.286")
	if err != nil {
		t.Fatal(err)
	}
	inputs := loadScreen(t, "inputs.png")
	want := layout.Bands[mixer.PageInputs].Parse(inputs)
	d := screen.NewDryRun(loadScreen(t, "inputs-ch28-clear.png"), loadScreen(t, "options.png"), inputs, loadScreen(t, "outputs.png"))
	d.AdvanceOnKey(vnc.KeyF2)
	live, err := mixer.NewLive(recorded{d}, layout, mixer.Options{PollWait: 2 * time.Millisecond, RestoreAfter: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(live.Close)
	_, hs := serve(t, live, Options{})
	eventually(t, "the first screen to be read", func() bool { return live.State().Status.Page == mixer.PageInputs })
	conn := dialMeters(t, hs.URL, "")
	if m := mustMeter(t, conn); m.Type != "meters" || len(m.Strips) != 99 || len(m.Pages["inputs"]) != 56 || len(m.Pages["outputs"]) != 43 {
		t.Fatalf("header: %d strips, pages %v", len(m.Strips), m.Pages)
	}
	show := func(page string) {
		t.Helper()
		if err := live.Do(bg, mixer.Command{Name: page, Priority: mixer.Write, Run: func(tn *mixer.Turn) error { return tn.ShowPage(page) }}); err != nil {
			t.Fatal(err)
		}
	}

	show("options")
	for {
		m := mustMeter(t, conn) // frames from the first screen may come first
		if m.Type == "stale" {
			if m.Reason != "console is on the options page" {
				t.Errorf("reason = %q", m.Reason)
			}
			break
		}
	}
	time.Sleep(60 * time.Millisecond) // time for a wrong frame to be sent

	// The next message must be the frame read from the third screen: a
	// frame sent while Options was showing would arrive first and not match.
	show("inputs")
	m := mustMeter(t, conn)
	if m.Type != "frame" || m.Page != "inputs" {
		t.Fatalf("after returning: %+v", m)
	}
	for i, s := range want {
		if m.Levels[i] != float32(s.Level) || m.Peaks[i] != float32(s.Peak) || m.Clip[i] != s.Clip {
			t.Errorf("strip %d: feed %v/%v, parser %v/%v", i+1, m.Levels[i], m.Peaks[i], s.Level, s.Peak)
		}
	}
	// The control socket carries what the band shows, and refuses sets
	// to strips that cannot be written yet.
	c := dial(t, hs)
	st := c.greet()
	if st.Controls["in.6.fader"].Value != -8.1 || st.Controls["in.6.fader"].From != mixer.FromConsole {
		t.Errorf("in.6.fader = %+v, want -8.1 read from the console", st.Controls["in.6.fader"])
	}
	c.set(1, "main.mute", true)
	if m := c.until("a reply", func(m msg) bool { return m.Seq == 1 }); m.Type != "error" || !strings.Contains(m.Message, "not built") {
		t.Errorf("set on the real console: %+v", m)
	}

	// A client asks for the Outputs page: F2 is pressed and output
	// meters arrive.
	c.set(2, "console.page", "outputs")
	if m := c.until("a reply", func(m msg) bool { return m.Seq == 2 }); m.Type != "ack" || m.Value != "outputs" {
		t.Fatalf("page change: %+v", m)
	}
	for m = mustMeter(t, conn); m.Type != "frame" || m.Page != "outputs"; m = mustMeter(t, conn) {
	}
	if a := d.Actions(); a[len(a)-1].Kind != "key" || a[len(a)-1].Key != vnc.KeyF2 {
		t.Errorf("last action = %+v, want F2", a[len(a)-1])
	}
	c.set(3, "console.page", "filing")
	if m := c.until("a reply", func(m msg) bool { return m.Seq == 3 }); m.Type != "error" {
		t.Errorf("a page with no strips: %+v", m)
	}
}

// While frames are stopped nothing else is sent, so a quiet socket gets
// pings: a browser can then tell a dead connection from a paused console.
func TestQuietSocketsGetPings(t *testing.T) {
	f := newFake()
	_, hs := serve(t, f, Options{Heartbeat: 30 * time.Millisecond})
	conn := dialMeters(t, hs.URL, "")
	if m := mustMeter(t, conn); m.Type != "meters" {
		t.Fatalf("first = %+v", m)
	}
	for i := 0; i < 2; i++ {
		if m := mustMeter(t, conn); m.Type != "ping" {
			t.Fatalf("quiet meter socket sent %+v, want a ping", m)
		}
	}
	c := dial(t, hs)
	c.next() // hello
	c.next() // state
	for i := 0; i < 2; i++ {
		if m := c.next(); m.Type != "ping" {
			t.Fatalf("quiet control socket sent %+v, want a ping", m)
		}
	}
}

func TestMeterFramesStandInForPings(t *testing.T) {
	_, hs := serve(t, fastDemo(t), Options{Heartbeat: 60 * time.Millisecond}) // a frame every 5 ms
	conn := dialMeters(t, hs.URL, "")
	for deadline := time.Now().Add(400 * time.Millisecond); time.Now().Before(deadline); {
		if m := mustMeter(t, conn); m.Type == "ping" {
			t.Fatal("a ping was sent while frames were flowing")
		}
	}
}
