// Command vnc is the throwaway spike for spec 00. It talks to the VENUE
// ECx VNC server with a minimal RFB 3.3 client.
//
//	vnc grab [-out file.png]          save a full screenshot
//	vnc click X Y [-out file.png]     click, wait, then save a screenshot
//	vnc cycle [-n 20]                 reliability run: Filing tab, back to Inputs
package main

import (
	"bufio"
	"bytes"
	"crypto/des"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"log"
	"net"
	"os"
	"strconv"
	"time"
)

// Page tab centres on the 1024x768 screen (VENUE 3.1.1).
var (
	tabInputs = image.Pt(60, 27)
	tabFiling = image.Pt(325, 27)
	tabStrip  = image.Rect(0, 0, 1024, 52)
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: vnc grab|click|cycle ...")
	}
	cmd, args := os.Args[1], os.Args[2:]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	addr := fs.String("addr", os.Getenv("VENUE_VNC_ADDR"), "host:port of the VNC server")
	out := fs.String("out", "screen.png", "path for the screenshot PNG")
	n := fs.Int("n", 20, "cycles to run")
	password := os.Getenv("VENUE_VNC_PASSWORD")

	switch cmd {
	case "grab":
		fs.Parse(args)
		c := mustDial(*addr, password)
		defer c.Close()
		img, err := c.Capture(c.Bounds())
		check(err)
		savePNG(*out, img)
	case "click":
		if len(args) < 2 {
			log.Fatal("usage: vnc click X Y [-out file.png]")
		}
		x, _ := strconv.Atoi(args[0])
		y, _ := strconv.Atoi(args[1])
		fs.Parse(args[2:])
		c := mustDial(*addr, password)
		defer c.Close()
		check(c.Click(image.Pt(x, y)))
		time.Sleep(time.Second)
		img, err := c.Capture(c.Bounds())
		check(err)
		savePNG(*out, img)
	case "cycle":
		fs.Parse(args)
		runCycles(*addr, password, *n)
	default:
		log.Fatalf("unknown command %q", cmd)
	}
}

// runCycles connects, switches to the Filing tab and back to Inputs, and
// checks each switch changed the tab strip. One fresh connection per cycle.
func runCycles(addr, password string, n int) {
	pass := 0
	var total time.Duration
	for i := 1; i <= n; i++ {
		start := time.Now()
		err := oneCycle(addr, password)
		d := time.Since(start)
		total += d
		if err != nil {
			fmt.Printf("cycle %2d  FAIL  %v  (%v)\n", i, err, d.Round(time.Millisecond))
			continue
		}
		pass++
		fmt.Printf("cycle %2d  ok    %v\n", i, d.Round(time.Millisecond))
	}
	fmt.Printf("\n%d/%d passed, average %v per cycle\n", pass, n, (total / time.Duration(n)).Round(time.Millisecond))
}

func oneCycle(addr, password string) error {
	c, err := Dial(addr, password)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer c.Close()
	var before *image.RGBA
	if os.Getenv("VENUE_PRECAPTURE") != "0" {
		before, err = c.Capture(tabStrip)
		if err != nil {
			return fmt.Errorf("capture: %w", err)
		}
	} else {
		before = image.NewRGBA(image.Rect(0, 0, tabStrip.Dx(), tabStrip.Dy()))
	}
	for _, step := range []struct {
		name string
		at   image.Point
	}{{"filing", tabFiling}, {"inputs", tabInputs}} {
		if err := c.Click(step.at); err != nil {
			return fmt.Errorf("click %s: %w", step.name, err)
		}
		t := time.Now()
		after, err := c.WaitChange(tabStrip, before, verifyTimeout)
		if err != nil {
			return fmt.Errorf("verify %s: %w", step.name, err)
		}
		fmt.Printf("  %s visible after %v\n", step.name, time.Since(t).Round(time.Millisecond))
		before = after
	}
	return nil
}

// Client is a minimal RFB 3.3 client: Raw encoding, 32bpp true colour.
type Client struct {
	conn   net.Conn
	r      *bufio.Reader
	width  int
	height int
	fb     *image.RGBA
}

func Dial(addr, password string) (*Client, error) {
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return nil, err
	}
	c := &Client{conn: conn, r: bufio.NewReader(conn)}
	if err := c.handshake(password); err != nil {
		conn.Close()
		return nil, err
	}
	return c, nil
}

func mustDial(addr, password string) *Client {
	c, err := Dial(addr, password)
	check(err)
	return c
}

func (c *Client) Close() error { return c.conn.Close() }

func (c *Client) Bounds() image.Rectangle { return image.Rect(0, 0, c.width, c.height) }

