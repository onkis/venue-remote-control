package vnc

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"image"
	"image/color"
	"io"
	"net"
	"sync"
	"testing"
	"time"
)

// fakeServer imitates the console's UltraVNC server closely enough to
// test the client: RFB 3.6 greeting, VNC auth with a fixed challenge, and
// UltraVNC's caching, where a non-incremental update request is answered
// from a cached copy that only an incremental request refreshes.
type fakeServer struct {
	t  *testing.T
	ln net.Listener

	mu      sync.Mutex
	live    *image.RGBA // what is really on screen
	cache   *image.RGBA // what a non-incremental request returns
	shared  []byte
	pointer []pointerEvent
	keys    []keyEvent
	onClick func(p image.Point, live *image.RGBA)
	onEvent func(kind string) // "key" or "pointer", in arrival order

	conns    []net.Conn
	requests [][]updateRequest // per connection, in order
	truncate bool              // cut the next update short and hang up
}

type pointerEvent struct {
	Mask byte
	At   image.Point
}

type keyEvent struct {
	Down bool
	Sym  uint32
}

// fakeChallenge and fakeResponse are the openssl-derived vector for the
// password "hunter2" (see TestAuthResponse).
var (
	fakeChallenge, _ = hex.DecodeString("000102030405060708090a0b0c0d0e0f")
	fakeResponse, _  = hex.DecodeString("ae2ffb6b2fdd58fb77567977d8d5ece4")
)

func newFakeServer(t *testing.T, w, h int) *fakeServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &fakeServer{t: t, ln: ln, live: image.NewRGBA(image.Rect(0, 0, w, h))}
	fill(s.live, s.live.Bounds(), color.RGBA{0, 0, 64, 255})
	s.cache = cloneRGBA(s.live)
	go s.serve()
	t.Cleanup(func() { ln.Close() })
	return s
}

func (s *fakeServer) Addr() string { return s.ln.Addr().String() }

// Paint changes the live screen. The cache is not touched, as with UltraVNC.
func (s *fakeServer) Paint(r image.Rectangle, c color.RGBA) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fill(s.live, r, c)
}

// Requests returns the update requests received on each connection.
func (s *fakeServer) Requests() [][]updateRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([][]updateRequest, len(s.requests))
	for i, r := range s.requests {
		out[i] = append([]updateRequest(nil), r...)
	}
	return out
}

// TruncateNextUpdate makes the server send half of its next update and
// then close the connection.
func (s *fakeServer) TruncateNextUpdate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.truncate = true
}

// DropConnections closes every open connection.
func (s *fakeServer) DropConnections() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.conns {
		c.Close()
	}
	s.conns = nil
}

func (s *fakeServer) Pointer() []pointerEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]pointerEvent(nil), s.pointer...)
}

func (s *fakeServer) Keys() []keyEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]keyEvent(nil), s.keys...)
}

func (s *fakeServer) Shared() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.shared...)
}

func (s *fakeServer) serve() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.handle(conn)
	}
}

type updateRequest struct {
	incremental bool
	r           image.Rectangle
}

func (s *fakeServer) handle(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	w, h := s.live.Bounds().Dx(), s.live.Bounds().Dy()
	s.mu.Lock()
	s.conns = append(s.conns, conn)
	id := len(s.requests)
	s.requests = append(s.requests, nil)
	if id > 0 {
		// A new connection gets a fresh screen (spike 00). The first
		// connection keeps whatever cache the test set up.
		s.cache = cloneRGBA(s.live)
	}
	s.mu.Unlock()

	conn.Write([]byte("RFB 003.006\n"))
	ver := make([]byte, 12)
	if _, err := io.ReadFull(r, ver); err != nil {
		return
	}
	binary.Write(conn, binary.BigEndian, uint32(2))
	conn.Write(fakeChallenge)
	resp := make([]byte, 16)
	if _, err := io.ReadFull(r, resp); err != nil {
		return
	}
	if !bytes.Equal(resp, fakeResponse) {
		binary.Write(conn, binary.BigEndian, uint32(1))
		return
	}
	binary.Write(conn, binary.BigEndian, uint32(0))

	shared, err := r.ReadByte()
	if err != nil {
		return
	}
	s.mu.Lock()
	s.shared = append(s.shared, shared)
	s.mu.Unlock()

	init := make([]byte, 4, 24)
	binary.BigEndian.PutUint16(init[0:], uint16(w))
	binary.BigEndian.PutUint16(init[2:], uint16(h))
	init = append(init, 32, 32, 0, 1, 0, 255, 0, 255, 0, 255, 16, 8, 0, 0, 0, 0)
	conn.Write(init)
	name := "fake-venue"
	binary.Write(conn, binary.BigEndian, uint32(len(name)))
	conn.Write([]byte(name))

	// Read client messages on their own goroutine so pending incremental
	// requests can be answered when the live screen changes.
	reqs := make(chan updateRequest, 64)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.readClient(r, reqs)
	}()

	var pending []updateRequest
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-done:
			return
		case req := <-reqs:
			s.mu.Lock()
			s.requests[id] = append(s.requests[id], req)
			s.mu.Unlock()
			if !req.incremental {
				s.mu.Lock()
				data := s.cache
				s.mu.Unlock()
				writeUpdate(conn, data, req.r)
				continue
			}
			pending = append(pending, req)
		case <-tick.C:
		}
		// Answer pending incremental requests whose region has changed.
		s.mu.Lock()
		var keep []updateRequest
		for _, req := range pending {
			if regionEqual(s.live, s.cache, req.r) {
				keep = append(keep, req)
				continue
			}
			copyRegion(s.cache, s.live, req.r)
			if s.truncate {
				s.truncate = false
				var buf bytes.Buffer
				writeUpdate(&buf, s.cache, req.r)
				conn.Write(buf.Bytes()[:buf.Len()/2])
				conn.Close()
				s.mu.Unlock()
				return
			}
			writeUpdate(conn, s.cache, req.r)
		}
		pending = keep
		s.mu.Unlock()
	}
}

