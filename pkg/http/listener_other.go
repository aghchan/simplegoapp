//go:build !linux

package http

import "net"

// shortQueue does nothing: only Linux, the host's system, is bounded.
func shortQueue(net.Listener) {}

// unsent is always 0, so a connection closes at once.
func unsent(*net.TCPConn) int { return 0 }
