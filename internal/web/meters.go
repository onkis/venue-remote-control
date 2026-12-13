package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"github.com/mikeball/venue-remote-control/internal/mixer"
)

// The meter feed is read-only and open to any origin, so dashboards and
// stream overlays served from elsewhere can use it.
//
// /ws/meters and /api/meters?stream=sse carry the same three messages:
//
//	meters  first: the strip ids, in the order every frame uses, and
//	        on a real console which strips each console page shows
//	frame   seq, at (Unix ms), levels, peaks (0 to 1) and clip per strip;
//	        on a real console also the page it was read from
//	ping    nothing to say, every couple of seconds while frames are stopped
//	stale   frames have stopped, with the reason; frames resume by
//	        themselves when the console is readable again
//
// /api/meters without stream returns one JSON snapshot.

type metersHeader struct {
	Type   string   `json:"type"`
	Strips []string `json:"strips"`
	// Pages says which strips each console page shows. A frame with a
	// "page" carries live values for that page's strips only. It is
	// left out when every frame carries every strip.
	Pages map[string][]string `json:"pages,omitempty"`
}

type frameMsg struct {
	Type string `json:"type"`
	mixer.MeterFrame
}

type staleMsg struct {
	Type   string `json:"type"`
	Reason string `json:"reason"`
}

type metersSnapshot struct {
	Strips      []string            `json:"strips"`
	Pages       map[string][]string `json:"pages,omitempty"`
	Stale       bool                `json:"stale"`
	StaleReason string              `json:"stale_reason,omitempty"`
	// Frame is the newest frame. It is left out while stale, and before
	// the first frame.
	Frame *mixer.MeterFrame `json:"frame,omitempty"`
}

// trackMeters remembers the newest frame for /api/meters.
func (s *Server) trackMeters() {
	frames, cancel := s.mixer.SubscribeMeters()
	defer cancel()
	for {
		select {
		case <-s.ctx.Done():
			return
		case f, ok := <-frames:
			if !ok {
				return
			}
			s.latest.Store(&f)
		}
	}
}

// streamMeters sends the header and then frames and stale notices
// through send until ctx ends or send fails. It returns why it stopped.
func (s *Server) streamMeters(ctx context.Context, send func(kind string, v any) error) string {
	frames, cancelFrames := s.mixer.SubscribeMeters()
	defer cancelFrames()
	events, cancelEvents := s.mixer.Subscribe()
	defer cancelEvents()

	if err := send("meters", metersHeader{Type: "meters", Strips: s.mixer.MeterStrips(), Pages: s.mixer.MeterPages()}); err != nil {
		return err.Error()
	}
	reason := "" // the stale reason last sent; "" when not stale
	note := func(st mixer.Status) error {
		stale, why := st.Stale()
		if !stale {
			reason = ""
			return nil
		}
		if why == reason {
			return nil
		}
		reason = why
		return send("stale", staleMsg{Type: "stale", Reason: why})
	}
	if err := note(s.mixer.State().Status); err != nil {
		return err.Error()
	}
	beat, stopBeat := s.heartbeat()
	defer stopBeat()
	sent := time.Now() // when anything was last sent
	for {
		var err error
		select {
		case <-ctx.Done():
			return "closed"
		case <-beat:
			// Frames are a heartbeat by themselves; this is for when
			// they have stopped.
			if time.Since(sent) < s.opt.Heartbeat {
				continue
			}
			err = send("ping", pingMsg{Type: "ping"})
		case f, ok := <-frames:
			if !ok {
				return "the mixer closed"
			}
			reason = ""
			err = send("frame", frameMsg{Type: "frame", MeterFrame: f})
		case ev, ok := <-events:
			if !ok {
				return "too slow, or the mixer closed"
			}
			if ev.Status != nil {
				err = note(*ev.Status)
			}
		}
		if err != nil {
			return err.Error()
		}
		sent = time.Now()
	}
}

func (s *Server) serveMetersWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true}) // any origin: read-only
	if err != nil {
		return
	}
	defer conn.CloseNow()
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	// The client has nothing to say; this notices when it leaves.
	go func() {
		defer cancel()
		for {
			if _, _, err := conn.Read(context.Background()); err != nil {
				return
			}
		}
	}()
	s.meterClients.Add(1)
	defer s.meterClients.Add(-1)
	why := s.streamMeters(ctx, func(_ string, v any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		wctx, done := context.WithTimeout(ctx, s.opt.WriteTimeout)
		defer done()
		return conn.Write(wctx, websocket.MessageText, b)
	})
	if s.ctx.Err() != nil {
		conn.Close(websocket.StatusGoingAway, "server closing")
	}
	s.opt.Logf("meter client %s disconnected: %s", r.RemoteAddr, why)
}

func (s *Server) serveMetersAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Cache-Control", "no-store")
	switch stream := r.URL.Query().Get("stream"); stream {
	case "":
		snap := metersSnapshot{Strips: s.mixer.MeterStrips(), Pages: s.mixer.MeterPages()}
		snap.Stale, snap.StaleReason = s.mixer.State().Status.Stale()
		if !snap.Stale {
			snap.Frame = s.latest.Load()
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(snap)
	case "sse":
		s.serveMetersSSE(w, r)
	default:
		http.Error(w, "unknown stream "+stream+`; use "sse" or leave it out`, http.StatusBadRequest)
	}
}

func (s *Server) serveMetersSSE(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	stop := context.AfterFunc(s.ctx, cancel)
	defer stop()
	s.meterClients.Add(1)
	defer s.meterClients.Add(-1)
	s.streamMeters(ctx, func(kind string, v any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		rc.SetWriteDeadline(time.Now().Add(s.opt.WriteTimeout))
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, b); err != nil {
			return err
		}
		return rc.Flush()
	})
}
