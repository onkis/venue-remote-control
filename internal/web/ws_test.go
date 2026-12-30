package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/onkis/venue-remote-control/internal/mixer"
)

var bg = context.Background()

// msg is any server message, loosely decoded.
type msg struct {
	Type       string                   `json:"type"`
	Protocol   int                      `json:"protocol"`
	Version    string                   `json:"version"`
	Demo       bool                     `json:"demo"`
	Seq        int64                    `json:"seq"`
	ID         string                   `json:"id"`
	Value      any                      `json:"value"`
	Superseded bool                     `json:"superseded"`
	Message    string                   `json:"message"`
	Status     statusBody               `json:"status"`
	Controls   map[string]mixer.Control `json:"controls"`
	Changes    []mixer.Control          `json:"changes"`
}

type wsClient struct {
	t    *testing.T
	conn *websocket.Conn
}

func serve(t *testing.T, m mixer.Mixer, opt Options) (*Server, *httptest.Server) {
	t.Helper()
	if opt.Heartbeat == 0 {
		opt.Heartbeat = -1 // off, so tests see only the messages they cause
	}
	s := New(m, opt)
	hs := httptest.NewServer(s.Handler())
	t.Cleanup(func() { s.Close(); hs.Close() })
	return s, hs
}

func dial(t *testing.T, hs *httptest.Server) *wsClient {
	t.Helper()
	conn, _, err := websocket.Dial(bg, "ws"+strings.TrimPrefix(hs.URL, "http")+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	conn.SetReadLimit(1 << 20)
	t.Cleanup(func() { conn.CloseNow() })
	return &wsClient{t, conn}
}

// next reads one message, or fails after a second.
func (c *wsClient) next() msg {
	c.t.Helper()
	m, err := c.read(time.Second)
	if err != nil {
		c.t.Fatalf("no message: %v", err)
	}
	return m
}

func (c *wsClient) read(wait time.Duration) (msg, error) {
	ctx, cancel := context.WithTimeout(bg, wait)
	defer cancel()
	_, data, err := c.conn.Read(ctx)
	if err != nil {
		return msg{}, err
	}
	var m msg
	if err := json.Unmarshal(data, &m); err != nil {
		c.t.Fatalf("bad JSON from server: %s", data)
	}
	return m, nil
}

// until reads messages until one satisfies ok.
func (c *wsClient) until(what string, ok func(msg) bool) msg {
	c.t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		m, err := c.read(time.Until(deadline))
		if err != nil {
			break
		}
		if ok(m) {
			return m
		}
	}
	c.t.Fatalf("never received %s", what)
	return msg{}
}

func (c *wsClient) send(v any) {
	c.t.Helper()
	b, _ := json.Marshal(v)
	if err := c.conn.Write(bg, websocket.MessageText, b); err != nil {
		c.t.Fatal(err)
	}
}

func (c *wsClient) set(seq int, id string, value any) {
	c.t.Helper()
	c.send(map[string]any{"type": "set", "seq": seq, "id": id, "value": value})
}

// greet reads hello and state.
func (c *wsClient) greet() msg {
	c.t.Helper()
	if m := c.next(); m.Type != "hello" {
		c.t.Fatalf("first message is %q, want hello", m.Type)
	}
	m := c.next()
	if m.Type != "state" {
		c.t.Fatalf("second message is %q, want state", m.Type)
	}
	return m
}

func demo(t *testing.T, latency time.Duration) *mixer.Demo {
	t.Helper()
	d := mixer.NewDemo(mixer.DemoOptions{Latency: latency})
	t.Cleanup(d.Close)
	return d
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

// fakeMixer is a Mixer the test drives by hand.
type fakeMixer struct {
	writable []string
	mu       sync.Mutex
	state    mixer.State
	subs     map[chan mixer.Event]bool
	setErr   error
	sets     []mixer.Control
	meters   map[chan mixer.MeterFrame]bool
}

func newFake() *fakeMixer {
	return &fakeMixer{
		subs:   map[chan mixer.Event]bool{},
		meters: map[chan mixer.MeterFrame]bool{},
		state: mixer.State{
			Status:   mixer.Status{Connected: true, Connects: 1, Page: mixer.PageInputs},
			Controls: map[string]mixer.Control{"in.6.fader": {ID: "in.6.fader", Value: -8.1, From: mixer.FromConsole}},
		},
	}
}

func (f *fakeMixer) State() mixer.State {
	f.mu.Lock()
	defer f.mu.Unlock()
	st := mixer.State{Status: f.state.Status, Controls: map[string]mixer.Control{}}
	for k, v := range f.state.Controls {
		st.Controls[k] = v
	}
	return st
}

func (f *fakeMixer) Subscribe() (<-chan mixer.Event, func()) {
	ch := make(chan mixer.Event, 64)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.subs[ch] = true
	return ch, func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		delete(f.subs, ch)
	}
}

