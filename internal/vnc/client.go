// Package vnc is a minimal RFB 3.3 client for the VENUE ECx VNC server
// (UltraVNC, which greets as RFB 3.6). It supports VNC authentication,
// Raw encoding in 32bpp true colour, pointer clicks and key presses.
// Raw is enough: spike 20 measured about 20 updates a second with it.
//
// UltraVNC answers non-incremental update requests from a cached copy of
// the screen that only incremental requests refresh. The client therefore
// reads the whole screen once on connect, when the cache is fresh, and
// after that keeps a mirror up to date with incremental requests only.
//
// A Client is not safe for concurrent use.
package vnc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"net"
	"time"
)

// Key is an X11 keysym.
type Key uint32

const (
	KeyBackspace Key = 0xff08
	KeyTab       Key = 0xff09
	KeyEnter     Key = 0xff0d
	KeyEscape    Key = 0xff1b
)

const (
	// writeTimeout bounds one write, so a dead link cannot block a caller.
	writeTimeout = 5 * time.Second
	// settle is how long Capture waits for incremental changes before
	// treating the mirror as current.
	settle = 250 * time.Millisecond
	// bodyTimeout bounds reading the rest of a message once it has started.
	bodyTimeout = 15 * time.Second
)

type Client struct {
	conn net.Conn
	r    *bufio.Reader
	fb   *image.RGBA

	// ClickHold is how long each pointer state is held during Click.
	ClickHold time.Duration

	// PixelBytes counts the pixel data bytes received so far.
	PixelBytes int64

	// broken is the first error that left the connection unusable.
	broken error
}

// Dial connects to addr, authenticates with password, and reads the
// whole screen.
func Dial(ctx context.Context, addr, password string) (*Client, error) {
	return DialWith(ctx, &net.Dialer{}, addr, password)
}

// DialWith is Dial with a caller-supplied dialer, for example one bound
// to a network interface.
func DialWith(ctx context.Context, d *net.Dialer, addr, password string) (*Client, error) {
	if !d.KeepAliveConfig.Enable && d.KeepAlive == 0 {
		// Notice a silent link in about 10 s while the connection is idle.
		dd := *d
		dd.KeepAliveConfig = net.KeepAliveConfig{Enable: true, Idle: 4 * time.Second, Interval: 2 * time.Second, Count: 3}
		d = &dd
	}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	c := &Client{conn: conn, r: bufio.NewReader(conn), ClickHold: 150 * time.Millisecond}
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	} else {
		conn.SetDeadline(time.Now().Add(bodyTimeout))
	}
	if err := c.handshake(password); err != nil {
		conn.Close()
		return nil, err
	}
	if err := c.request(c.fb.Bounds(), false); err != nil {
		conn.Close()
		return nil, err
	}
	if err := c.readUpdate(bodyTimeout); err != nil {
		conn.Close()
		return nil, fmt.Errorf("initial screen: %w", err)
	}
	conn.SetDeadline(time.Time{})
	return c, nil
}

func (c *Client) Close() error { return c.conn.Close() }

// Err returns the error that broke the connection, or nil while it is
// usable. A wait that timed out does not break the connection. Once Err
// is non-nil the Client must be replaced: see Link.
func (c *Client) Err() error { return c.broken }

// fail records err as the error that broke the connection.
func (c *Client) fail(err error) error {
	if c.broken == nil {
		c.broken = err
	}
	return err
}

// write sends one whole client message.
func (c *Client) write(msg []byte) error {
	if c.broken != nil {
		return c.broken
	}
	c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	if _, err := c.conn.Write(msg); err != nil {
		return c.fail(fmt.Errorf("vnc write: %v", err))
	}
	return nil
}

// Size returns the screen size in pixels.
func (c *Client) Size() image.Point { return c.fb.Bounds().Size() }

// Capture returns a copy of region r of the current screen.
func (c *Client) Capture(r image.Rectangle) (*image.RGBA, error) {
	if err := c.request(c.fb.Bounds(), true); err != nil {
		return nil, err
	}
	if err := c.readUpdate(settle); err != nil && !isTimeout(err) {
		return nil, err
	}
	return c.crop(r), nil
}

