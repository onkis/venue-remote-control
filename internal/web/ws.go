package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/onkis/venue-remote-control/internal/mixer"
)

// Messages on /ws are JSON objects with a "type".
//
// Server to client:
//
//	hello   first message: protocol version, console version, demo flag
//	state   every control and the status; sent after hello and again
//	        each time the console connection comes back
//	change  one or more controls changed
//	status  the connection or the page on screen changed
//	ack     the set with this seq was written, or superseded by a
//	        newer set for the same control
//	error   the set with this seq failed, or a message was not understood
//
// Client to server:
//
//	set     change one control: id, value, and a seq the client chooses.
//	        The id "console.page" with "inputs" or "outputs" changes
//	        the page on the console's own screen.
//	        The id "snapshot.step" with "next" or "prev" recalls the
//	        snapshot after or before the last recalled one. The control
//	        "snapshot.current" holds its number and name.

type helloMsg struct {
	Type     string `json:"type"`
	Protocol int    `json:"protocol"`
	Version  string `json:"version,omitempty"`
	Demo     bool   `json:"demo"`
	ReadOnly bool   `json:"read_only"`
	// Writable lists the strip groups whose controls can be changed.
	// Absent means all of them (unless read_only).
	Writable []string `json:"writable,omitempty"`
	// EchoHoldMS tells the client how long its own sets shield a
	// control from other values.
	EchoHoldMS int64 `json:"echo_hold_ms"`
}

type statusBody struct {
	mixer.Status
	Stale       bool   `json:"stale"`
	StaleReason string `json:"stale_reason,omitempty"`
}

type stateMsg struct {
	Type     string                   `json:"type"`
	Status   statusBody               `json:"status"`
	Controls map[string]mixer.Control `json:"controls"`
}

type changeMsg struct {
	Type    string          `json:"type"`
	Changes []mixer.Control `json:"changes"`
}

type statusMsg struct {
	Type   string     `json:"type"`
	Status statusBody `json:"status"`
}

type clientMsg struct {
	Type  string `json:"type"`
	Seq   int64  `json:"seq"`
	ID    string `json:"id"`
	Value any    `json:"value"`
	// Optional, for latency logging (Options.Timing): how long the
	// value waited in the browser before it was sent, and the round
	// trip the browser measured for an earlier set.
	WaitMS float64 `json:"wait_ms,omitempty"`
	RTTSeq int64   `json:"rtt_seq,omitempty"`
	RTTMS  float64 `json:"rtt_ms,omitempty"`
}

// Timing is one client set, timed. All durations are milliseconds.
type Timing struct {
	Time   time.Time `json:"time"` // when the server received the set
	Client int64     `json:"client"`
	Seq    int64     `json:"seq"`
	ID     string    `json:"id"`
	Value  any       `json:"value"`
	Result string    `json:"result"` // ok, superseded, or error: ...
	// BrowserWaitMS is how long the value sat in the browser between
	// the finger producing it and the send (the send throttle).
	BrowserWaitMS float64 `json:"browser_wait_ms"`
	// ServerMS is from receiving the set to having its answer.
	ServerMS float64 `json:"server_ms"`
	// QueueMS is the part of ServerMS spent waiting for the console to
	// be free; RunMS the part spent changing it; Steps break RunMS down.
	QueueMS float64           `json:"queue_ms"`
	RunMS   float64           `json:"run_ms"`
	Steps   []mixer.TraceStep `json:"steps,omitempty"`
	// RTTSeq and RTTMS are the browser's own measurement of an earlier
	// set: from sending it to receiving its answer. RTTMS minus that
	// set's ServerMS is network and browser time.
	RTTSeq int64   `json:"rtt_seq,omitempty"`
	RTTMS  float64 `json:"rtt_ms,omitempty"`
}

type replyMsg struct {
	Type       string `json:"type"` // ack or error
	Seq        int64  `json:"seq"`
	ID         string `json:"id,omitempty"`
	Value      any    `json:"value,omitempty"`      // ack: the value as stored
	Superseded bool   `json:"superseded,omitempty"` // ack: a newer set replaced this one
	Message    string `json:"message,omitempty"`    // error
}

