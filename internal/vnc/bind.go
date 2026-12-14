package vnc

import (
	"fmt"
	"net"
	"syscall"
)

// BindDialer returns a dialer whose connections leave through the named
// network interface (for example "en0"), whatever the routing table
// says. It is for machines where a VPN claims the route to the console.
// An empty name returns a plain dialer.
func BindDialer(iface string) (*net.Dialer, error) {
	d := &net.Dialer{}
	if iface == "" {
		return d, nil
	}
	ifi, err := net.InterfaceByName(iface)
	if err != nil {
		return nil, fmt.Errorf("bind interface %q: %w", iface, err)
	}
	d.Control = func(network, _ string, rc syscall.RawConn) error {
		var serr error
		if err := rc.Control(func(fd uintptr) { serr = bindToInterface(fd, network, ifi) }); err != nil {
			return err
		}
		if serr != nil {
			return fmt.Errorf("bind to interface %s: %w", ifi.Name, serr)
		}
		return nil
	}
	return d, nil
}