func (f *fakeMixer) emit(ev mixer.Event) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if ev.Status != nil {
		f.state.Status = *ev.Status
	}
	for i := range ev.Changes {
		if ev.Changes[i].At.IsZero() {
			ev.Changes[i].At = time.Now() // as a real mixer stamps them
		}
	}
	for _, c := range ev.Changes {
		f.state.Controls[c.ID] = c
	}
	for ch := range f.subs {
		ch <- ev
	}
}

func (f *fakeMixer) Set(_ context.Context, id string, value any) error {
	f.mu.Lock()
	err := f.setErr
	f.sets = append(f.sets, mixer.Control{ID: id, Value: value})
	f.mu.Unlock()
	if err != nil {
		return err
	}
	f.emit(mixer.Event{Changes: []mixer.Control{{ID: id, Value: value, From: mixer.FromClient}}})
	return nil
}

func (f *fakeMixer) MeterStrips() []string           { return []string{"in.1", "in.2"} }
func (f *fakeMixer) Writable() []string              { return f.writable }
func (f *fakeMixer) MeterPages() map[string][]string { return nil }

func (f *fakeMixer) SubscribeMeters() (<-chan mixer.MeterFrame, func()) {
	ch := make(chan mixer.MeterFrame, 16)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.meters[ch] = true
	return ch, func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		delete(f.meters, ch)
	}
}

func (f *fakeMixer) emitFrame(fr mixer.MeterFrame) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for ch := range f.meters {
		ch <- fr
	}
}

func (f *fakeMixer) Close() {}

func TestStaticFilesAreServed(t *testing.T) {
	_, hs := serve(t, demo(t, -1), Options{})
	for path, want := range map[string]struct{ ctype, contains string }{
		"/":                                 {"text/html", "<title>VENUE mixer</title>"},
		"/style.css":                        {"text/css", "--meter-green"},
		"/app.js":                           {"text/javascript", "MeterBridge"},
		"/ws.js":                            {"text/javascript", "WebSocket"},
		"/userbank.js":                      {"text/javascript", "export function pick"},
		"/meters.js":                        {"text/javascript", "export function ease"},
		"/meters.test.js":                   {"text/javascript", "export function run"},
		"/test.html":                        {"text/html", "meters.test.js"},
		"/debug.html":                       {"text/html", "debug"},
		"/manifest.webmanifest":             {"application/manifest+json", "fullscreen"},
		"/fonts/barlow-condensed-600.woff2": {"font/woff2", "wOF2"},
		"/fonts/barlow-condensed-500.woff2": {"font/woff2", "wOF2"},
		"/fonts/inter.woff2":                {"font/woff2", "wOF2"},
		"/fonts/OFL-Barlow.txt":             {"text/plain", "SIL Open Font License"},
		"/fonts/OFL-Inter.txt":              {"text/plain", "SIL Open Font License"},
		"/icon-180.png":                     {"image/png", "PNG"},
		"/icon-512.png":                     {"image/png", "PNG"},
	} {
		res, err := http.Get(hs.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 200 || !strings.Contains(string(b), want.contains) {
			t.Errorf("GET %s = %d, %d bytes, without %q", path, res.StatusCode, len(b), want.contains)
		}
		if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, want.ctype) {
			t.Errorf("GET %s: content type %q, want %s", path, ct, want.ctype)
		}
		if cc := res.Header.Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("GET %s: Cache-Control %q", path, cc)
		}
	}
	if res, _ := http.Get(hs.URL + "/nothing.js"); res.StatusCode != 404 {
		t.Errorf("a missing file gave %d", res.StatusCode)
	}
}

