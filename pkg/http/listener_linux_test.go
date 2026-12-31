package http

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

const (
	tcpEstablished = 0x01
	tcpListen      = 0x0A
)

// tcpRow is one server-side line of /proc/net/tcp.
type tcpRow struct {
	remote         string
	state          int64
	unsent, unread int64
	inode          string
}

// tcpRows are the rows whose local port is the listener's.
func tcpRows(t *testing.T, l net.Listener) []tcpRow {
	t.Helper()
	text, err := os.ReadFile("/proc/net/tcp")
	if err != nil {
		t.Fatal(err)
	}
	local := fmt.Sprintf(":%04X", l.Addr().(*net.TCPAddr).Port)
	var rows []tcpRow
	for _, line := range strings.Split(string(text), "\n") {
		f := strings.Fields(line)
		if len(f) < 10 || !strings.HasSuffix(f[1], local) {
			continue
		}
		tx, rx, _ := strings.Cut(f[4], ":")
		rows = append(rows, tcpRow{f[2], hexField(t, f[3]), hexField(t, tx), hexField(t, rx), f[9]})
	}
	return rows
}

func hexField(t *testing.T, s string) int64 {
	t.Helper()
	n, err := strconv.ParseInt(s, 16, 64)
	if err != nil {
		t.Fatalf("/proc/net/tcp: %v", err)
	}
	return n
}

// closedUnsent are the remote ends of the connections the server has closed
// and the kernel still holds bytes for.
func closedUnsent(t *testing.T, l net.Listener) map[string]bool {
	t.Helper()
	held := map[string]bool{}
	for _, row := range tcpRows(t, l) {
		if row.state != tcpEstablished && row.state != tcpListen && row.unsent > 0 {
			held[row.remote] = true
		}
	}
	return held
}

func setCloseWait(t *testing.T, d time.Duration) {
	old := closeWait
	closeWait = d
	t.Cleanup(func() { closeWait = old })
}

// dialSmall connects with a receive buffer too small for the kernel to take a
// whole answer that nobody reads.
func dialSmall(t *testing.T, l net.Listener) net.Conn {
	t.Helper()
	dialer := net.Dialer{Control: func(_, _ string, raw syscall.RawConn) error {
		var set error
		if err := raw.Control(func(fd uintptr) {
			set = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF, 4096)
		}); err != nil {
			return err
		}
		return set
	}}
	conn, err := dialer.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

const closedAnswer = 60 << 10

// serveClosed answers every request with closedAnswer bytes, and counts them.
func serveClosed(t *testing.T, l net.Listener) *atomic.Int32 {
	reached := new(atomic.Int32)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached.Add(1)
		w.Header().Set("Content-Length", strconv.Itoa(closedAnswer))
		w.Write(make([]byte, closedAnswer))
	})}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	return reached
}

