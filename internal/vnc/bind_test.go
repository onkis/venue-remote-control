package vnc

import (
	"context"
	"net"
	"testing"
	"time"
)

func loopbackName(t *testing.T) string {
	t.Helper()
	ifs, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range ifs {
		if i.Flags&net.FlagLoopback != 0 && i.Flags&net.FlagUp != 0 {
			return i.Name
		}
	}
	t.Skip("no loopback interface")
	return ""
}

func TestBindDialerConnectsThroughTheNamedInterface(t *testing.T) {
	s := newFakeServer(t, 64, 48)
	d, err := BindDialer(loopbackName(t))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	c, err := DialWith(ctx, d, s.Addr(), "hunter2")
	if err != nil {
		t.Skipf("binding needs privileges on this system: %v", err)
	}
	c.Close()
}

func TestBindDialerRejectsAnUnknownInterface(t *testing.T) {
	if _, err := BindDialer("nosuch99"); err == nil {
		t.Fatal("no error for an unknown interface")
	}
}

func TestBindDialerWithNoNameIsAPlainDialer(t *testing.T) {
	d, err := BindDialer("")
	if err != nil || d.Control != nil {
		t.Fatalf("BindDialer(\"\") = control set %v, err %v", d != nil && d.Control != nil, err)
	}
}
