// Package web serves the mixer UI and the WebSocket that carries state
// to browsers and commands back.
package web

import (
	"context"
	"embed"
	"io/fs"
	"mime"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/mikeball/venue-remote-control/internal/mixer"
)

//go:embed static
var staticFiles embed.FS

func init() {
	// Not in Go's built-in table; without them these are served as
	// plain bytes on machines whose system table lacks them too.
	mime.AddExtensionType(".woff2", "font/woff2")
	mime.AddExtensionType(".webmanifest", "application/manifest+json")
}

// Protocol is the /ws protocol version sent in hello.
const Protocol = 1

// Options tune a Server. The zero value works.
type Options struct {
	// Demo is reported to clients in hello.
	Demo bool
	// ReadOnly makes the server refuse every set but the console page,
	// and is reported to clients in hello so the UI does not offer to.
	ReadOnly bool
	// Version is the console software version, reported in hello.
	Version string
	// EchoHold is how long after a client sets a control the server
	// keeps other values for that control away from that client. Zero
	// means DefaultEchoHold.
	EchoHold time.Duration
	// WriteTimeout is how long one message may take to send before the
	// client is dropped. Zero means 5 s.
	WriteTimeout time.Duration
	// Heartbeat is how often a quiet socket is sent a {"type":"ping"},
	// so a browser can tell a dead connection from a console with
	// nothing to say (while the console is on a page with no strips,
	// nothing else is sent). Zero means 2 s; negative turns it off.
	Heartbeat time.Duration
	// Timing, if set, receives one entry per set a client sends, once
	// it has been answered.
	Timing func(Timing)
	// Logf, if set, receives one line per client connect and disconnect.
	Logf func(format string, args ...any)
}

// DefaultEchoHold is one second. Spike 20 saw the console take about
// half a second to settle after a remote fader move fought a held
// surface fader; the hold is twice that.
const DefaultEchoHold = time.Second

// Server is the HTTP side of the mixer. It has no login: anyone who can
// reach it can change the console.
type Server struct {
	mixer   mixer.Mixer
	opt     Options
	ctx     context.Context
	cancel  context.CancelFunc
	clients atomic.Int64
	nextID  atomic.Int64 // numbers clients for the timing log

	meterClients atomic.Int64
	latest       atomic.Pointer[mixer.MeterFrame]
}

// New returns a Server for m. Close it before closing m.
func New(m mixer.Mixer, opt Options) *Server {
	if opt.EchoHold == 0 {
		opt.EchoHold = DefaultEchoHold
	}
	if opt.WriteTimeout == 0 {
		opt.WriteTimeout = 5 * time.Second
	}
	if opt.Heartbeat == 0 {
		opt.Heartbeat = 2 * time.Second
	}
	if opt.Logf == nil {
		opt.Logf = func(string, ...any) {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{mixer: m, opt: opt, ctx: ctx, cancel: cancel}
	go s.trackMeters()
	return s
}

// Handler serves the static UI at /, the control WebSocket at /ws, and
// the meter feed at /ws/meters and /api/meters.
func (s *Server) Handler() http.Handler {
	static, err := fs.Sub(staticFiles, "static")
	if err != nil {
		panic(err) // the directory is embedded at build time
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ws", s.serveWS)
	mux.HandleFunc("GET /ws/meters", s.serveMetersWS)
	mux.HandleFunc("GET /api/meters", s.serveMetersAPI)
	files := http.FileServerFS(static)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		// Embedded files carry no modification time, so tell the browser
		// to ask each time; otherwise a tablet keeps an old UI after an
		// upgrade.
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
	return mux
}

// MeterClients returns how many meter streams are open.
func (s *Server) MeterClients() int { return int(s.meterClients.Load()) }

// Close disconnects every WebSocket client and meter stream.
func (s *Server) Close() { s.cancel() }

// Clients returns how many WebSocket clients are connected.
func (s *Server) Clients() int { return int(s.clients.Load()) }

// pingMsg keeps a quiet socket alive; clients ignore it.
type pingMsg struct {
	Type string `json:"type"`
}

// heartbeat returns a channel that ticks every Options.Heartbeat, or
// never if heartbeats are off, and a function to stop it.
func (s *Server) heartbeat() (<-chan time.Time, func()) {
	if s.opt.Heartbeat < 0 {
		return nil, func() {}
	}
	t := time.NewTicker(s.opt.Heartbeat)
	return t.C, t.Stop
}
