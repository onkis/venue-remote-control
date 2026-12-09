package vnc

import (
	"net"
	"syscall"
)

func bindToInterface(fd uintptr, _ string, ifi *net.Interface) error {
	return syscall.SetsockoptString(int(fd), syscall.SOL_SOCKET, syscall.SO_BINDTODEVICE, ifi.Name)
}