// The page must work with no internet: nothing may be loaded from
// another host.
func TestStaticFilesLoadNothingFromOtherHosts(t *testing.T) {
	entries, err := staticFiles.ReadDir("static")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !(strings.HasSuffix(name, ".html") || strings.HasSuffix(name, ".css") || strings.HasSuffix(name, ".js")) {
			continue
		}
		b, _ := staticFiles.ReadFile("static/" + name)
		for _, bad := range []string{"http://", "https://", "//fonts.", "//cdn."} {
			for _, line := range strings.Split(string(b), "\n") {
				if strings.Contains(line, bad) && !strings.Contains(line, `"https:"`) {
					t.Errorf("%s refers to another host: %s", name, strings.TrimSpace(line))
				}
			}
		}
	}
}

// TestJS runs the browser unit tests under node, when node is installed.
// Without node, open /test.html in a browser instead.
func TestJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed; open /test.html in a browser to run these")
	}
	script := `import { run } from "./static/meters.test.js";
const results = run();
for (const r of results) console.log((r.error ? "FAIL " : "ok   ") + r.name + (r.error ? ": " + r.error : ""));
if (results.length === 0 || results.some((r) => r.error)) process.exit(1);`
	cmd := exec.Command(node, "--input-type=module", "-e", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("JS tests failed: %v\n%s", err, out)
	}
	t.Logf("\n%s", out)
}

func TestHelloThenState(t *testing.T) {
	_, hs := serve(t, demo(t, -1), Options{Demo: true, Version: "3.1.1.286"})
	c := dial(t, hs)
	hello := c.next()
	if hello.Type != "hello" || hello.Protocol != Protocol || !hello.Demo || hello.Version != "3.1.1.286" {
		t.Errorf("hello = %+v", hello)
	}
	st := c.next()
	if st.Type != "state" || len(st.Controls) != 363+38*16*3+38*24+38*22+38*26 || !st.Status.Connected || st.Status.Stale {
		t.Errorf("state: type %q, %d controls, status %+v", st.Type, len(st.Controls), st.Status)
	}
	if got := st.Controls["in.28.name"].Value; got != "Ipod" {
		t.Errorf("in.28.name = %v", got)
	}
}

func TestSetReachesTheMixerAndIsAcked(t *testing.T) {
	d := demo(t, 20*time.Millisecond)
	_, hs := serve(t, d, Options{})
	c := dial(t, hs)
	c.greet()
	c.set(7, "in.6.fader", -3.14)
	ack := c.until("the ack", func(m msg) bool { return m.Type == "ack" })
	if ack.Seq != 7 || ack.ID != "in.6.fader" || ack.Value != -3.1 || ack.Superseded {
		t.Errorf("ack = %+v, want seq 7 and the stored value -3.1", ack)
	}
	if got := d.State().Controls["in.6.fader"].Value; got != -3.1 {
		t.Errorf("mixer has %v", got)
	}
}

func TestBadMessagesGetAnErrorAndTheConnectionStays(t *testing.T) {
	f := newFake()
	_, hs := serve(t, f, Options{})
	c := dial(t, hs)
	c.greet()

	c.set(1, "in.6.fader", 99.0)
	if m := c.next(); m.Type != "error" || m.Seq != 1 || !strings.Contains(m.Message, "above") {
		t.Errorf("fader too high: %+v", m)
	}
	c.set(2, "in.6.name", "Kick")
	if m := c.next(); m.Type != "error" || m.Seq != 2 || !strings.Contains(m.Message, "read-only") {
		t.Errorf("read-only: %+v", m)
	}
	c.send(map[string]any{"type": "reboot", "seq": 3})
	if m := c.next(); m.Type != "error" || m.Seq != 3 {
		t.Errorf("unknown type: %+v", m)
	}
	if err := c.conn.Write(bg, websocket.MessageText, []byte("{not json")); err != nil {
		t.Fatal(err)
	}
	if m := c.next(); m.Type != "error" {
		t.Errorf("bad JSON: %+v", m)
	}
	if len(f.sets) != 0 {
		t.Errorf("bad requests reached the mixer: %+v", f.sets)
	}

	f.setErr = errors.New("the screen did not respond to 3 clicks")
	c.set(4, "in.6.mute", true)
	if m := c.next(); m.Type != "error" || m.Seq != 4 || m.ID != "in.6.mute" || !strings.Contains(m.Message, "did not respond") {
		t.Errorf("mixer error: %+v", m)
	}
	f.setErr = nil
	c.set(5, "in.6.mute", true)
	c.until("an ack after the errors", func(m msg) bool { return m.Type == "ack" && m.Seq == 5 })
}

