package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/mikeball/venue-remote-control/internal/mixer"
)

func serveCmd() *cobra.Command {
	var demo bool
	var latency time.Duration
	var seed uint64
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run the mixer (only --demo so far; the web server is spec 26)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !demo {
				return errors.New("serve works only with --demo so far: the web server (spec 26) and console writes (spec 30) are not built")
			}
			// The demo reads no .env and needs no console.
			m := mixer.NewDemo(mixer.DemoOptions{Seed: seed, Latency: latency})
			defer m.Close()
			ctx, stop := signal.NotifyContext(cmd.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			return runDemo(ctx, cmd.OutOrStdout(), m)
		},
	}
	cmd.Flags().BoolVar(&demo, "demo", false, "run a pretend console; needs no VENUE and no settings")
	cmd.Flags().DurationVar(&latency, "demo-latency", mixer.DefaultDemoLatency, "how long each write takes in the demo")
	cmd.Flags().Uint64Var(&seed, "demo-seed", 1, "seed for the demo's meters")
	return cmd
}

// runDemo reports what the mixer is doing until ctx ends. It stands in
// for the web server until spec 26.
func runDemo(ctx context.Context, w io.Writer, m mixer.Mixer) error {
	st := m.State()
	fmt.Fprintf(w, "demo mixer running: %d controls, %d meters. No web server yet (spec 26). Ctrl-C to stop.\n", len(st.Controls), len(m.MeterStrips()))
	frames, cancel := m.SubscribeMeters()
	defer cancel()
	report := time.NewTicker(time.Second)
	defer report.Stop()
	n := 0
	var last mixer.MeterFrame
	for {
		select {
		case <-ctx.Done():
			return nil
		case f, ok := <-frames:
			if !ok {
				return nil
			}
			n, last = n+1, f
		case <-report.C:
			if len(last.Levels) >= 2 {
				k := len(last.Levels)
				fmt.Fprintf(w, "%d meter frames in the last second; main L %.2f R %.2f\n", n, last.Levels[k-2], last.Levels[k-1])
			}
			n = 0
		}
	}
}
