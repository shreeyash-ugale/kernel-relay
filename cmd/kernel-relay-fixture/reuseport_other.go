//go:build !linux

package main

import (
	"net"
)

func reusePortListener(address string) (net.Listener, error) {
	return net.Listen("tcp", address)
}