func (s *fakeServer) readClient(r *bufio.Reader, reqs chan<- updateRequest) {
	for {
		msgType, err := r.ReadByte()
		if err != nil {
			return
		}
		switch msgType {
		case 0: // SetPixelFormat
			io.CopyN(io.Discard, r, 19)
		case 2: // SetEncodings
			hdr := make([]byte, 3)
			io.ReadFull(r, hdr)
			io.CopyN(io.Discard, r, int64(binary.BigEndian.Uint16(hdr[1:]))*4)
		case 3: // FramebufferUpdateRequest
			b := make([]byte, 9)
			if _, err := io.ReadFull(r, b); err != nil {
				return
			}
			x, y := int(binary.BigEndian.Uint16(b[1:])), int(binary.BigEndian.Uint16(b[3:]))
			w, h := int(binary.BigEndian.Uint16(b[5:])), int(binary.BigEndian.Uint16(b[7:]))
			reqs <- updateRequest{incremental: b[0] == 1, r: image.Rect(x, y, x+w, y+h)}
		case 4: // KeyEvent
			b := make([]byte, 7)
			if _, err := io.ReadFull(r, b); err != nil {
				return
			}
			s.mu.Lock()
			s.keys = append(s.keys, keyEvent{Down: b[0] == 1, Sym: binary.BigEndian.Uint32(b[3:])})
			if s.onEvent != nil {
				s.onEvent("key")
			}
			s.mu.Unlock()
		case 5: // PointerEvent
			b := make([]byte, 5)
			if _, err := io.ReadFull(r, b); err != nil {
				return
			}
			ev := pointerEvent{Mask: b[0], At: image.Pt(int(binary.BigEndian.Uint16(b[1:])), int(binary.BigEndian.Uint16(b[3:])))}
			s.mu.Lock()
			wasDown := len(s.pointer) > 0 && s.pointer[len(s.pointer)-1].Mask&1 == 1
			s.pointer = append(s.pointer, ev)
			if s.onEvent != nil {
				s.onEvent("pointer")
			}
			if wasDown && ev.Mask&1 == 0 && s.onClick != nil {
				s.onClick(ev.At, s.live)
			}
			s.mu.Unlock()
		default:
			s.t.Errorf("fake server: unexpected client message %d", msgType)
			return
		}
	}
}

// writeUpdate sends one Raw rectangle of img in 32bpp little-endian BGRX.
func writeUpdate(w io.Writer, img *image.RGBA, r image.Rectangle) {
	r = r.Intersect(img.Bounds())
	var buf bytes.Buffer
	buf.Write([]byte{0, 0, 0, 1})
	hdr := make([]byte, 12)
	binary.BigEndian.PutUint16(hdr[0:], uint16(r.Min.X))
	binary.BigEndian.PutUint16(hdr[2:], uint16(r.Min.Y))
	binary.BigEndian.PutUint16(hdr[4:], uint16(r.Dx()))
	binary.BigEndian.PutUint16(hdr[6:], uint16(r.Dy()))
	buf.Write(hdr) // encoding 0 = Raw
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := img.RGBAAt(x, y)
			buf.Write([]byte{c.B, c.G, c.R, 0})
		}
	}
	w.Write(buf.Bytes())
}

func fill(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

func regionEqual(a, b *image.RGBA, r image.Rectangle) bool {
	r = r.Intersect(a.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		if !bytes.Equal(a.Pix[a.PixOffset(r.Min.X, y):a.PixOffset(r.Max.X, y)], b.Pix[b.PixOffset(r.Min.X, y):b.PixOffset(r.Max.X, y)]) {
			return false
		}
	}
	return true
}

func copyRegion(dst, src *image.RGBA, r image.Rectangle) {
	r = r.Intersect(src.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		copy(dst.Pix[dst.PixOffset(r.Min.X, y):dst.PixOffset(r.Max.X, y)], src.Pix[src.PixOffset(r.Min.X, y):src.PixOffset(r.Max.X, y)])
	}
}

func cloneRGBA(img *image.RGBA) *image.RGBA {
	out := image.NewRGBA(img.Bounds())
	copy(out.Pix, img.Pix)
	return out
}