func body(s mixer.Status) statusBody {
	stale, why := s.Stale()
	return statusBody{Status: s, Stale: stale, StaleReason: why}
}

// maxMessage is the largest message a client may send. A set is under
// 100 bytes.
const maxMessage = 4096

// replyBuffer is how many replies may wait for a client.
const replyBuffer = 64

type client struct {
	id     int64
	s      *Server
	conn   *websocket.Conn
	ctx    context.Context
	cancel context.CancelFunc
	out    chan replyMsg

	mu    sync.Mutex
	holds map[string]*hold
	// floors holds, per control, when this client's last set was
	// acknowledged. A change stamped at or before that is older than
	// what the ack told the client, so it is not sent: otherwise a
	// value kept back during a drag could arrive after the ack of the
	// final value and make the fader jump back for a moment.
	floors map[string]time.Time
}

// hold shields one control from incoming values after the client set it.
type hold struct {
	until   time.Time
	pending *mixer.Control // the newest value kept back, if any
}

func (s *Server) serveWS(w http.ResponseWriter, r *http.Request) {
	// Accept refuses a browser page from another origin, so a web page
	// elsewhere cannot drive the console through a visitor's browser.
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(maxMessage)
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	c := &client{id: s.nextID.Add(1), s: s, conn: conn, ctx: ctx, cancel: cancel, out: make(chan replyMsg, replyBuffer), holds: map[string]*hold{}, floors: map[string]time.Time{}}

	s.clients.Add(1)
	defer s.clients.Add(-1)
	s.opt.Logf("client %s connected", r.RemoteAddr)
	why := c.run()
	s.opt.Logf("client %s disconnected: %s", r.RemoteAddr, why)
}

// run serves one client and returns why it ended.
func (c *client) run() string {
	// Subscribe before reading State, so no change falls in between.
	events, unsubscribe := c.s.mixer.Subscribe()
	defer unsubscribe()
	st := c.s.mixer.State()
	connects := st.Status.Connects

	hello := helloMsg{Type: "hello", Protocol: Protocol, Version: c.s.opt.Version, Demo: c.s.opt.Demo, ReadOnly: c.s.opt.ReadOnly, Writable: c.s.mixer.Writable(), EchoHoldMS: c.s.opt.EchoHold.Milliseconds()}
	if err := c.send(hello); err != nil {
		return err.Error()
	}
	if err := c.send(stateMsg{Type: "state", Status: body(st.Status), Controls: st.Controls}); err != nil {
		return err.Error()
	}
	go c.read()

	flush := time.NewTicker(min(c.s.opt.EchoHold/4+time.Millisecond, 100*time.Millisecond))
	defer flush.Stop()
	beat, stopBeat := c.s.heartbeat()
	defer stopBeat()
	for {
		var err error
		select {
		case <-beat:
			err = c.send(pingMsg{Type: "ping"})
		case <-c.ctx.Done():
			if c.s.ctx.Err() != nil {
				c.conn.Close(websocket.StatusGoingAway, "server closing")
				return "server closing"
			}
			return "client went away"
		case ev, ok := <-events:
			if !ok {
				// The mixer drops a subscriber that falls too far behind.
				return "too slow, or the mixer closed"
			}
			if ev.Status != nil {
				err = c.send(statusMsg{Type: "status", Status: body(*ev.Status)})
				if err == nil && ev.Status.Connects > connects {
					// Back after a gap: values may have changed unseen.
					connects = ev.Status.Connects
					full := c.s.mixer.State()
					err = c.send(stateMsg{Type: "state", Status: body(full.Status), Controls: full.Controls})
				}
			}
			if pass := c.filter(ev.Changes); err == nil && len(pass) > 0 {
				err = c.send(changeMsg{Type: "change", Changes: pass})
			}
		case m := <-c.out:
			err = c.send(m)
		case <-flush.C:
			if due := c.expired(); len(due) > 0 {
				err = c.send(changeMsg{Type: "change", Changes: due})
			}
		}
		if err != nil {
			return err.Error()
		}
	}
}

func (c *client) send(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(c.ctx, c.s.opt.WriteTimeout)
	defer cancel()
	return c.conn.Write(ctx, websocket.MessageText, b)
}