func (c *Client) handshake(password string) error {
	c.conn.SetDeadline(time.Now().Add(10 * time.Second))
	defer c.conn.SetDeadline(time.Time{})

	ver := make([]byte, 12)
	if _, err := io.ReadFull(c.r, ver); err != nil {
		return err
	}
	if _, err := c.conn.Write([]byte("RFB 003.003\n")); err != nil {
		return err
	}
	var secType uint32
	if err := binary.Read(c.r, binary.BigEndian, &secType); err != nil {
		return err
	}
	switch secType {
	case 0:
		reason, _ := c.readString()
		return fmt.Errorf("server refused: %s", reason)
	case 1:
	case 2:
		challenge := make([]byte, 16)
		if _, err := io.ReadFull(c.r, challenge); err != nil {
			return err
		}
		if _, err := c.conn.Write(vncAuthResponse(password, challenge)); err != nil {
			return err
		}
		var result uint32
		if err := binary.Read(c.r, binary.BigEndian, &result); err != nil {
			return err
		}
		if result != 0 {
			return fmt.Errorf("authentication failed")
		}
	default:
		return fmt.Errorf("unsupported security type %d", secType)
	}

	// ClientInit: shared=1 so other viewers stay connected.
	if _, err := c.conn.Write([]byte{1}); err != nil {
		return err
	}
	var si struct {
		Width, Height uint16
		PF            [16]byte
	}
	if err := binary.Read(c.r, binary.BigEndian, &si); err != nil {
		return err
	}
	if _, err := c.readString(); err != nil {
		return err
	}
	c.width, c.height = int(si.Width), int(si.Height)
	c.fb = image.NewRGBA(c.Bounds())

	// SetPixelFormat: 32bpp, depth 24, little-endian, true colour, RGB 16/8/0.
	msg := []byte{0, 0, 0, 0, 32, 24, 0, 1, 0, 255, 0, 255, 0, 255, 16, 8, 0, 0, 0, 0}
	// SetEncodings: Raw only.
	msg = append(msg, 2, 0, 0, 1, 0, 0, 0, 0)
	_, err := c.conn.Write(msg)
	return err
}

// Capture requests a non-incremental update of r and returns a copy of it.
func (c *Client) Capture(r image.Rectangle) (*image.RGBA, error) {
	if err := c.request(r, false); err != nil {
		return nil, err
	}
	if err := c.readUpdate(15 * time.Second); err != nil {
		return nil, err
	}
	return c.crop(r), nil
}

// WaitChange polls r until it differs from prev, or the timeout passes.
func (c *Client) WaitChange(r image.Rectangle, prev *image.RGBA, timeout time.Duration) (*image.RGBA, error) {
	// UltraVNC only re-reads the screen for incremental requests; a
	// non-incremental request is answered from its cached copy.
	deadline := time.Now().Add(timeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return nil, fmt.Errorf("screen did not change within %v", timeout)
		}
		if err := c.request(r, true); err != nil {
			return nil, err
		}
		if err := c.readUpdate(remaining); err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				return nil, fmt.Errorf("screen did not change within %v", timeout)
			}
			return nil, err
		}
		cur := c.crop(r)
		if !bytes.Equal(cur.Pix, prev.Pix) {
			return cur, nil
		}
		time.Sleep(pollEvery)
	}
}

// clickHold is how long each pointer state is held. Override with
// VENUE_CLICK_MS while tuning.
var clickHold = func() time.Duration {
	if ms, err := strconv.Atoi(os.Getenv("VENUE_CLICK_MS")); err == nil {
		return time.Duration(ms) * time.Millisecond
	}
	return 150 * time.Millisecond
}()

// verifyTimeout is how long to wait for a click to show. Override with VENUE_VERIFY_S.
var verifyTimeout = func() time.Duration {
	if s, err := strconv.Atoi(os.Getenv("VENUE_VERIFY_S")); err == nil {
		return time.Duration(s) * time.Second
	}
	return 10 * time.Second
}()

// pollEvery is the gap between screen checks. Override with VENUE_POLL_MS.
var pollEvery = func() time.Duration {
	if ms, err := strconv.Atoi(os.Getenv("VENUE_POLL_MS")); err == nil {
		return time.Duration(ms) * time.Millisecond
	}
	return 200 * time.Millisecond
}()

