package http

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/http"
	"time"
)

const (
	// unreadBodyWait is how long a client has to finish its body once its
	// answer is ready.
	unreadBodyWait = 250 * time.Millisecond

	// maxUnreadBody is net/http's own bound on the body it discards to keep a
	// connection.
	maxUnreadBody = 256 << 10
)

// BodyGrace ends an unread body's hold on its connection 250 ms after the
// answer is ready, where net/http waits for the server's read timeout. A client
// still sending by then gets its answer and then a closed connection. It is the
// outermost layer that wraps the writer: the ones inside it do not unwrap.
func BodyGrace(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength == 0 {
			next.ServeHTTP(w, r)
			return
		}
		gw := &graceWriter{ResponseWriter: w, body: r.Body}
		// deferred, because net/http waits for the body after a panic too
		defer gw.settle()
		next.ServeHTTP(gw, r)
	})
}

// graceWriter settles the request's body before the first write of its answer.
// A write that takes an answer past 2,048 bytes makes net/http read the body
// itself, so waiting for the handler to return would be too late.
type graceWriter struct {
	http.ResponseWriter
	body     io.Reader
	settled  bool
	hijacked bool
}

func (this *graceWriter) Write(b []byte) (int, error) {
	this.settle()
	return this.ResponseWriter.Write(b)
}

func (this *graceWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, rw, err := http.NewResponseController(this.ResponseWriter).Hijack()
	if err == nil {
		this.hijacked = true
	}
	return conn, rw, err
}

// Unwrap lets http.ResponseController reach the server's writer.
func (this *graceWriter) Unwrap() http.ResponseWriter { return this.ResponseWriter }

// settle gives the rest of the body its 250 ms to arrive, once.
func (this *graceWriter) settle() {
	// a deadline would end a websocket's reads
	if this.settled || this.hijacked {
		return
	}
	this.settled = true

	// Before the write below: a test recorder has no deadline to set, and even an
	// empty write would add a Content-Type to its answer.
	conn := http.NewResponseController(this.ResponseWriter)
	if err := conn.SetReadDeadline(time.Now().Add(unreadBodyWait)); err != nil {
		return // the read would have no end
	}
	// Commits the status, so that the read does not ask a client that expects a
	// 100 for its body.
	this.ResponseWriter.Write(nil)
	_, err := io.CopyN(io.Discard, this.body, maxUnreadBody)
	if errors.Is(err, io.EOF) || errors.Is(err, http.ErrBodyReadAfterClose) {
		// Past the body's end net/http keeps a read waiting on the connection. A
		// deadline that ran out there would cancel the next request's context.
		conn.SetReadDeadline(time.Time{})
	}
}
