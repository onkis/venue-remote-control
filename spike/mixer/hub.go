package main

import (
	"context"
	"fmt"
	"image"
	"sync/atomic"
	"time"

	"github.com/mikeball/venue-remote-control/assets"
	"github.com/mikeball/venue-remote-control/internal/config"
	"github.com/mikeball/venue-remote-control/internal/mixer"
	"github.com/mikeball/venue-remote-control/internal/screen"
	"github.com/mikeball/venue-remote-control/internal/strip"
	"github.com/mikeball/venue-remote-control/internal/vnc"
)

// hubCheck is the spec 24 live check: run the real hub and console,
// read the band, select a channel through the hub and watch the hub put
// the operator's selection back.
func hubCheck() {
	cfg, err := config.Load(".env")
	check(err)
	d, err := vnc.BindDialer(*iface)
	check(err)
	profile, err := assets.Profile(cfg.Version)
	check(err)
	layout, err := assets.Layout(cfg.Version)
	check(err)
	link := &vnc.Link{Addr: cfg.Addr, Password: cfg.Password, Dialer: d, OnConnect: func(c *vnc.Client) error {
		return profile.Check(c.Mirror(image.Rectangle{Max: c.Size()}))
	}}
	defer link.Close()

	var frames atomic.Int64
	var last atomic.Pointer[[]strip.Strip]
	band := layout.Bands[mixer.PageInputs]
	hub := mixer.New(mixer.LinkSource{Link: link}, mixer.ScreenConsole{Layout: layout}, mixer.Options{
		Log: screen.NewActionLog(logWriter{}, *out),
		OnFrame: func(t *mixer.Turn, img *image.RGBA) {
			frames.Add(1)
			if layout.Page(img) == mixer.PageInputs {
				s := band.Parse(img)
				last.Store(&s)
			}
		},
	})
	defer hub.Close()

	time.Sleep(3 * time.Second)
	st := hub.State().Status
	fmt.Printf("status: connected=%v page=%q; %d frames in 3 s (includes connecting)\n", st.Connected, st.Page, frames.Load())
	strips := last.Load()
	if strips == nil {
		fmt.Println("no inputs frame parsed; is the console on the Inputs page?")
		return
	}
	sel, present := 0, 0
	var muted, signal []int
	for _, s := range *strips {
		if !s.Present {
			continue
		}
		present++
		if s.Selected {
			sel = s.N
			fmt.Printf("selected: strip %d (%s %d), fader %.1f dB (one pixel = %.2f dB), mute=%v solo=%v level=%.2f\n", s.N, s.Bank, s.Num, s.FaderDB, s.FaderStep, s.Mute, s.Solo, s.Level)
		}
		if s.Mute {
			muted = append(muted, s.N)
		}
		if s.Peak > 0.1 {
			signal = append(signal, s.N)
		}
	}
	fmt.Printf("%d strips present; muted %v; signal on %v\n", present, muted, signal)

	n0 := frames.Load()
	time.Sleep(5 * time.Second)
	fmt.Printf("frames through the hub: %.1f per second\n", float64(frames.Load()-n0)/5)

	target := 30
	if sel == 30 {
		target = 31
	}
	t0 := time.Now()
	err = hub.Do(context.Background(), mixer.Command{Name: fmt.Sprintf("select %d", target), Priority: mixer.Write, Run: func(t *mixer.Turn) error {
		t1 := time.Now()
		_, rerr := t.Refresh()
		t2 := time.Now()
		err := t.Select(target)
		fmt.Printf("  queued->run %v, one refresh %v (err %v), select %v\n", t1.Sub(t0).Round(time.Millisecond), t2.Sub(t1).Round(time.Millisecond), rerr, time.Since(t2).Round(time.Millisecond))
		return err
	}})
	fmt.Printf("hub select %d: err=%v in %v\n", target, err, time.Since(t0).Round(time.Millisecond))
	now := func() int {
		if s := last.Load(); s != nil {
			for _, x := range *s {
				if x.Selected {
					return x.N
				}
			}
		}
		return 0
	}
	time.Sleep(300 * time.Millisecond)
	fmt.Printf("selected right after: %d\n", now())
	for i := 0; i < 8; i++ {
		time.Sleep(500 * time.Millisecond)
		if now() == sel {
			fmt.Printf("selection back on %d after %v\n", sel, time.Since(t0).Round(100*time.Millisecond))
			return
		}
	}
	fmt.Printf("selection NOT restored: on %d, wanted %d\n", now(), sel)
}

type logWriter struct{}

func (logWriter) Write(p []byte) (int, error) { fmt.Print("  log ", string(p)); return len(p), nil }
