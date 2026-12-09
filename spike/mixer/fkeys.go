package main

import (
	"context"
	"fmt"
	"image"
	"time"

	"github.com/mikeball/venue-remote-control/assets"
	"github.com/mikeball/venue-remote-control/internal/config"
	"github.com/mikeball/venue-remote-control/internal/vnc"
)

// fkeys checks that F2 and F1 switch between the Outputs and Inputs
// pages, and times each switch. It ends on the page it started on.
func fkeys() {
	cfg, err := config.Load(".env")
	check(err)
	d, err := vnc.BindDialer(*iface)
	check(err)
	layout, err := assets.Layout(cfg.Version)
	check(err)
	c, err := vnc.DialWith(context.Background(), d, cfg.Addr, cfg.Password)
	check(err)
	defer c.Close()
	full := image.Rectangle{Max: c.Size()}
	c.Poll(full, 2*time.Second)
	page := func() string { return layout.Page(c.Mirror(full)) }
	start := page()
	fmt.Println("start page:", start)
	press := func(name string, k vnc.Key, want string) {
		t := time.Now()
		check(c.Key(k))
		for time.Since(t) < 3*time.Second && page() != want {
			c.Poll(full, 50*time.Millisecond)
		}
		fmt.Printf("%s -> %q after %v (wanted %q)\n", name, page(), time.Since(t).Round(time.Millisecond), want)
	}
	for i := 0; i < 3; i++ {
		press("F2", vnc.KeyF2, "outputs")
		press("F1", vnc.KeyF1, "inputs")
	}
	if start == "outputs" {
		press("F2", vnc.KeyF2, "outputs")
	}
}
