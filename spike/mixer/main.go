// Command mixer is the spec 20 spike: throwaway measurements against the
// real console. See docs/specs/20-mixer-spike.md.
package main

import (
	"context"
	"flag"
	"fmt"
	"image"
	"image/png"
	"net"
	"os"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/mikeball/venue-remote-control/internal/config"
	"github.com/mikeball/venue-remote-control/internal/vnc"
)

var (
	iface = flag.String("iface", "en0", "network interface to bind to (empty for default route)")
	out   = flag.String("o", "var/spike20", "output directory")
)

var (
	full = image.Rect(0, 0, 1024, 768)
	band = image.Rect(0, 485, 1024, 715)
)

func dial() *vnc.Client {
	cfg, err := config.Load(".env")
	check(err)
	d := &net.Dialer{}
	if *iface != "" {
		ifi, err := net.InterfaceByName(*iface)
		check(err)
		d.Control = func(_, _ string, rc syscall.RawConn) error {
			var serr error
			rc.Control(func(fd uintptr) {
				serr = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_BOUND_IF, ifi.Index)
			})
			return serr
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	t := time.Now()
	c, err := vnc.DialWith(ctx, d, cfg.Addr, cfg.Password)
	check(err)
	fmt.Printf("connected, first full frame in %v, size %v\n", time.Since(t).Round(time.Millisecond), c.Size())
	return c
}

func save(c *vnc.Client, name string) {
	f, err := os.Create(*out + "/" + name)
	check(err)
	defer f.Close()
	check(png.Encode(f, c.Mirror(full)))
	fmt.Println("saved", f.Name())
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// rate polls region r for d and prints update statistics.
func rate(c *vnc.Client, name string, r image.Rectangle, d time.Duration) {
	var gaps []time.Duration
	start, last, b0 := time.Now(), time.Now(), c.PixelBytes
	polls := 0
	for time.Since(start) < d {
		ok, err := c.Poll(r, 500*time.Millisecond)
		check(err)
		polls++
		if ok {
			gaps = append(gaps, time.Since(last))
			last = time.Now()
		}
	}
	el := time.Since(start).Seconds()
	sort.Slice(gaps, func(i, j int) bool { return gaps[i] < gaps[j] })
	pct := func(p float64) time.Duration {
		if len(gaps) == 0 {
			return 0
		}
		return gaps[int(p*float64(len(gaps)-1))].Round(time.Millisecond)
	}
	fmt.Printf("%-6s %v: %d updates in %.0fs = %.1f/s; gap p50 %v p90 %v max %v; %.0f KB/update, %.0f KB/s; %d polls\n",
		name, r, len(gaps), el, float64(len(gaps))/el, pct(.5), pct(.9), pct(1),
		float64(c.PixelBytes-b0)/1024/float64(max(len(gaps), 1)), float64(c.PixelBytes-b0)/1024/el, polls)
}

func main() {
	flag.Parse()
	if flag.Arg(0) == "zoom" { // zoom file x0 y0 x1 y1 k out
		var a [5]int
		for i := range a {
			fmt.Sscan(flag.Arg(2+i), &a[i])
		}
		zoom(load(flag.Arg(1)), image.Rect(a[0], a[1], a[2], a[3]), a[4], flag.Arg(7))
		return
	}
	if flag.Arg(0) == "col" { // col file x y0 y1
		var a [3]int
		for i := range a {
			fmt.Sscan(flag.Arg(2+i), &a[i])
		}
		column(load(flag.Arg(1)), a[0], a[1], a[2])
		return
	}
	if flag.Arg(0) == "row" { // row file y x0 x1: runs of similar colour
		var a [3]int
		for i := range a {
			fmt.Sscan(flag.Arg(2+i), &a[i])
		}
		im := load(flag.Arg(1))
		start, prev := a[1], im.RGBAAt(a[1], a[0])
		for x := a[1] + 1; x <= a[2]; x++ {
			c := im.RGBAAt(x, a[0])
			if c != prev || x == a[2] {
				fmt.Printf("%d-%d:%02x%02x%02x ", start, x-1, prev.R, prev.G, prev.B)
				start, prev = x, c
			}
		}
		fmt.Println()
		return
	}
	c := dial()
	defer c.Close()
	switch flag.Arg(0) {
	case "grab":
		c.Poll(full, time.Second)
		name := "grab.png"
		if flag.NArg() > 1 {
			name = flag.Arg(1)
		}
		save(c, name)
	case "rate":
		rate(c, "band", band, 30*time.Second)
		rate(c, "meters", image.Rect(0, 495, 960, 590), 30*time.Second)
		rate(c, "full", full, 30*time.Second)
	case "select":
		ms := func(v ...int) (d []time.Duration) {
			for _, x := range v {
				d = append(d, time.Duration(x)*time.Millisecond)
			}
			return
		}
		if flag.Arg(1) == "50" {
			selectTest(c, []int{30, 31, 32, 33}, ms(20, 0), 50)
		} else {
			selectTest(c, []int{30, 31, 32, 33}, ms(150, 75, 40, 20, 10, 0), 20)
		}
		save(c, "after-select.png")
	case "do": // do click:x,y type:text key:enter wait:ms grab:name down:x,y move:x,y up:x,y
		c.Poll(full, time.Second)
		for _, a := range flag.Args()[1:] {
			op, arg, _ := strings.Cut(a, ":")
			var x, y int
			fmt.Sscanf(arg, "%d,%d", &x, &y)
			switch op {
			case "click":
				click(c, image.Pt(x, y), 40*time.Millisecond)
			case "dclick":
				click(c, image.Pt(x, y), 40*time.Millisecond)
				time.Sleep(60 * time.Millisecond)
				click(c, image.Pt(x, y), 40*time.Millisecond)
			case "down":
				check(c.Pointer(image.Pt(x, y), 1))
			case "move":
				check(c.Pointer(image.Pt(x, y), 1))
			case "hover":
				check(c.Pointer(image.Pt(x, y), 0))
			case "up":
				check(c.Pointer(image.Pt(x, y), 0))
			case "type":
				check(c.Type(arg))
			case "key":
				check(c.Key(map[string]vnc.Key{"enter": vnc.KeyEnter, "esc": vnc.KeyEscape, "tab": vnc.KeyTab, "bs": vnc.KeyBackspace}[arg]))
			case "wait":
				end := time.Now().Add(time.Duration(x) * time.Millisecond)
				for time.Now().Before(end) {
					c.Poll(full, 50*time.Millisecond)
				}
			case "grab":
				save(c, arg)
			case "big":
				fmt.Printf("big cap row %d\n", bigCapRowAny(c))
			case "fader":
				fmt.Printf("ch %d cap groove row: %v\n", x, capRow(c, x))
			}
			time.Sleep(40 * time.Millisecond)
		}
	case "taper":
		taper(c, 28, []string{"0", "6", "12", "3", "-3", "-5", "-10", "-15", "-20", "-30", "-40", "-60", "-90", "-inf", "-2.4", "-2.5", "-2.6"}, "-2.9")
	case "drag":
		c.Poll(full, time.Second)
		n := 28
		if selected(c) != n {
			selectCh(c, n, 20*time.Millisecond, 2*time.Second)
		}
		dragTest(c, n, "mini-down8", image.Pt(stripX(n)+6, capRow(c, n)+12), 8, 30*time.Millisecond)
		dragTest(c, n, "mini-up8", image.Pt(stripX(n)+6, capRow(c, n)+12), -8, 30*time.Millisecond)
		dragTest(c, n, "big-down10", image.Pt(76, bigCapRow(c)+12), 10, 30*time.Millisecond)
		dragTest(c, n, "big-up10", image.Pt(76, bigCapRow(c)+12), -10, 30*time.Millisecond)
		dragTest(c, n, "big-down1", image.Pt(76, bigCapRow(c)+12), 1, 30*time.Millisecond)
		dragTest(c, n, "big-fast-down20", image.Pt(76, bigCapRow(c)+12), 20, 2*time.Millisecond)
		typeFader(c, "-2.9")
		settle(c, 800*time.Millisecond)
		fmt.Printf("restored: mini %d big %d\n", capRow(c, n), bigCapRow(c))
		save(c, "drag-restored.png")
	case "mutesolo":
		muteSolo(c, 28)
	default:
		fmt.Println("usage: mixer [-iface en0] grab [name] | rate")
	}
}