// filter keeps back changes to controls this client is holding.
func (c *client) filter(changes []mixer.Control) []mixer.Control {
	if len(changes) == 0 {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	var pass []mixer.Control
	for _, ch := range changes {
		if !ch.At.After(c.floors[ch.ID]) {
			continue // older than this client's own acknowledged set
		}
		if h, ok := c.holds[ch.ID]; ok && now.Before(h.until) {
			h.pending = &ch
			continue
		}
		pass = append(pass, ch)
	}
	return pass
}

// expired ends holds whose time is up and returns the values they kept
// back, so the client ends up with the control's true value.
func (c *client) expired() []mixer.Control {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	var due []mixer.Control
	for id, h := range c.holds {
		if now.Before(h.until) {
			continue
		}
		if h.pending != nil && h.pending.At.After(c.floors[id]) {
			due = append(due, *h.pending)
		}
		delete(c.holds, id)
	}
	return due
}

func (c *client) holdControl(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	h := c.holds[id]
	if h == nil {
		h = &hold{}
		c.holds[id] = h
	}
	h.until = time.Now().Add(c.s.opt.EchoHold)
}

// read handles messages from the client until the connection ends.
func (c *client) read() {
	defer c.cancel()
	for {
		// Not c.ctx: the library drops the connection when a Read's
		// context ends, which would skip the close message on shutdown.
		// This Read ends when run closes the connection.
		_, data, err := c.conn.Read(context.Background())
		if err != nil {
			return
		}
		var m clientMsg
		if err := json.Unmarshal(data, &m); err != nil {
			c.reply(replyMsg{Type: "error", Message: "message is not valid JSON"})
			continue
		}
		if m.Type != "set" {
			c.reply(replyMsg{Type: "error", Seq: m.Seq, Message: "unknown message type " + m.Type})
			continue
		}
		value, err := mixer.CheckValue(m.ID, m.Value)
		if err != nil {
			c.reply(replyMsg{Type: "error", Seq: m.Seq, ID: m.ID, Message: err.Error()})
			continue
		}
		if c.s.opt.ReadOnly && m.ID != mixer.PageControl {
			c.reply(replyMsg{Type: "error", Seq: m.Seq, ID: m.ID, Message: "this server is read-only"})
			continue
		}
		c.holdControl(m.ID)
		// Each set waits for the console on its own, so a newer set can
		// overtake and supersede it.
		received := time.Now()
		go func() {
			ctx := c.ctx
			var tr *mixer.Trace
			if c.s.opt.Timing != nil {
				ctx, tr = mixer.WithTrace(ctx)
			}
			err := c.s.mixer.Set(ctx, m.ID, value)
			if c.s.opt.Timing != nil {
				e := Timing{Time: received, Client: c.id, Seq: m.Seq, ID: m.ID, Value: value, BrowserWaitMS: m.WaitMS, RTTSeq: m.RTTSeq, RTTMS: m.RTTMS,
					ServerMS: float64(time.Since(received).Microseconds()) / 1000, Result: "ok"}
				e.QueueMS, e.RunMS, e.Steps = tr.Times()
				switch {
				case errors.Is(err, mixer.ErrSuperseded):
					e.Result = "superseded"
				case err != nil:
					e.Result = "error: " + err.Error()
				}
				c.s.opt.Timing(e)
			}
			switch {
			case err == nil:
				c.mu.Lock()
				c.floors[m.ID] = time.Now()
				c.mu.Unlock()
				c.reply(replyMsg{Type: "ack", Seq: m.Seq, ID: m.ID, Value: value})
			case errors.Is(err, mixer.ErrSuperseded):
				c.reply(replyMsg{Type: "ack", Seq: m.Seq, ID: m.ID, Superseded: true})
			default:
				c.reply(replyMsg{Type: "error", Seq: m.Seq, ID: m.ID, Message: err.Error()})
			}
		}()
	}
}

// reply queues a reply. A client that lets replies pile up is dropped.
func (c *client) reply(m replyMsg) {
	select {
	case c.out <- m:
	case <-c.ctx.Done():
	default:
		c.cancel()
	}
}
