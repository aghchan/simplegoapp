package http

import (
	"net"
	"syscall"
	"unsafe"
)

const (
	// queueLength replaces the system's somaxconn, often 4,096, which net.Listen
	// asks for.
	queueLength = 128
	// queueBuffer is the receive buffer of a waiting connection, which takes the
	// listening socket's. Linux doubles it.
	queueBuffer = 8 << 10
)

// shortQueue bounds what the kernel holds for connections not yet accepted: how
// many wait, and the bytes each may have sent. A failure leaves the kernel's own
// sizes.
func shortQueue(l net.Listener) {
	socket, ok := l.(syscall.Conn)
	if !ok {
		return
	}
	raw, err := socket.SyscallConn()
	if err != nil {
		return
	}
	raw.Control(func(fd uintptr) {
		syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF, queueBuffer)
		syscall.Listen(int(fd), queueLength)
	})
}

// unsent is how many bytes the kernel holds that conn's client has not
// acknowledged, 0 when it cannot say. It uses syscall because golang.org/x/sys
// is not a direct dependency.
func unsent(conn *net.TCPConn) int {
	raw, err := conn.SyscallConn()
	if err != nil {
		return 0
	}
	var held int32
	raw.Control(func(fd uintptr) {
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TIOCOUTQ, uintptr(unsafe.Pointer(&held)))
		if errno != 0 {
			held = 0
		}
	})
	return int(held)
}
