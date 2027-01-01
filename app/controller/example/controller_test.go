package controller

import (
	"errors"
	"net"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/logger"
)

func TestSocketEndsAfterItsLife(t *testing.T) {
	life := socketLife
	socketLife = 100 * time.Millisecond
	t.Cleanup(func() { socketLife = life })

	controller := SocketController{Controller: http.Controller{Logger: logger.NewService()}}
	returned := make(chan struct{})
	srv := httptest.NewServer(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, req *nethttp.Request) {
		defer close(returned)
		controller.SOCKET(w, req)
	}))
	defer srv.Close()

	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.WriteMessage(websocket.TextMessage, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	if _, answer, err := conn.ReadMessage(); err != nil || string(answer) != `{"testingSample":"wooo"}` {
		t.Fatalf("first answer = %q, %v", answer, err)
	}

	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _, err = conn.ReadMessage()
	var timeout net.Error
	if err == nil || (errors.As(err, &timeout) && timeout.Timeout()) {
		t.Errorf("the next read ended with %v, want the socket closed by the server within 2 s", err)
	}
	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		t.Error("the handler has not returned 2 s after the socket's life ended")
	}
}

// A handler waiting to send to a client that has stopped reading never reaches
// the read whose deadline would end it. The writes stall here on the server's
// side of the connection, since how soon a real one fills is the kernel's to say.
func TestSocketEndsAfterItsLifeWhenTheClientStopsReading(t *testing.T) {
	life := socketLife
	socketLife = 300 * time.Millisecond
	t.Cleanup(func() { socketLife = life })

	controller := SocketController{Controller: http.Controller{Logger: logger.NewService()}}
	returned := make(chan struct{})
	srv := httptest.NewUnstartedServer(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, req *nethttp.Request) {
		defer close(returned)
		controller.SOCKET(w, req)
	}))
	listener := &stallingListener{Listener: srv.Listener}
	srv.Listener = listener
	srv.Start()
	defer srv.Close()

	start := time.Now()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.WriteMessage(websocket.TextMessage, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	if _, answer, err := conn.ReadMessage(); err != nil || string(answer) != `{"testingSample":"wooo"}` {
		t.Fatalf("first answer = %q, %v", answer, err)
	}

	// one answer stalls in the write, one waits on the channel, and the
	// handler waits to send the third
	listener.stalled.Store(true)
	for range 5 {
		if err := conn.WriteMessage(websocket.TextMessage, []byte(`{}`)); err != nil {
			t.Fatal(err)
		}
	}

	select {
	case <-returned:
	case <-time.After(time.Until(start.Add(socketLife + 2*time.Second))):
		t.Error("the handler has not returned 2 s after the socket's life ended")
	}
}

// stallingListener accepts connections whose writes, once stalled is set,
// move nothing and end only at their deadline or when the connection closes.
type stallingListener struct {
	net.Listener

	stalled atomic.Bool
}

func (this *stallingListener) Accept() (net.Conn, error) {
	conn, err := this.Listener.Accept()
	if err != nil {
		return nil, err
	}

	return &stallingConn{Conn: conn, stalled: &this.stalled, closed: make(chan struct{})}, nil
}

type stallingConn struct {
	net.Conn

	stalled *atomic.Bool
	closed  chan struct{}
	close   sync.Once

	mu       sync.Mutex
	deadline time.Time
}

func (this *stallingConn) Write(b []byte) (int, error) {
	for this.stalled.Load() {
		this.mu.Lock()
		deadline := this.deadline
		this.mu.Unlock()
		if !deadline.IsZero() && !time.Now().Before(deadline) {
			return 0, os.ErrDeadlineExceeded
		}

		select {
		case <-this.closed:
			return 0, net.ErrClosed
		case <-time.After(5 * time.Millisecond):
		}
	}

	return this.Conn.Write(b)
}

func (this *stallingConn) SetWriteDeadline(deadline time.Time) error {
	this.mu.Lock()
	this.deadline = deadline
	this.mu.Unlock()

	return this.Conn.SetWriteDeadline(deadline)
}

func (this *stallingConn) SetDeadline(deadline time.Time) error {
	this.mu.Lock()
	this.deadline = deadline
	this.mu.Unlock()

	return this.Conn.SetDeadline(deadline)
}

func (this *stallingConn) Close() error {
	this.close.Do(func() { close(this.closed) })

	return this.Conn.Close()
}
