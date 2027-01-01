package app

import (
	"bufio"
	"fmt"
	"io"
	"net"
	nethttp "net/http"
	"net/http/httptest"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
)

// dialSmall connects with a receive buffer too small for the kernels to take a
// whole answer that nobody reads.
func dialSmall(t *testing.T, address string) net.Conn {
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
	conn, err := dialer.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func TestLimitsS1Unread(t *testing.T) {
	const answer = 1 << 20
	held := newHoldRoutes()
	iss := authtest.NewIssuer(t)
	var returned atomic.Int32
	app, _ := newLimitsApp(t, limitsOptions{
		limits: headerNamed + quickRefill + "  subject_in_flight: 2\n",
		iss:    iss,
		routes: []interface{}{held.spec(), specMount(func(r *Router) {
			r.HandleFunc("/v1/large", func(w nethttp.ResponseWriter, _ *nethttp.Request) {
				defer returned.Add(1)
				w.Write(make([]byte, answer))
			})
		})},
		services: []interface{}{auth.NewService},
	})
	people := apartSubjects(t, app, iss, 2)
	h := app.Handler()
	srv := httptest.NewUnstartedServer(h)
	srv.Listener = pkghttp.LimitListener(srv.Listener, app.limits.Connections)
	srv.Start()
	defer srv.Close()

	var conns []net.Conn
	// closed first: the server's Close waits for its answers to end
	defer func() {
		for _, conn := range conns {
			conn.Close()
		}
	}()
	for _, address := range []string{"10.0.0.1", "10.0.0.2"} {
		conn := dialSmall(t, srv.Listener.Addr().String())
		conns = append(conns, conn)
		if _, err := fmt.Fprintf(conn, "GET /v1/large HTTP/1.1\r\nHost: x\r\n%s: %s\r\nAuthorization: %s\r\n\r\n",
			addressHeader, address, people[0]["Authorization"]); err != nil {
			t.Fatal(err)
		}
	}
	if !waitFor(10*time.Second, func() bool { return returned.Load() == 2 }) {
		t.Fatalf("%d handlers returned, want 2", returned.Load())
	}

	third := from(h, "10.0.0.3")
	for end := time.Now().Add(300 * time.Millisecond); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		wantLimited(t, do(third, "GET", "/v1/ok", people[0]), 429, "with both answers unread")
		if t.Failed() {
			return
		}
	}
	expectStatus(t, do(third, "GET", "/v1/ok", people[1]), 200, "another person")

	conns[0].SetReadDeadline(time.Now().Add(30 * time.Second))
	res, err := nethttp.ReadResponse(bufio.NewReader(conns[0]), nil)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := io.Copy(io.Discard, res.Body); err != nil || res.StatusCode != 200 || n != answer {
		t.Fatalf("status %d, read %d bytes, error %v; want 200 and %d", res.StatusCode, n, err, answer)
	}
	waitServed(t, third, people[0], "once one answer is read")
}