func askToClose(t *testing.T, conn net.Conn) {
	t.Helper()
	if _, err := io.WriteString(conn, "GET / HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
}

// readClosed reads a whole answer and the clean end after it.
func readClosed(t *testing.T, conn net.Conn) {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	reader := bufio.NewReader(conn)
	res, err := http.ReadResponse(reader, nil)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(res.Body)
	if err != nil || len(body) != closedAnswer {
		t.Fatalf("read %d of %d bytes, error %v", len(body), closedAnswer, err)
	}
	if _, err := reader.ReadByte(); err != io.EOF {
		t.Errorf("after the answer: %v, want io.EOF", err)
	}
}

func TestLimitsN2Buffers(t *testing.T) {
	l := LimitListener(localListener(t), 1)
	dialTo(t, l)
	conn := wantAccepted(t, "a client", acceptOne(t, l), 5*time.Second)

	raw, err := conn.(*limitConn).Conn.(*net.TCPConn).SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	if err := raw.Control(func(fd uintptr) {
		for name, opt := range map[string]int{"SO_SNDBUF": syscall.SO_SNDBUF, "SO_RCVBUF": syscall.SO_RCVBUF} {
			got, err := syscall.GetsockoptInt(int(fd), syscall.SOL_SOCKET, opt)
			if err != nil || got != 131072 {
				t.Errorf("%s = %d (error %v), want 131072", name, got, err)
			}
		}
		clamp, err := syscall.GetsockoptInt(int(fd), syscall.IPPROTO_TCP, syscall.TCP_WINDOW_CLAMP)
		release, _ := os.ReadFile("/proc/sys/kernel/osrelease")
		t.Logf("TCP_WINDOW_CLAMP = %d (error %v) on Linux %s", clamp, err, release)
	}); err != nil {
		t.Fatal(err)
	}
}

func TestLimitsN6Queue(t *testing.T) {
	const allowed, more = 128, 1000
	l := LimitListener(localListener(t), allowed)
	srv := &http.Server{Handler: http.NotFoundHandler()}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })

	for range allowed {
		dialTo(t, l)
	}
	accepted := func() int {
		n := 0
		for _, row := range tcpRows(t, l) {
			if row.state == tcpEstablished && row.inode != "0" {
				n++
			}
		}
		return n
	}
	if !waitFor(5*time.Second, func() bool { return accepted() == allowed }) {
		t.Fatalf("%d connections accepted, want %d", accepted(), allowed)
	}

	ctx, stop := context.WithCancel(context.Background())
	var clients sync.WaitGroup
	defer clients.Wait()
	defer stop()
	for range more {
		clients.Add(1)
		go func() {
			defer clients.Done()
			conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", l.Addr().String())
			if err != nil {
				return
			}
			defer context.AfterFunc(ctx, func() { conn.Close() })()
			defer conn.Close()
			for chunk := make([]byte, 4096); err == nil; {
				_, err = conn.Write(chunk)
			}
		}()
	}
	time.Sleep(3 * time.Second)

	waiting, most := 0, int64(0)
	for _, row := range tcpRows(t, l) {
		if row.state == tcpEstablished && row.inode == "0" {
			waiting++
			most = max(most, row.unread)
		}
	}
	t.Logf("%d connections waiting, the fullest with %d unread bytes", waiting, most)
	if waiting == 0 || waiting > 130 {
		t.Errorf("%d connections waiting, want 1 to 130", waiting)
	}
	if most == 0 || most > 16384 {
		t.Errorf("a waiting connection holds %d unread bytes, want 1 to 16384", most)
	}
}

func TestLimitsN7Closed(t *testing.T) {
	setCloseWait(t, time.Second)

	t.Run("never read", func(t *testing.T) {
		const allowed, clients = 4, 20
		l := LimitListener(localListener(t), allowed)
		reached := serveClosed(t, l)
		start := time.Now()
		for range clients {
			askToClose(t, dialSmall(t, l))
		}

		// A row in two samples running was held between them, so counting only
		// those is not misled by one freed and another taken during a sample.
		last, atHalf, looked := map[string]bool{}, 0, false
		for time.Since(start) < 10*time.Second && (!looked || reached.Load() < clients) {
			now := closedUnsent(t, l)
			both := 0
			for remote := range now {
				if last[remote] {
					both++
				}
			}
			if both > allowed {
				t.Fatalf("%d closed connections hold unsent bytes at once, want at most %d", both, allowed)
			}
			if !looked && time.Since(start) >= 500*time.Millisecond {
				atHalf, looked = len(now), true
			}
			last = now
			time.Sleep(5 * time.Millisecond)
		}
		if atHalf == 0 {
			t.Error("no closed connection held unsent bytes after 500 ms, so nothing was tested")
		}
		if got := reached.Load(); got != clients {
			t.Errorf("%d of %d requests reached the handler within 10 s", got, clients)
		}
	})

	t.Run("read late", func(t *testing.T) {
		l := LimitListener(localListener(t), 1)
		serveClosed(t, l)
		client := dialSmall(t, l)
		askToClose(t, client)
		if !waitFor(900*time.Millisecond, func() bool { return len(closedUnsent(t, l)) == 1 }) {
			t.Fatal("the closed connection never held unsent bytes")
		}
		time.Sleep(200 * time.Millisecond)
		readClosed(t, client)
	})
}