// Click moves next to p, then onto it, presses and releases the left button.
func (c *Client) Click(p image.Point) error {
	steps := []struct {
		at   image.Point
		mask byte
	}{{p.Add(image.Pt(-5, 0)), 0}, {p, 0}, {p, 1}, {p, 0}}
	for _, s := range steps {
		msg := []byte{5, s.mask, 0, 0, 0, 0}
		binary.BigEndian.PutUint16(msg[2:], uint16(s.at.X))
		binary.BigEndian.PutUint16(msg[4:], uint16(s.at.Y))
		if _, err := c.conn.Write(msg); err != nil {
			return err
		}
		time.Sleep(clickHold)
	}
	return nil
}

func (c *Client) request(r image.Rectangle, incremental bool) error {
	msg := make([]byte, 10)
	msg[0] = 3
	if incremental {
		msg[1] = 1
	}
	binary.BigEndian.PutUint16(msg[2:], uint16(r.Min.X))
	binary.BigEndian.PutUint16(msg[4:], uint16(r.Min.Y))
	binary.BigEndian.PutUint16(msg[6:], uint16(r.Dx()))
	binary.BigEndian.PutUint16(msg[8:], uint16(r.Dy()))
	_, err := c.conn.Write(msg)
	return err
}

// readUpdate reads server messages until one FramebufferUpdate is applied.
func (c *Client) readUpdate(timeout time.Duration) error {
	c.conn.SetReadDeadline(time.Now().Add(timeout))
	defer c.conn.SetReadDeadline(time.Time{})
	for {
		msgType, err := c.r.ReadByte()
		if err != nil {
			return err
		}
		switch msgType {
		case 0: // FramebufferUpdate
			var hdr struct {
				Pad   uint8
				Rects uint16
			}
			if err := binary.Read(c.r, binary.BigEndian, &hdr); err != nil {
				return err
			}
			for i := 0; i < int(hdr.Rects); i++ {
				if err := c.readRect(); err != nil {
					return err
				}
			}
			return nil
		case 1: // SetColourMapEntries
			hdr := make([]byte, 5)
			if _, err := io.ReadFull(c.r, hdr); err != nil {
				return err
			}
			count := binary.BigEndian.Uint16(hdr[3:])
			if _, err := io.CopyN(io.Discard, c.r, int64(count)*6); err != nil {
				return err
			}
		case 2: // Bell
		case 3: // ServerCutText
			if _, err := io.CopyN(io.Discard, c.r, 3); err != nil {
				return err
			}
			if _, err := c.readString(); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unknown server message type %d", msgType)
		}
	}
}

func (c *Client) readRect() error {
	var rect struct {
		X, Y, W, H uint16
		Encoding   int32
	}
	if err := binary.Read(c.r, binary.BigEndian, &rect); err != nil {
		return err
	}
	if rect.Encoding != 0 {
		return fmt.Errorf("unexpected encoding %d", rect.Encoding)
	}
	buf := make([]byte, int(rect.W)*int(rect.H)*4)
	if _, err := io.ReadFull(c.r, buf); err != nil {
		return err
	}
	for y := 0; y < int(rect.H); y++ {
		for x := 0; x < int(rect.W); x++ {
			p := buf[(y*int(rect.W)+x)*4:]
			o := c.fb.PixOffset(int(rect.X)+x, int(rect.Y)+y)
			c.fb.Pix[o], c.fb.Pix[o+1], c.fb.Pix[o+2], c.fb.Pix[o+3] = p[2], p[1], p[0], 255
		}
	}
	return nil
}

func (c *Client) crop(r image.Rectangle) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := 0; y < r.Dy(); y++ {
		copy(out.Pix[y*out.Stride:(y+1)*out.Stride], c.fb.Pix[c.fb.PixOffset(r.Min.X, r.Min.Y+y):])
	}
	return out
}

func (c *Client) readString() (string, error) {
	var n uint32
	if err := binary.Read(c.r, binary.BigEndian, &n); err != nil {
		return "", err
	}
	b := make([]byte, n)
	_, err := io.ReadFull(c.r, b)
	return string(b), err
}

// vncAuthResponse encrypts the challenge with DES, using the password
// (padded to 8 bytes) as the key with each byte's bits reversed.
func vncAuthResponse(password string, challenge []byte) []byte {
	key := make([]byte, 8)
	copy(key, password)
	for i, b := range key {
		var rev byte
		for j := 0; j < 8; j++ {
			rev = rev<<1 | (b>>j)&1
		}
		key[i] = rev
	}
	block, err := des.NewCipher(key)
	check(err)
	resp := make([]byte, 16)
	block.Encrypt(resp[:8], challenge[:8])
	block.Encrypt(resp[8:], challenge[8:])
	return resp
}

func savePNG(path string, img image.Image) {
	f, err := os.Create(path)
	check(err)
	defer f.Close()
	check(png.Encode(f, img))
	fmt.Println("saved", path)
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
