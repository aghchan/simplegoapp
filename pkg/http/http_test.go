package http

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

const g1Max = 1024

func g1Server(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func TestG1BodyAtLimit(t *testing.T) {
	want := bytes.Repeat([]byte("a"), g1Max)
	srv := g1Server(t, func(w http.ResponseWriter, r *http.Request) {
		w.(http.Flusher).Flush()
		w.Write(want)
	})

	status, body, err := GetBytes(context.Background(), srv.URL, g1Max)
	if err != nil || status != 200 || !bytes.Equal(body, want) {
		t.Fatalf("got status=%d len=%d err=%v", status, len(body), err)
	}
}

func TestG1BodyOverLimitStopsRead(t *testing.T) {
	writeFailed := make(chan struct{})
	srv := g1Server(t, func(w http.ResponseWriter, r *http.Request) {
		f := w.(http.Flusher)
		f.Flush()
		if _, err := w.Write(bytes.Repeat([]byte("a"), g1Max+1)); err != nil {
			close(writeFailed)
			return
		}
		f.Flush()
		chunk := bytes.Repeat([]byte("b"), 32<<10)
		for written := 0; written < 64<<20; written += len(chunk) {
			if _, err := w.Write(chunk); err != nil {
				close(writeFailed)
				return
			}
			f.Flush()
		}
	})

	_, _, err := GetBytes(context.Background(), srv.URL, g1Max)
	if !errors.Is(err, errBodyTooLarge) {
		t.Fatalf("err = %v, want errBodyTooLarge", err)
	}
	select {
	case <-writeFailed:
	case <-time.After(2 * time.Second):
		t.Fatal("server kept writing after the limit was exceeded")
	}
}

func TestG1ContentLengthOverLimit(t *testing.T) {
	release := make(chan struct{})
	srv := g1Server(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(g1Max+1))
		w.(http.Flusher).Flush()
		<-release
	})
	t.Cleanup(func() { close(release) })

	start := time.Now()
	_, _, err := GetBytes(context.Background(), srv.URL, g1Max)
	if !errors.Is(err, errBodyTooLarge) {
		t.Fatalf("err = %v, want errBodyTooLarge", err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("took %v, body was read before refusing", time.Since(start))
	}
}

func TestG1ContentLengthAtLimit(t *testing.T) {
	want := bytes.Repeat([]byte("a"), g1Max)
	srv := g1Server(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(g1Max))
		w.(http.Flusher).Flush()
		w.Write(want)
	})

	status, body, err := GetBytes(context.Background(), srv.URL, g1Max)
	if err != nil || status != 200 || !bytes.Equal(body, want) {
		t.Fatalf("got status=%d len=%d err=%v", status, len(body), err)
	}
}

func TestG1ErrorStatus(t *testing.T) {
	srv := g1Server(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		w.(http.Flusher).Flush()
		w.Write([]byte("x"))
	})

	status, body, err := GetBytes(context.Background(), srv.URL, g1Max)
	if err != nil || status != 500 || string(body) != "x" {
		t.Fatalf("got status=%d body=%q err=%v", status, body, err)
	}
}

func TestG1RedirectNotFollowed(t *testing.T) {
	var hits atomic.Int32
	target := g1Server(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	})
	srv := g1Server(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	})

	status, _, err := GetBytes(context.Background(), srv.URL, g1Max)
	if err != nil || status != 302 {
		t.Fatalf("got status=%d err=%v", status, err)
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("redirect target hit %d times", n)
	}
}

func TestG1ContextDeadline(t *testing.T) {
	srv := g1Server(t, func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	})
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, _, err := GetBytes(ctx, srv.URL, g1Max)
	if err == nil {
		t.Fatal("expected an error")
	}
	if d := time.Since(start); d >= 200*time.Millisecond {
		t.Fatalf("took %v, want < 200ms", d)
	}
}

func TestG1GETStillFollowsRedirect(t *testing.T) {
	target := g1Server(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"ok":true}`))
	})
	srv := g1Server(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	})

	var resp struct{ OK bool }
	if err := GET(srv.URL, nil, &resp); err != nil || !resp.OK {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
}