func TestOneClientSetsAndAnotherSeesTheChange(t *testing.T) {
	_, hs := serve(t, demo(t, 10*time.Millisecond), Options{})
	a, b := dial(t, hs), dial(t, hs)
	a.greet()
	b.greet()
	a.set(1, "in.6.fader", -12.0)
	m := b.until("the change", func(m msg) bool { return m.Type == "change" })
	if len(m.Changes) != 1 || m.Changes[0].ID != "in.6.fader" || m.Changes[0].Value != -12.0 || m.Changes[0].From != mixer.FromClient {
		t.Errorf("change = %+v", m.Changes)
	}
}

func TestEchoHoldKeepsOtherValuesFromTheClientThatSet(t *testing.T) {
	f := newFake()
	const hold = 150 * time.Millisecond
	_, hs := serve(t, f, Options{EchoHold: hold})
	a, b := dial(t, hs), dial(t, hs)
	a.greet()
	b.greet()

	a.set(1, "in.6.fader", -5.0)
	a.until("the ack", func(m msg) bool { return m.Type == "ack" })
	start := time.Now()
	// The console reads back a slightly different value, and another
	// control changes too.
	f.emit(mixer.Event{Changes: []mixer.Control{
		{ID: "in.6.fader", Value: -5.6, From: mixer.FromConsole},
		{ID: "in.7.mute", Value: true, From: mixer.FromConsole},
	}})

	// The other client gets both at once.
	got := map[string]any{}
	for len(got) < 2 {
		for _, ch := range b.until("changes", func(m msg) bool { return m.Type == "change" }).Changes {
			got[ch.ID] = ch.Value
		}
	}
	if got["in.6.fader"] != -5.6 || got["in.7.mute"] != true {
		t.Errorf("other client saw %v", got)
	}

	// The setter gets the other control now and its own after the hold.
	first := a.until("a change", func(m msg) bool { return m.Type == "change" })
	if len(first.Changes) != 1 || first.Changes[0].ID != "in.7.mute" {
		t.Fatalf("setter's first change = %+v, want only in.7.mute", first.Changes)
	}
	late := a.until("the held change", func(m msg) bool { return m.Type == "change" })
	if waited := time.Since(start); waited < hold-20*time.Millisecond {
		t.Errorf("held change arrived after %v, before the %v hold ended", waited, hold)
	}
	if len(late.Changes) != 1 || late.Changes[0].ID != "in.6.fader" || late.Changes[0].Value != -5.6 {
		t.Errorf("held change = %+v, want the console's -5.6", late.Changes)
	}
}

func TestNoOlderValueArrivesAfterTheAckOfTheFinalSet(t *testing.T) {
	// A drag against a slow console: several sets, most superseded.
	// Whatever the timing, once the client has the ack of its last set
	// it must never be sent a different value for that control, or the
	// fader would jump back.
	d := demo(t, 60*time.Millisecond)
	_, hs := serve(t, d, Options{EchoHold: 100 * time.Millisecond})
	c := dial(t, hs)
	c.greet()
	const last = 20
	for i := 1; i <= last; i++ {
		c.set(i, "in.6.fader", -float64(i))
		time.Sleep(15 * time.Millisecond)
	}
	acked := false
	deadline := time.Now().Add(600 * time.Millisecond)
	for time.Now().Before(deadline) {
		m, err := c.read(time.Until(deadline))
		if err != nil {
			break
		}
		if m.Type == "ack" && m.Seq == last {
			if m.Value != -float64(last) {
				t.Fatalf("final ack = %+v", m)
			}
			acked = true
		}
		if m.Type == "change" && acked {
			for _, ch := range m.Changes {
				if ch.ID == "in.6.fader" && ch.Value != -float64(last) {
					t.Errorf("after the final ack the client was sent %v", ch.Value)
				}
			}
		}
	}
	if !acked {
		t.Fatal("the final set was never acked")
	}
}

