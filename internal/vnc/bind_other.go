//go:build !darwin && !linux

package vnc

import (
	"errors"
	"net"
)

func bindToInterface(uintptr, string, *net.Interface) error {
	return errors.New("binding to an interface is not supported on this system")
}
