// Command fieldprobe clicks a point on the console (after resting the
// pointer there), saves a screenshot, then presses Escape. It types
// nothing. Throwaway, for finding how a field looks open (spec 48).
//
//	go run ./spike/fieldprobe X Y OUT.png [TEXT]   (TEXT is typed, then Escape: never entered)
package main

import (
	"context"
	"image"
	"image/png"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/onkis/venue-remote-control/internal/config"
	"github.com/onkis/venue-remote-control/internal/vnc"
)

func main() {
	x, _ := strconv.Atoi(os.Args[1])
	y, _ := strconv.Atoi(os.Args[2])
	cfg, err := config.Load(".env")
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	d, err := vnc.BindDialer(cfg.Bind)
	if err != nil {
		log.Fatal(err)
	}
	c, err := vnc.DialWith(ctx, d, cfg.Addr, cfg.Password)
	if err != nil {
		log.Fatal(err)
	}
	defer c.Close()
	p := image.Pt(x, y)
	c.PointerMove(p)
	time.Sleep(400 * time.Millisecond)
	if err := c.ClickWith(p, vnc.HoldFast); err != nil {
		log.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	if len(os.Args) > 4 {
		c.Type(os.Args[4]) // typed, never entered: Escape follows
		time.Sleep(300 * time.Millisecond)
	}
	c.Poll(image.Rectangle{Max: c.Size()}, 300*time.Millisecond)
	img, err := c.Capture(image.Rectangle{Max: c.Size()})
	if err != nil {
		log.Fatal(err)
	}
	if os.Getenv("ENTER") != "" {
		c.Key(vnc.KeyEnter)
		time.Sleep(600 * time.Millisecond)
		c.Poll(image.Rectangle{Max: c.Size()}, 300*time.Millisecond)
		img, _ = c.Capture(image.Rectangle{Max: c.Size()})
	} else {
		c.Key(vnc.KeyEscape)
	}
	f, _ := os.Create(os.Args[3])
	png.Encode(f, img)
	f.Close()
	log.Print("saved ", os.Args[3])
}