func TestReadOnlyServerRefusesSetsButNotThePage(t *testing.T) {
	d := demo(t, -1)
	_, hs := serve(t, d, Options{ReadOnly: true})
	c := dial(t, hs)
	ctx, cancel := context.WithTimeout(bg, time.Second)
	defer cancel()
	_, raw, err := c.conn.Read(ctx)
	if err != nil || !strings.Contains(string(raw), `"read_only":true`) {
		t.Fatalf("hello = %s, %v", raw, err)
	}
	c.set(1, "in.6.mute", true)
	if m := c.until("the refusal", func(m msg) bool { return m.Type == "error" }); m.Seq != 1 || !strings.Contains(m.Message, "read-only") {
		t.Errorf("reply = %+v", m)
	}
	if v := d.State().Controls["in.6.mute"].Value; v != false {
		t.Errorf("the mute changed to %v", v)
	}
	c.set(2, mixer.PageControl, mixer.PageOutputs)
	if m := c.until("the page ack", func(m msg) bool { return m.Type == "ack" }); m.Seq != 2 {
		t.Errorf("page reply = %+v", m)
	}
}

func TestHelloListsWhatCanBeWritten(t *testing.T) {
	f := newFake()
	f.writable = []string{"in", "fx"}
	_, hs := serve(t, f, Options{})
	c := dial(t, hs)
	ctx, cancel := context.WithTimeout(bg, time.Second)
	defer cancel()
	_, raw, err := c.conn.Read(ctx)
	if err != nil || !strings.Contains(string(raw), `"writable":["in","fx"]`) {
		t.Errorf("hello = %s, %v", raw, err)
	}
}

func TestSupersededSetIsAckedAsSuperseded(t *testing.T) {
	_, hs := serve(t, demo(t, 80*time.Millisecond), Options{})
	c := dial(t, hs)
	c.greet()
	c.set(1, "in.9.mute", true) // occupies the console
	time.Sleep(20 * time.Millisecond)
	c.set(2, "in.6.fader", -1.0)
	time.Sleep(20 * time.Millisecond)
	c.set(3, "in.6.fader", -2.0)
	acks := map[int64]msg{}
	for len(acks) < 3 {
		m := c.until("acks", func(m msg) bool { return m.Type == "ack" || m.Type == "error" })
		acks[m.Seq] = m
	}
	if !acks[2].Superseded || acks[2].Type != "ack" {
		t.Errorf("older set: %+v, want a superseded ack", acks[2])
	}
	if acks[3].Superseded || acks[3].Value != -2.0 || acks[1].Superseded {
		t.Errorf("acks = %+v", acks)
	}
}

func TestStatusChangesAndStateIsResentAfterAReconnect(t *testing.T) {
	f := newFake()
	_, hs := serve(t, f, Options{})
	c := dial(t, hs)
	c.greet()

	f.emit(mixer.Event{Status: &mixer.Status{Connected: false, Connects: 1, Page: ""}})
	if m := c.next(); m.Type != "status" || m.Status.Connected || !m.Status.Stale || m.Status.StaleReason != "console not connected" {
		t.Errorf("status = %+v", m)
	}
	f.emit(mixer.Event{Status: &mixer.Status{Connected: true, Connects: 1, Page: "filing"}})
	if m := c.next(); m.Type != "status" || !m.Status.Stale || !strings.Contains(m.Status.StaleReason, "filing") {
		t.Errorf("status = %+v", m)
	}
	f.emit(mixer.Event{Status: &mixer.Status{Connected: true, Connects: 2, Page: mixer.PageInputs}})
	if m := c.next(); m.Type != "status" || m.Status.Stale {
		t.Errorf("status = %+v", m)
	}
	if m := c.next(); m.Type != "state" || len(m.Controls) != 1 || m.Status.Connects != 2 {
		t.Errorf("after a reconnect: %+v, want the full state again", m)
	}
}

func TestClientThatStopsReadingIsDroppedAndTheMixerKeepsRunning(t *testing.T) {
	d := demo(t, -1)
	s, hs := serve(t, d, Options{WriteTimeout: 100 * time.Millisecond})
	stuck := dial(t, hs) // never reads
	_ = stuck
	eventually(t, "the client to connect", func() bool { return s.Clients() == 1 })

	on := false
	eventually(t, "the stuck client to be dropped", func() bool {
		for i := 0; i < 500; i++ {
			on = !on
			if err := d.Set(bg, "in.1.mute", on); err != nil {
				t.Fatal(err)
			}
		}
		return s.Clients() == 0
	})

	// The mixer still works and a new client is served.
	c := dial(t, hs)
	c.greet()
	c.set(1, "in.2.mute", true)
	c.until("an ack", func(m msg) bool { return m.Type == "ack" && m.Seq == 1 })
}

