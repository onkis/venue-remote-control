package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/mikeball/venue-remote-control/internal/mixer"
	"github.com/mikeball/venue-remote-control/internal/web"
)

func serveCmd() *cobra.Command {
	var demo bool
	var addr string
	var latency time.Duration
	var seed uint64
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Serve the mixer to browsers (only --demo so far)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !demo {
				return errors.New("serve works only with --demo so far: console writes (spec 30) are not built")
			}
			// The demo reads no .env and needs no console.
			m := mixer.NewDemo(mixer.DemoOptions{Seed: seed, Latency: latency})
			defer m.Close()
			out := cmd.OutOrStdout()
			srv := web.New(m, web.Options{Demo: true, Logf: func(format string, args ...any) {
				fmt.Fprintf(out, format+"\n", args...)
			}})
			defer srv.Close()

			ln, err := net.Listen("tcp", addr)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "demo mixer on http://%s\n", ln.Addr())
			fmt.Fprintln(out, "There is no login: anyone who can reach this address can change the mixer.")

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
	cmd.Flags().DurationVar(&latency, "demo-latency", mixer.DefaultDemoLatency, "how long each write takes in the demo")
	cmd.Flags().Uint64Var(&seed, "demo-seed", 1, "seed for the demo's meters")
	return cmd
}