// WaitChange waits until region r differs from prev and returns the new
// contents. Changes outside r are ignored.
func (c *Client) WaitChange(r image.Rectangle, prev *image.RGBA, timeout time.Duration) (*image.RGBA, error) {
	deadline := time.Now().Add(timeout)
	for {
		if cur := c.crop(r); !bytes.Equal(cur.Pix, prev.Pix) {
			return cur, nil
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return nil, fmt.Errorf("screen region %v did not change within %v", r, timeout)
		}
		if err := c.request(r, true); err != nil {
			return nil, err
		}
		if err := c.readUpdate(remaining); err != nil && !isTimeout(err) {
			return nil, err
		}
	}
}

// Poll sends one incremental request for region r and applies the update
// if one starts within wait. It reports whether an update arrived.
func (c *Client) Poll(r image.Rectangle, wait time.Duration) (bool, error) {
	if err := c.request(r, true); err != nil {
		return false, err
	}
	if err := c.readUpdate(wait); err != nil {
		if isTimeout(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// Mirror returns a copy of region r of the mirror without asking the
// server for anything.
func (c *Client) Mirror(r image.Rectangle) *image.RGBA { return c.crop(r) }

// Pointer sends one pointer event: position p with button mask (bit 0 is
// the left button).
func (c *Client) Pointer(p image.Point, mask byte) error {
	msg := []byte{5, mask, 0, 0, 0, 0}
	binary.BigEndian.PutUint16(msg[2:], uint16(p.X))
	binary.BigEndian.PutUint16(msg[4:], uint16(p.Y))
	return c.write(msg)
}

// Click moves next to p, onto p, then presses and releases the left
// button, holding each state for ClickHold. The VENUE UI ignores clicks
// that are too fast.
func (c *Client) Click(p image.Point) error {
	steps := []struct {
		at   image.Point
		mask byte
	}{{p.Add(image.Pt(-5, 0)), 0}, {p, 0}, {p, 1}, {p, 0}}
	for _, s := range steps {
		msg := []byte{5, s.mask, 0, 0, 0, 0}
		binary.BigEndian.PutUint16(msg[2:], uint16(s.at.X))
		binary.BigEndian.PutUint16(msg[4:], uint16(s.at.Y))
		if err := c.write(msg); err != nil {
			return err
		}
		time.Sleep(c.ClickHold)
	}
	return nil
}

// Type presses and releases a key for each character of s. Only Latin-1
// characters are supported; their keysym equals the character code.
func (c *Client) Type(s string) error {
	for _, ch := range s {
		if ch > 0xff {
			return fmt.Errorf("cannot type %q: only Latin-1 is supported", ch)
		}
		if err := c.Key(Key(ch)); err != nil {
			return err
		}
	}
	return nil
}

// Key presses and releases one key.
func (c *Client) Key(k Key) error {
	for _, down := range []byte{1, 0} {
		msg := []byte{4, down, 0, 0, 0, 0, 0, 0}
		binary.BigEndian.PutUint32(msg[4:], uint32(k))
		if err := c.write(msg); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) handshake(password string) error {
	ver := make([]byte, 12)
	if _, err := io.ReadFull(c.r, ver); err != nil {
		return fmt.Errorf("read version: %w", err)
	}
	if !bytes.HasPrefix(ver, []byte("RFB 003.")) {
		return fmt.Errorf("not an RFB server: %q", ver)
	}
	if _, err := c.conn.Write([]byte("RFB 003.003\n")); err != nil {
		return err
	}

	var secType uint32
	if err := binary.Read(c.r, binary.BigEndian, &secType); err != nil {
		return fmt.Errorf("read security type: %w", err)
	}
	switch secType {
	case 0:
		reason, _ := c.readString()
		return fmt.Errorf("server refused connection: %s", reason)
	case 2:
		challenge := make([]byte, 16)
		if _, err := io.ReadFull(c.r, challenge); err != nil {
			return err
		}
		if _, err := c.conn.Write(authResponse(password, challenge)); err != nil {
			return err
		}
		var result uint32
		if err := binary.Read(c.r, binary.BigEndian, &result); err != nil {
			return fmt.Errorf("read auth result: %w", err)
		}
		if result != 0 {
			return errors.New("authentication failed")
		}
	default:
		return fmt.Errorf("unsupported security type %d", secType)
	}

	// ClientInit with shared=1 so other viewers stay connected.
	if _, err := c.conn.Write([]byte{1}); err != nil {
		return err
	}
	var si struct {
		Width, Height uint16
		PixelFormat   [16]byte
	}
	if err := binary.Read(c.r, binary.BigEndian, &si); err != nil {
		return fmt.Errorf("read server init: %w", err)
	}
	if _, err := c.readString(); err != nil {
		return err
	}
	c.fb = image.NewRGBA(image.Rect(0, 0, int(si.Width), int(si.Height)))

	// SetPixelFormat: 32bpp, depth 24, little-endian, true colour,
	// RGB shifts 16/8/0. Then SetEncodings: Raw only.
	msg := []byte{0, 0, 0, 0, 32, 24, 0, 1, 0, 255, 0, 255, 0, 255, 16, 8, 0, 0, 0, 0}
	msg = append(msg, 2, 0, 0, 1, 0, 0, 0, 0)
	_, err := c.conn.Write(msg)
	return err
}

func (c *Client) request(r image.Rectangle, incremental bool) error {
	r = r.Intersect(c.fb.Bounds())
	msg := make([]byte, 10)
	msg[0] = 3
	if incremental {
		msg[1] = 1
	}
	binary.BigEndian.PutUint16(msg[2:], uint16(r.Min.X))
	binary.BigEndian.PutUint16(msg[4:], uint16(r.Min.Y))
	binary.BigEndian.PutUint16(msg[6:], uint16(r.Dx()))
	binary.BigEndian.PutUint16(msg[8:], uint16(r.Dy()))
	return c.write(msg)
}

// readUpdate reads server messages until one framebuffer update has been
// applied to the mirror. It waits at most wait for a message to start;
// once one starts, it is read in full so the stream stays in sync. A
// timeout while waiting for a message to start leaves the connection
// usable. Any other error breaks it.
func (c *Client) readUpdate(wait time.Duration) error {
	if c.broken != nil {
		return c.broken
	}
	for {
		c.conn.SetReadDeadline(time.Now().Add(wait))
		msgType, err := c.r.ReadByte()
		if err != nil {
			if isTimeout(err) {
				return err
			}
			return c.fail(fmt.Errorf("vnc read: %v", err))
		}
		c.conn.SetReadDeadline(time.Now().Add(bodyTimeout))
		done, err := c.readMessage(msgType)
		if err != nil {
			// %v, not %w: a stall inside a message is not a harmless timeout.
			return c.fail(fmt.Errorf("vnc read: %v", err))
		}
		if done {
			return nil
		}
	}
}

// readMessage reads the rest of one server message. It reports true for
// a framebuffer update.
func (c *Client) readMessage(msgType byte) (bool, error) {
	switch msgType {
	case 0: // FramebufferUpdate
		hdr := make([]byte, 3)
		if _, err := io.ReadFull(c.r, hdr); err != nil {
			return false, err
		}
		for i := 0; i < int(binary.BigEndian.Uint16(hdr[1:])); i++ {
			if err := c.readRect(); err != nil {
				return false, err
			}
		}
		return true, nil
	case 1: // SetColourMapEntries
		hdr := make([]byte, 5)
		if _, err := io.ReadFull(c.r, hdr); err != nil {
			return false, err
		}
		_, err := io.CopyN(io.Discard, c.r, int64(binary.BigEndian.Uint16(hdr[3:]))*6)
		return false, err
	case 2: // Bell
		return false, nil
	case 3: // ServerCutText
		if _, err := io.CopyN(io.Discard, c.r, 3); err != nil {
			return false, err
		}
		_, err := c.readString()
		return false, err
	default:
		return false, fmt.Errorf("unknown server message type %d", msgType)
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
	c.PixelBytes += int64(rect.W) * int64(rect.H) * 4
	row := make([]byte, int(rect.W)*4)
	for y := 0; y < int(rect.H); y++ {
		if _, err := io.ReadFull(c.r, row); err != nil {
			return err
		}
		for x := 0; x < int(rect.W); x++ {
			p := row[x*4:]
			o := c.fb.PixOffset(int(rect.X)+x, int(rect.Y)+y)
			c.fb.Pix[o], c.fb.Pix[o+1], c.fb.Pix[o+2], c.fb.Pix[o+3] = p[2], p[1], p[0], 255
		}
	}
	return nil
}

func (c *Client) crop(r image.Rectangle) *image.RGBA {
	r = r.Intersect(c.fb.Bounds())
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

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}