func TestCloseDisconnectsClients(t *testing.T) {
	s, hs := serve(t, demo(t, -1), Options{})
	c := dial(t, hs)
	c.greet()
	s.Close()
	_, err := c.read(2 * time.Second)
	if websocket.CloseStatus(err) != websocket.StatusGoingAway {
		t.Errorf("read after Close: %v, want a going-away close", err)
	}
	eventually(t, "the client count to reach 0", func() bool { return s.Clients() == 0 })
}

func TestClientDisconnectIsNoticed(t *testing.T) {
	s, hs := serve(t, demo(t, -1), Options{})
	c := dial(t, hs)
	c.greet()
	c.conn.Close(websocket.StatusNormalClosure, "")
	eventually(t, "the client count to reach 0", func() bool { return s.Clients() == 0 })
}

func TestAPageFromAnotherOriginCannotConnect(t *testing.T) {
	s, hs := serve(t, demo(t, -1), Options{})
	_, res, err := websocket.Dial(bg, "ws"+strings.TrimPrefix(hs.URL, "http")+"/ws", &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": {"https://elsewhere.example"}},
	})
	if err == nil || res == nil || res.StatusCode != http.StatusForbidden {
		t.Errorf("cross-origin dial: err %v, response %v; want 403", err, res)
	}
	if s.Clients() != 0 {
		t.Error("a cross-origin client was counted")
	}
}

func TestTimingReportsEachSet(t *testing.T) {
	got := make(chan Timing, 4)
	_, hs := serve(t, demo(t, 30*time.Millisecond), Options{Timing: func(e Timing) { got <- e }})
	c := dial(t, hs)
	c.greet()
	data, _ := json.Marshal(map[string]any{"type": "set", "seq": 7, "id": "in.6.fader", "value": -3.0, "wait_ms": 42, "rtt_seq": 6, "rtt_ms": 310})
	if err := c.conn.Write(bg, websocket.MessageText, data); err != nil {
		t.Fatal(err)
	}
	select {
	case e := <-got:
		if e.Seq != 7 || e.ID != "in.6.fader" || e.Result != "ok" || e.BrowserWaitMS != 42 || e.RTTSeq != 6 || e.RTTMS != 310 || e.ServerMS < 25 {
			t.Errorf("timing = %+v", e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no timing entry")
	}
}

func TestStatusCarriesNameSweepProgressAndSweepCanBeAsked(t *testing.T) {
	f := newFake()
	_, hs := serve(t, f, Options{})
	c := dial(t, hs)
	c.greet()
	data, _ := json.Marshal(map[string]any{"type": "set", "seq": 3, "id": mixer.NamesSweep, "value": true})
	if err := c.conn.Write(bg, websocket.MessageText, data); err != nil {
		t.Fatal(err)
	}
	if m := c.until("the ack", func(m msg) bool { return m.Seq == 3 }); m.Type != "ack" {
		t.Errorf("reply = %+v", m)
	}
	body, _ := json.Marshal(statusBody{Status: mixer.Status{Connected: true, Page: mixer.PageInputs, NamesDone: 12, NamesTotal: 46}})
	if !strings.Contains(string(body), `"names_done":12`) || !strings.Contains(string(body), `"names_total":46`) {
		t.Errorf("status = %s", body)
	}
}

func TestSnapshotStepRecallsAndReportsTheName(t *testing.T) {
	d := demo(t, -1)
	_, hs := serve(t, d, Options{Demo: true})
	c := dial(t, hs)
	c.greet()
	c.set(1, mixer.SnapshotStep, mixer.SnapshotNext)
	var acked, named bool
	c.until("the ack and the new name", func(m msg) bool {
		if m.Type == "ack" && m.Seq == 1 {
			acked = true
		}
		for _, ch := range m.Changes {
			if ch.ID == mixer.SnapshotCurrent && ch.Value == "002 Song 1 Key E" {
				named = true
			}
		}
		return acked && named
	})
	c.set(2, mixer.SnapshotStep, "first")
	if m := c.until("the refusal", func(m msg) bool { return m.Type == "error" }); m.Seq != 2 {
		t.Errorf("reply = %+v", m)
	}

	_, ro := serve(t, d, Options{ReadOnly: true})
	c2 := dial(t, ro)
	c2.greet()
	c2.set(3, mixer.SnapshotStep, mixer.SnapshotNext)
	if m := c2.until("the read-only refusal", func(m msg) bool { return m.Type == "error" }); !strings.Contains(m.Message, "read-only") {
		t.Errorf("reply = %+v", m)
	}
}
