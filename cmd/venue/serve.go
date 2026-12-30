package main

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/onkis/venue-remote-control/assets"
	"github.com/onkis/venue-remote-control/internal/config"
	"github.com/onkis/venue-remote-control/internal/mixer"
	"github.com/onkis/venue-remote-control/internal/screen"
	"github.com/onkis/venue-remote-control/internal/vnc"
	"github.com/onkis/venue-remote-control/internal/web"
)

// liveMixer connects to the console named in the env file. The
// connection is made, and remade after a drop, in the background.
func liveMixer(cmd *cobra.Command, with ...func(*mixer.Options)) (*mixer.Live, string, error) {
	envFile, _ := cmd.Flags().GetString("env-file")
	typeFaders, _ := cmd.Flags().GetBool("type-faders")
	holdFaders, _ := cmd.Flags().GetBool("hold-faders")
	miniFaders, _ := cmd.Flags().GetBool("mini-faders")
	// Only serve sweeps names by itself; other commands never do.
	noNameSweep := true
	if cmd.Flags().Lookup("no-name-sweep") != nil {
		noNameSweep, _ = cmd.Flags().GetBool("no-name-sweep")
	}
	cfg, err := config.Load(envFile)
	if err != nil {
		return nil, "", err
	}
	dialer, err := vnc.BindDialer(cfg.Bind)
	if err != nil {
		return nil, "", err
	}
	profile, err := assets.Profile(cfg.Version)
	if err != nil {
		return nil, "", err
	}
	layout, err := assets.Layout(cfg.Version)
	if err != nil {
		return nil, "", err
	}
	link := &vnc.Link{Addr: cfg.Addr, Password: cfg.Password, Dialer: dialer, OnConnect: func(c *vnc.Client) error {
		return profile.Check(c.Mirror(image.Rectangle{Max: c.Size()}))
	}}
	if err := os.MkdirAll("var/shots", 0o755); err != nil {
		return nil, "", err
	}
	// Without a name font names stay unread; everything else works.
	nameFont, _ := assets.NameFont(cfg.Version)
	valueFont, _ := assets.ValueFont(cfg.Version)
	fieldFont, _ := assets.FieldFont(cfg.Version)
	// One line per change made to the console, and a screenshot of any
	// that failed. The file stays open for the life of the process.
	logFile, err := os.OpenFile("var/actions.jsonl", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, "", err
	}
	opt := mixer.Options{Log: screen.NewActionLog(logFile, "var/shots"), TypeFaders: typeFaders, HoldFaders: holdFaders, MiniFaders: miniFaders,
		NameFont: nameFont, NameCache: "var/names.json", NoNameSweep: noNameSweep,
		ValueFont: valueFont, SendCache: "var/sends.json", FieldFont: fieldFont}
	if f := cmd.Flags().Lookup("field-rest"); f != nil && f.Changed {
		rest, _ := cmd.Flags().GetDuration("field-rest")
		opt.FieldRest = &rest
	}
	for _, f := range with {
		f(&opt)
	}
	live, err := mixer.NewLive(mixer.LinkSource{Link: link}, layout, opt)
	if err != nil {
		logFile.Close()
	}
	return live, cfg.Version, err
}

// logStatus prints the console connection's state each time it changes,
// until the mixer closes. While the console is down it says so once,
// with the first error: the retries' errors, and their countdown to the
// next attempt, are left to the browser's status.
func logStatus(out io.Writer, m mixer.Mixer) {
	say := statusLine(out)
	for {
		events, cancel := m.Subscribe()
		say(m.State().Status)
		n := 0
		for ev := range events {
			n++
			if ev.Status != nil {
				say(*ev.Status)
			}
		}
		cancel()
		if n == 0 {
			return // closed at once: the mixer has closed
		}
		// Otherwise this reader fell behind and was dropped; start again.
	}
}

// statusLine returns a func that prints a status when it says something
// new.
func statusLine(out io.Writer) func(mixer.Status) {
	last, down := "", false
	return func(st mixer.Status) {
		line := "console: connected, " + st.Page + " page"
		if stale, why := st.Stale(); stale {
			line = "console: " + why
		}
		if !st.Connected {
			if down && last != "" {
				return // still down: said once already
			}
			if st.Error != "" {
				down = true
				fmt.Fprintln(out, line+" ("+st.Error+")")
				last = line
				return
			}
		} else {
			down = false
		}
		if line != last {
			fmt.Fprintln(out, line)
			last = line
		}
	}
}

