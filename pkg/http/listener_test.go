package http

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func localListener(t *testing.T) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

func dialTo(t *testing.T, l net.Listener) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

type acceptResult struct {
	conn net.Conn
	err  error
}

// acceptOne runs one Accept. The end of the test ends it and closes what it
// accepted.
func acceptOne(t *testing.T, l net.Listener) <-chan acceptResult {
	got, done := make(chan acceptResult, 1), make(chan net.Conn, 1)
	go func() {
		conn, err := l.Accept()
		done <- conn
		got <- acceptResult{conn, err}
	}()
	t.Cleanup(func() {
		l.Close()
		if conn := <-done; conn != nil {
			conn.Close()
		}
	})
	return got
}

func wantAccepted(t *testing.T, what string, got <-chan acceptResult, within time.Duration) net.Conn {
	t.Helper()
	select {
	case res := <-got:
		if res.err != nil {
			t.Fatalf("%s: Accept: %v", what, res.err)
		}
		return res.conn
	case <-time.After(within):
		t.Fatalf("%s: Accept did not return within %v", what, within)
	}
	return nil
}

func wantWaiting(t *testing.T, what string, got <-chan acceptResult, during time.Duration) {
	t.Helper()
	select {
	case res := <-got:
		t.Fatalf("%s: Accept returned (error %v) with every slot taken", what, res.err)
	case <-time.After(during):
	}
}

func wantListenerClosed(t *testing.T, got <-chan acceptResult) {
	t.Helper()
	select {
	case res := <-got:
		if !errors.Is(res.err, net.ErrClosed) {
			t.Errorf("Accept after Close: error %v, want net.ErrClosed", res.err)
		}
	case <-time.After(time.Second):
		t.Error("Accept did not return within 1 s of the listener's Close")
	}
}

func ask(t *testing.T, conn net.Conn) {
	t.Helper()
	if _, err := io.WriteString(conn, "GET / HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
}

// answered reports whether a whole 204 arrives on conn within d.
func answered(conn net.Conn, d time.Duration) bool {
	conn.SetReadDeadline(time.Now().Add(d))
	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	return err == nil && res.StatusCode == http.StatusNoContent
}

func TestLimitsN1Cap(t *testing.T) {
	l := LimitListener(localListener(t), 2)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(l) }()
	t.Cleanup(func() { srv.Close() })

	var clients [4]net.Conn
	for i := range clients {
		clients[i] = dialTo(t, l)
		ask(t, clients[i])
		if i < 2 && !answered(clients[i], 5*time.Second) {
			t.Fatalf("client %d of 2 allowed got no answer", i+1)
		}
	}
	if answered(clients[2], 300*time.Millisecond) {
		t.Fatal("a third client was answered with both connections held")
	}
	clients[0].Close()
	if !answered(clients[2], 5*time.Second) {
		t.Fatal("the third client got no answer once a connection closed")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		t.Errorf("Shutdown with a client waiting: %v", err)
	}
	select {
	case err := <-served:
		if !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("Serve: %v, want http.ErrServerClosed", err)
		}
	case <-time.After(time.Second):
		t.Error("Serve did not return after Shutdown")
	}
}

func TestLimitsN1CloseEndsTheWait(t *testing.T) {
	l := LimitListener(localListener(t), 1)
	dialTo(t, l)
	wantAccepted(t, "the first connection", acceptOne(t, l), 5*time.Second)

	dialTo(t, l)
	waiting := acceptOne(t, l)
	wantWaiting(t, "the second connection", waiting, 100*time.Millisecond)
	l.Close()
	wantListenerClosed(t, waiting)
}

// failOnce is a listener whose first Accept returns err.
type failOnce struct {
	net.Listener
	err    error
	failed atomic.Bool
}

func (this *failOnce) Accept() (net.Conn, error) {
	if this.failed.CompareAndSwap(false, true) {
		return nil, this.err
	}
	return this.Listener.Accept()
}

func TestLimitsN1Slots(t *testing.T) {
	refused := errors.New("accept failed")
	l := LimitListener(&failOnce{Listener: localListener(t), err: refused}, 1)
	for range 3 {
		dialTo(t, l)
	}

	if _, err := l.Accept(); !errors.Is(err, refused) {
		t.Fatalf("first Accept: error %v, want the listener's own", err)
	}
	first := wantAccepted(t, "after a failed Accept", acceptOne(t, l), 5*time.Second)
	if err := first.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
	if err := first.Close(); !errors.Is(err, net.ErrClosed) {
		t.Errorf("second Close: error %v, want net.ErrClosed", err)
	}
	wantAccepted(t, "after the close", acceptOne(t, l), 5*time.Second)
	wantWaiting(t, "after a second Close of one connection", acceptOne(t, l), 300*time.Millisecond)
}

// fixedConn is a TCP listener whose Accept returns one connection.
type fixedConn struct {
	*net.TCPListener
	conn net.Conn
}

func (this fixedConn) Accept() (net.Conn, error) { return this.conn, nil }

func TestLimitsN4AllFail(t *testing.T) {
	tcp := localListener(t)
	conn := dialTo(t, tcp)
	conn.Close()
	tcp.Close()

	l := LimitListener(fixedConn{tcp.(*net.TCPListener), conn}, 1)
	got := wantAccepted(t, "a connection already closed", acceptOne(t, l), time.Second)
	if inner := got.(*limitConn).Conn; inner != conn {
		t.Errorf("Accept returned %v, want the listener's connection", inner)
	}
	got.Close()
	wantAccepted(t, "after its Close", acceptOne(t, l), time.Second)
}

func TestLimitsCloseWrite(t *testing.T) {
	l := LimitListener(localListener(t), 1)
	client := dialTo(t, l)
	conn := wantAccepted(t, "a client", acceptOne(t, l), 5*time.Second)

	half, ok := conn.(interface{ CloseWrite() error })
	if !ok {
		t.Fatal("the accepted connection has no CloseWrite")
	}
	if err := half.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	client.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := client.Read(make([]byte, 1)); err != io.EOF {
		t.Errorf("client's read: %v, want io.EOF", err)
	}
	if _, err := io.WriteString(client, "x"); err != nil {
		t.Fatal(err)
	}
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadFull(conn, make([]byte, 1)); err != nil {
		t.Errorf("server's read after CloseWrite: %v", err)
	}
}
