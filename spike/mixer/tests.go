package main

import (
	"fmt"
	"image"
	"sort"
	"time"

	"github.com/mikeball/venue-remote-control/internal/vnc"
)

// stripX is the left edge of channel n's strip (1..48, FX = 49..56).
func stripX(n int) int {
	if n > 48 {
		return 794 + 15*(n-49)
	}
	return 8 + 131*((n-1)/8) + 15*((n-1)%8)
}

func isBlue(c *vnc.Client, n int) bool {
	p := c.Mirror(image.Rect(stripX(n)+6, 603, stripX(n)+7, 604)).Pix
	return p[2] > 180 && p[0] < 110
}

func selected(c *vnc.Client) int {
	for n := 1; n <= 56; n++ {
		if isBlue(c, n) {
			return n
		}
	}
	return 0
}

// click sends move, move, press, release with hold between events and
// returns the time of the press.
func click(c *vnc.Client, p image.Point, hold time.Duration) time.Time {
	check(c.Pointer(p.Add(image.Pt(-5, 0)), 0))
	time.Sleep(hold)
	check(c.Pointer(p, 0))
	time.Sleep(hold)
	check(c.Pointer(p, 1))
	t := time.Now()
	time.Sleep(hold)
	check(c.Pointer(p, 0))
	return t
}

// selectCh clicks channel n's meter and waits up to wait for its
// highlight. It returns the delay from press to highlight, or -1.
func selectCh(c *vnc.Client, n int, hold, wait time.Duration) time.Duration {
	t := click(c, image.Pt(stripX(n)+6, 540), hold)
	for time.Since(t) < wait {
		_, err := c.Poll(band, 100*time.Millisecond)
		check(err)
		if isBlue(c, n) {
			return time.Since(t)
		}
	}
	return -1
}

func stats(d []time.Duration) string {
	if len(d) == 0 {
		return "-"
	}
	sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
	r := func(x time.Duration) time.Duration { return x.Round(time.Millisecond) }
	return fmt.Sprintf("min %v p50 %v p90 %v max %v", r(d[0]), r(d[len(d)/2]), r(d[len(d)*9/10]), r(d[len(d)-1]))
}

// selectTest measures channel-select reliability and latency at several
// pointer hold times, cycling through chans, then restores the selection.
func selectTest(c *vnc.Client, chans []int, holds []time.Duration, n int) {
	c.Poll(band, time.Second)
	orig := selected(c)
	fmt.Println("selected before:", orig)
	for _, h := range holds {
		var ok []time.Duration
		miss := 0
		for i := 0; i < n; i++ {
			if d := selectCh(c, chans[i%len(chans)], h, 1500*time.Millisecond); d < 0 {
				miss++
			} else {
				ok = append(ok, d)
			}
		}
		fmt.Printf("hold %-6v: %d/%d registered; press-to-highlight %s\n", h, len(ok), n, stats(ok))
	}
	if orig > 0 {
		fmt.Println("restore", orig, selectCh(c, orig, 150*time.Millisecond, 2*time.Second))
	}
}

// capRow returns the rows in channel n's fader slot where the cap's
// centre groove (black between bright rows) sits, as the cap top row.
func capRow(c *vnc.Client, n int) int {
	x := stripX(n) + 6
	col := c.Mirror(image.Rect(x, 606, x+1, 696)).Pix
	for y := 0; y < 90; y++ {
		if col[y*4] > 240 && col[y*4+1] > 240 && col[y*4+2] > 240 {
			return 606 + y // first white row = top edge of cap
		}
	}
	return -1
}

// bigCapRow returns the top row of the selected channel's large fader cap.
func bigCapRow(c *vnc.Client) int {
	col := c.Mirror(image.Rect(71, 165, 72, 420)).Pix
	for y := 0; y < 255; y++ {
		if col[y*4] > 225 && col[y*4+1] > 225 && col[y*4+2] > 225 {
			return 165 + y
		}
	}
	return -1
}

func settle(c *vnc.Client, d time.Duration) {
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		c.Poll(full, 50*time.Millisecond)
	}
}

// typeFader types v into the selected channel's fader box.
func typeFader(c *vnc.Client, v string) {
	click(c, image.Pt(76, 429), 20*time.Millisecond)
	time.Sleep(150 * time.Millisecond)
	check(c.Type(v))
	check(c.Key(vnc.KeyEnter))
}

// taper types each value into channel n's fader and records cap rows.
func taper(c *vnc.Client, n int, vals []string, restore string) {
	c.Poll(full, time.Second)
	if selected(c) != n {
		fmt.Println("select", n, selectCh(c, n, 20*time.Millisecond, 2*time.Second))
	}
	fmt.Println("value  mini-row  big-row  ms-until-mini-moved")
	for _, v := range vals {
		before := capRow(c, n)
		t := time.Now()
		typeFader(c, v)
		moved := time.Duration(-1)
		for time.Since(t) < 1200*time.Millisecond {
			c.Poll(full, 50*time.Millisecond)
			if moved < 0 && capRow(c, n) != before {
				moved = time.Since(t)
			}
		}
		fmt.Printf("%-6s %d %d %d\n", v, capRow(c, n), bigCapRow(c), moved.Milliseconds())
		save(c, "taper"+v+".png")
	}
	typeFader(c, restore)
	settle(c, 800*time.Millisecond)
	fmt.Printf("restored %s: %d %d\n", restore, capRow(c, n), bigCapRow(c))
	save(c, "taper-restored.png")
}