func serveCmd() *cobra.Command {
	var demo bool
	var addr string
	var latency time.Duration
	var seed uint64
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Serve the mixer to browsers",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			var m mixer.Mixer
			opt := web.Options{Demo: demo, Logf: func(format string, args ...any) {
				fmt.Fprintf(out, format+"\n", args...)
			}}
			what := "demo mixer"
			if demo {
				// The demo reads no .env and needs no console.
				m = mixer.NewDemo(mixer.DemoOptions{Seed: seed, Latency: latency})
			} else {
				live, version, err := liveMixer(cmd)
				if err != nil {
					return err
				}
				m, opt.Version, what = live, version, "console (input and FX faders, mutes and solos can be changed)"
				if opt.ReadOnly, _ = cmd.Flags().GetBool("read-only"); opt.ReadOnly {
					what = "console (read-only)"
				}
			}
			defer m.Close()
			if timing, _ := cmd.Flags().GetBool("timing"); timing {
				if err := os.MkdirAll("var", 0o755); err != nil {
					return err
				}
				f, err := os.OpenFile("var/timing.jsonl", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
				if err != nil {
					return err
				}
				defer f.Close()
				var mu sync.Mutex
				enc := json.NewEncoder(f)
				opt.Timing = func(e web.Timing) {
					mu.Lock()
					defer mu.Unlock()
					enc.Encode(e)
					steps := ""
					for _, s := range e.Steps {
						steps += fmt.Sprintf(" %s %.0f", s.Name, s.MS)
					}
					fmt.Fprintf(out, "timing %-14s %-10s browser wait %4.0f | server %4.0f = queue %4.0f + run %4.0f (%s ) | round trip of #%d: %.0f\n",
						e.ID, e.Result, e.BrowserWaitMS, e.ServerMS, e.QueueMS, e.RunMS, steps, e.RTTSeq, e.RTTMS)
				}
				fmt.Fprintln(out, "timing every set to var/timing.jsonl (milliseconds)")
			}
			go logStatus(out, m)
			srv := web.New(m, opt)
			defer srv.Close()

			ln, err := net.Listen("tcp", addr)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "%s on http://%s\n", what, ln.Addr())
			fmt.Fprintln(out, "There is no login: anyone who can reach this address can use it.")

			ctx, stop := signal.NotifyContext(cmd.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			hs := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
			failed := make(chan error, 1)
			go func() { failed <- hs.Serve(ln) }()
			select {
			case err := <-failed:
				return err
			case <-ctx.Done():
			}
			srv.Close() // WebSockets first: Shutdown does not wait for them
			end, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			return hs.Shutdown(end)
		},
	}
	cmd.Flags().StringVar(&addr, "addr", ":8080", "address to listen on")
	cmd.Flags().BoolVar(&demo, "demo", false, "run a pretend console; needs no VENUE and no settings")
	cmd.Flags().Bool("type-faders", false, "set faders by typing the value (exact, about 0.7 s) instead of dragging the console's fader")
	cmd.Flags().Bool("timing", false, "log where the time goes for every change a browser makes, to var/timing.jsonl and here")
	cmd.Flags().Bool("hold-faders", true, "keep the mouse button down on a fader while values keep coming; --hold-faders=false presses and releases for every value")
	cmd.Flags().Bool("mini-faders", true, "drag the strip's small fader in the band (no select; about 0.75 dB a pixel); --mini-faders=false selects the channel and drags its large fader (about 0.23 dB a pixel)")
	cmd.Flags().Bool("no-name-sweep", false, "do not select each strip in turn to read its name the first time a page is shown")
	cmd.Flags().Bool("read-only", false, "show the console but change nothing on it except the page it shows")
	cmd.Flags().DurationVar(&latency, "demo-latency", mixer.DefaultDemoLatency, "how long each write takes in the demo")
	cmd.Flags().Uint64Var(&seed, "demo-seed", 1, "seed for the demo's meters")
	return cmd
}