func TestLimitsN7Prompt(t *testing.T) {
	l := LimitListener(localListener(t), 1)
	serveClosed(t, l)
	start := time.Now()
	for range 10 {
		client := dialTo(t, l)
		askToClose(t, client)
		readClosed(t, client)
	}
	if took := time.Since(start); took >= 2*time.Second {
		t.Errorf("ten answers read in turn took %v, want under 2 s", took)
	}
}

func TestLimitsN7BlockedWrite(t *testing.T) {
	setCloseWait(t, time.Second)
	l := LimitListener(localListener(t), 1)
	dialSmall(t, l)
	conn := wantAccepted(t, "the first client", acceptOne(t, l), 5*time.Second)
	wrote := make(chan error, 1)
	go func() {
		_, err := conn.Write(make([]byte, 8<<20))
		wrote <- err
	}()
	select {
	case err := <-wrote:
		t.Fatalf("Write returned (error %v) with nobody reading", err)
	case <-time.After(300 * time.Millisecond):
	}

	dialTo(t, l)
	second := acceptOne(t, l)
	closed := time.Now()
	conn.Close()
	select {
	case err := <-wrote:
		if err == nil {
			t.Error("the blocked Write returned no error")
		}
		if took := time.Since(closed); took > 200*time.Millisecond {
			t.Errorf("the blocked Write returned %v after Close, want within 200 ms", took)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not end the blocked Write")
	}
	wantWaiting(t, "the second client", second, time.Until(closed.Add(500*time.Millisecond)))
	wantAccepted(t, "the second client", second, time.Until(closed.Add(2*time.Second)))
}

func TestLimitsN7BlockedRead(t *testing.T) {
	l := LimitListener(localListener(t), 1)
	dialSmall(t, l)
	conn := wantAccepted(t, "the client", acceptOne(t, l), 5*time.Second)
	if _, err := conn.Write(make([]byte, closedAnswer)); err != nil {
		t.Fatal(err)
	}
	read := make(chan error, 1)
	go func() {
		_, err := conn.Read(make([]byte, 1))
		read <- err
	}()
	select {
	case err := <-read:
		t.Fatalf("Read returned (error %v) with nothing sent", err)
	case <-time.After(100 * time.Millisecond):
	}

	conn.Close()
	select {
	case err := <-read:
		if err == nil {
			t.Error("the blocked Read returned no error")
		}
	case <-time.After(time.Second):
		t.Error("Close did not end the blocked Read within 1 s")
	}
}

// A client that resets its connection holds no bytes in the kernel, so its
// slot must not wait out the 15 s.
func TestLimitsN7Reset(t *testing.T) {
	for _, when := range []string{"before the close", "during the wait"} {
		t.Run(when, func(t *testing.T) {
			l := LimitListener(localListener(t), 1)
			client := dialSmall(t, l)
			conn := wantAccepted(t, "the client", acceptOne(t, l), 5*time.Second)
			if _, err := conn.Write(make([]byte, closedAnswer)); err != nil {
				t.Fatal(err)
			}
			reset := func() {
				client.(*net.TCPConn).SetLinger(0)
				client.Close()
			}
			dialTo(t, l)
			next := acceptOne(t, l)
			if when == "before the close" {
				reset()
				conn.Close()
			} else {
				conn.Close()
				wantWaiting(t, "the next client", next, 200*time.Millisecond)
				reset()
			}
			wantAccepted(t, "the next client", next, time.Second)
		})
	}
}