// dragTest drags from p by dy pixels in 1-px steps and reports cap rows.
func dragTest(c *vnc.Client, n int, name string, p image.Point, dy int, step time.Duration) {
	fmt.Printf("%s: before mini %d big %d\n", name, capRow(c, n), bigCapRow(c))
	check(c.Pointer(p.Add(image.Pt(-3, 0)), 0))
	time.Sleep(40 * time.Millisecond)
	check(c.Pointer(p, 0))
	time.Sleep(40 * time.Millisecond)
	check(c.Pointer(p, 1))
	t := time.Now()
	sgn := 1
	if dy < 0 {
		sgn, dy = -1, -dy
	}
	for i := 1; i <= dy; i++ {
		time.Sleep(step)
		check(c.Pointer(p.Add(image.Pt(0, sgn*i)), 1))
	}
	settle(c, 400*time.Millisecond)
	fmt.Printf("%s: held after %dpx (%v) mini %d big %d\n", name, sgn*dy, time.Since(t).Round(time.Millisecond), capRow(c, n), bigCapRow(c))
	check(c.Pointer(p.Add(image.Pt(0, sgn*dy)), 0))
	settle(c, 400*time.Millisecond)
	fmt.Printf("%s: released mini %d big %d\n", name, capRow(c, n), bigCapRow(c))
	save(c, "drag-"+name+".png")
}

func px(c *vnc.Client, x, y int) string {
	p := c.Mirror(image.Rect(x, y, x+1, y+1)).Pix
	return fmt.Sprintf("%02x%02x%02x", p[0], p[1], p[2])
}

func cells(c *vnc.Client, n int, label string) {
	x := stripX(n) + 6
	fmt.Printf("%-14s top(502) %s  mid(579) %s  mute(594) %s  panelSolo(30,460) %s panelMute(78,460) %s\n",
		label, px(c, x, 502), px(c, x, 579), px(c, x, 594), px(c, 30, 460), px(c, 78, 460))
}

// toggleTimed clicks p and reports how long until pixel q changes.
func toggleTimed(c *vnc.Client, p, q image.Point) time.Duration {
	before := px(c, q.X, q.Y)
	t := click(c, p, 20*time.Millisecond)
	for time.Since(t) < 1500*time.Millisecond {
		c.Poll(full, 50*time.Millisecond)
		if px(c, q.X, q.Y) != before {
			return time.Since(t).Round(time.Millisecond)
		}
	}
	return -1
}

func muteSolo(c *vnc.Client, n int) {
	c.Poll(full, time.Second)
	if selected(c) != n {
		selectCh(c, n, 20*time.Millisecond, 2*time.Second)
	}
	x := stripX(n) + 6
	cells(c, n, "start")
	fmt.Println("band mute cell click ->", toggleTimed(c, image.Pt(x, 594), image.Pt(x, 594)))
	settle(c, 300*time.Millisecond)
	cells(c, n, "muted")
	save(c, "state-muted.png")
	fmt.Println("band mute cell click ->", toggleTimed(c, image.Pt(x, 594), image.Pt(x, 594)))
	settle(c, 300*time.Millisecond)
	cells(c, n, "unmuted")
	fmt.Println("panel SOLO click ->", toggleTimed(c, image.Pt(30, 460), image.Pt(x, 579)))
	settle(c, 300*time.Millisecond)
	cells(c, n, "soloed")
	save(c, "state-soloed.png")
	fmt.Println("band mid cell click ->", toggleTimed(c, image.Pt(x, 579), image.Pt(x, 579)))
	settle(c, 300*time.Millisecond)
	cells(c, n, "after mid click")
	save(c, "state-clear.png")
}

// bigCapRowAny finds the large fader cap whether or not it is held: the
// first row below the slot top where the pixel left of the slot is not
// panel background.
func bigCapRowAny(c *vnc.Client) int {
	col := c.Mirror(image.Rect(69, 165, 70, 420)).Pix
	bg := col[0:3]
	for y := 1; y < 255; y++ {
		d := int(col[y*4]) - int(bg[0])
		if d < -60 || d > 60 {
			return 165 + y
		}
	}
	return -1
}

// selectVariants times press-to-highlight with different poll styles.
func selectVariants(c *vnc.Client) {
	c.Poll(full, time.Second)
	orig := selected(c)
	try := func(name string, r image.Rectangle, wait time.Duration, mirrorFull bool, pre int) {
		var ds []time.Duration
		for i := 0; i < 12; i++ {
			n := 30 + i%4
			for k := 0; k < pre; k++ { // polls before the click, as the hub does
				c.Poll(r, wait)
			}
			t := click(c, image.Pt(stripX(n)+6, 540), 20*time.Millisecond)
			for time.Since(t) < 2*time.Second {
				c.Poll(r, wait)
				if mirrorFull {
					c.Mirror(full)
				}
				if isBlue(c, n) {
					ds = append(ds, time.Since(t))
					break
				}
			}
		}
		fmt.Printf("%-34s %d/12  %s\n", name, len(ds), stats(ds))
	}
	try("band, wait 100ms", band, 100*time.Millisecond, false, 0)
	try("full, wait 100ms", full, 100*time.Millisecond, false, 0)
	try("full, wait 20ms", full, 20*time.Millisecond, false, 0)
	try("full, wait 20ms, mirror copy", full, 20*time.Millisecond, true, 0)
	try("full, wait 20ms, 2 polls before", full, 20*time.Millisecond, true, 2)
	try("full, wait 50ms, 2 polls before", full, 50*time.Millisecond, true, 2)
	if orig > 0 {
		selectCh(c, orig, 20*time.Millisecond, 2*time.Second)
	}
}
