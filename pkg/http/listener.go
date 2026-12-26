package http

import (
	"errors"
	"net"
	"sync"
	"time"
)

// connBuffer is what a connection's kernel buffers are set to, each way. Linux
// doubles it.
const connBuffer = 64 << 10

// closeWait is how long a closed connection's client has to take the bytes the
// kernel still holds for it. LimitListener reads it once.
var closeWait = 15 * time.Second

// LimitListener bounds the connections of l to n, each counted from its accept
// until it is closed. At the cap a new connection waits in the kernel with no
// answer. It also bounds what the kernel holds: every TCP connection's buffers
// and, on Linux, the queue of connections not yet accepted and the unsent bytes
// of closed ones. A connection closed with bytes its client has not
// acknowledged stays counted until the client has them, or for 15 s, after
// which they are discarded. Each connection has CloseWrite, which net/http needs
// to end a refusal without a reset.
func LimitListener(l net.Listener, n int) net.Listener {
	shortQueue(l)
	return &limitListener{
		Listener: l,
		slots:    make(chan struct{}, n),
		closed:   make(chan struct{}),
		wait:     closeWait,
	}
}

type limitListener struct {
	net.Listener
	slots  chan struct{}
	closed chan struct{}
	once   sync.Once
	wait   time.Duration
}

func (this *limitListener) Accept() (net.Conn, error) {
	select {
	case this.slots <- struct{}{}:
	case <-this.closed:
		return nil, net.ErrClosed
	}
	conn, err := this.Listener.Accept()
	if err != nil {
		this.free()
		return nil, err
	}
	// A failure leaves the kernel's own sizes, and the connection works.
	if tcp, ok := conn.(*net.TCPConn); ok {
		tcp.SetReadBuffer(connBuffer)
		tcp.SetWriteBuffer(connBuffer)
	}
	return &limitConn{Conn: conn, wait: this.wait, free: this.free}, nil
}

func (this *limitListener) Close() error {
	this.once.Do(func() { close(this.closed) })
	return this.Listener.Close()
}

func (this *limitListener) free() { <-this.slots }

type limitConn struct {
	net.Conn
	wait time.Duration
	free func()
	once sync.Once
}

// CloseWrite ends the sending side only. Without it net/http closes a
// connection it has refused outright, and the client meets a reset in place of
// the refusal.
func (this *limitConn) CloseWrite() error {
	if half, ok := this.Conn.(interface{ CloseWrite() error }); ok {
		return half.CloseWrite()
	}
	return errors.ErrUnsupported
}

// Close returns at once, whether or not the kernel still holds bytes.
func (this *limitConn) Close() error {
	err := net.ErrClosed
	this.once.Do(func() { err = this.close() })
	return err
}

func (this *limitConn) close() error {
	tcp, ok := this.Conn.(*net.TCPConn)
	if !ok || !holdsUnsent(tcp) {
		defer this.free()
		return this.Conn.Close()
	}
	// The caller is done with the connection, so nothing may go on using it.
	tcp.SetDeadline(time.Now())
	go this.drain(tcp)
	return nil
}

// drain closes the connection, and only then frees its slot, once the client
// has every byte or the wait is over. No event tells when a client has
// acknowledged them, so it polls, soon at first: most take them at once.
func (this *limitConn) drain(tcp *net.TCPConn) {
	defer this.free()
	end := time.Now().Add(this.wait)
	for delay := 5 * time.Millisecond; ; delay = min(2*delay, 100*time.Millisecond) {
		left := time.Until(end)
		if left <= 0 {
			tcp.SetLinger(0)
			break
		}
		time.Sleep(min(delay, left))
		if !holdsUnsent(tcp) {
			break
		}
	}
	tcp.Close()
}

// holdsUnsent ends the sending side of a connection whose client has not
// acknowledged every byte, and reports whether it is one. A client's reset
// drops the bytes but not the kernel's count of them; CloseWrite then fails.
func holdsUnsent(tcp *net.TCPConn) bool {
	return unsent(tcp) > 0 && tcp.CloseWrite() == nil
}
