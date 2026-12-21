package http

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/http/apierror"
)

//go:embed testdata/pages
var testPages embed.FS

// valuePage is package-level, as an app's pages are, for TestW15Concurrent.
var valuePage = NewPage(testPages, "testdata/pages/value.html")

var wantPageHeaders = http.Header{
	"Content-Type":            {"text/html; charset=utf-8"},
	"Content-Security-Policy": {"default-src 'none'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; form-action 'self'; frame-ancestors 'none'; base-uri 'none'"},
	"X-Content-Type-Options":  {"nosniff"},
	"Referrer-Policy":         {"no-referrer"},
	"Cache-Control":           {"no-store"},
}

// spyWriter counts WriteHeader and Write calls, which a recorder does not
// report.
type spyWriter struct {
	*httptest.ResponseRecorder
	headerCalls, writeCalls int
}

func (this *spyWriter) WriteHeader(status int) {
	this.headerCalls++
	this.ResponseRecorder.WriteHeader(status)
}

func (this *spyWriter) Write(b []byte) (int, error) {
	this.writeCalls++
	return this.ResponseRecorder.Write(b)
}

// pageRequest is a GET carrying a request id, as RequestID leaves it.
func pageRequest() *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/page", nil)
	return r.WithContext(context.WithValue(r.Context(), RequestIDKey, "rid-w15"))
}

// wantInternalProblem checks rec holds exactly the 500 problem Problem writes
// for apierror.Internal.
func wantInternalProblem(t *testing.T, rec *httptest.ResponseRecorder, r *http.Request) {
	t.Helper()
	want := httptest.NewRecorder()
	apierror.Write(want, r, apierror.Internal("internal server error"))
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if rec.Body.String() != want.Body.String() {
		t.Errorf("body = %.200q, want %q", rec.Body.String(), want.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", got)
	}
}

func TestW15Headers(t *testing.T) {
	for _, status := range []int{200, 404, 410, 599} {
		rec := httptest.NewRecorder()
		Controller{Logger: &levelLogger{}}.RenderPage(rec, pageRequest(), status, valuePage, "hello")

		if rec.Code != status {
			t.Errorf("status = %d, want %d", rec.Code, status)
		}
		if !reflect.DeepEqual(rec.Header(), wantPageHeaders) {
			t.Errorf("status %d: headers = %v, want %v", status, rec.Header(), wantPageHeaders)
		}
		if got := rec.Body.String(); got != "<p>hello</p>" {
			t.Errorf("status %d: body = %q", status, got)
		}
	}
}

func TestW15StatusPanics(t *testing.T) {
	for _, status := range []int{0, 99, 199, 204, 304, 600} {
		spy := &spyWriter{ResponseRecorder: httptest.NewRecorder()}
		func() {
			defer func() {
				p := recover()
				if p == nil {
					t.Errorf("status %d: no panic", status)
					return
				}
				if !strings.Contains(fmt.Sprint(p), "testdata/pages/value.html") {
					t.Errorf("status %d: panic %q lacks the page's name", status, p)
				}
			}()
			Controller{Logger: &levelLogger{}}.RenderPage(spy, pageRequest(), status, valuePage, "hello")
		}()

		if spy.headerCalls != 0 || spy.writeCalls != 0 {
			t.Errorf("status %d: %d WriteHeader and %d Write calls, want none", status, spy.headerCalls, spy.writeCalls)
		}
		if spy.Body.Len() != 0 || len(spy.Header()) != 0 {
			t.Errorf("status %d: body %q, headers %v, want none", status, spy.Body.String(), spy.Header())
		}
	}
}

func TestW15Escapes(t *testing.T) {
	rec := httptest.NewRecorder()
	Controller{Logger: &levelLogger{}}.RenderPage(rec, pageRequest(), http.StatusOK, valuePage, "<script>alert(1)</script>")

	if got, want := rec.Body.String(), "<p>&lt;script&gt;alert(1)&lt;/script&gt;</p>"; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

func TestW15Concurrent(t *testing.T) {
	const pairs = 200
	var wg sync.WaitGroup
	errs := make(chan string, 2*pairs)
	for i := 0; i < pairs; i++ {
		for _, side := range []string{"a", "b"} {
			wg.Add(1)
			go func(value string) {
				defer wg.Done()
				rec := httptest.NewRecorder()
				Controller{Logger: &levelLogger{}}.RenderPage(rec, pageRequest(), http.StatusOK, valuePage, value)
				if got, want := rec.Body.String(), "<p>"+value+"</p>"; got != want {
					errs <- fmt.Sprintf("body = %q, want %q", got, want)
				}
			}(fmt.Sprintf("value-%d-%s", i, side))
		}
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
}

func TestW15ParsePanics(t *testing.T) {
	defer func() {
		p := recover()
		if p == nil {
			t.Fatal("NewPage did not panic")
		}
		if !strings.Contains(fmt.Sprint(p), "testdata/pages/broken.html") {
			t.Errorf("panic %q lacks the template's name", p)
		}
	}()
	NewPage(testPages, "testdata/pages/broken.html")
}

// failingData's Fail method ends the template's run with an error holding a
// marker.
type failingData struct{}

func (failingData) Fail() (string, error) {
	return "", errors.New("MARKER-w15-fail")
}

func TestW15FailureAndSize(t *testing.T) {
	const limit = 1 << 20
	fail := NewPage(testPages, "testdata/pages/fail.html")
	raw := NewPage(testPages, "testdata/pages/raw.html")
	// pageText is a page of n bytes whose text starts with a marker.
	pageText := func(n int) string {
		const marker = "MARKER-w15-page"
		return marker + strings.Repeat("a", n-len(marker))
	}

	cases := []struct {
		name string
		page *Page
		data any
	}{
		{"template error", fail, failingData{}},
		{"over size", raw, pageText(limit + 1)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			log := &levelLogger{}
			rec := httptest.NewRecorder()
			r := pageRequest()
			Controller{Logger: log}.RenderPage(rec, r, http.StatusOK, c.page, c.data)

			wantInternalProblem(t, rec, r)
			l := oneLine(t, log, "page render failed")
			wantKeys(t, l, "page", "request_id")
			wantValue(t, l, "page", c.page.name)
			wantValue(t, l, "request_id", "rid-w15")
			if len(log.lines()) != 1 {
				t.Errorf("%d lines, want 1:\n%s", len(log.lines()), log.text())
			}
			if text := log.text(); strings.Contains(text, "MARKER") || strings.Contains(text, "error calling") {
				t.Errorf("error or page text in log:\n%s", text)
			}
			if strings.Contains(rec.Body.String(), "MARKER") || strings.Contains(rec.Body.String(), "aaaa") {
				t.Errorf("page text in response: %.200q", rec.Body.String())
			}
		})
	}

	t.Run("at size", func(t *testing.T) {
		log := &levelLogger{}
		rec := httptest.NewRecorder()
		text := pageText(limit)
		Controller{Logger: log}.RenderPage(rec, pageRequest(), http.StatusGone, raw, text)

		if rec.Code != http.StatusGone {
			t.Errorf("status = %d, want 410", rec.Code)
		}
		if rec.Body.Len() != limit || rec.Body.String() != text {
			t.Errorf("body is %d bytes, want the %d-byte page", rec.Body.Len(), limit)
		}
		if len(log.lines()) != 0 {
			t.Errorf("logged:\n%s", log.text())
		}
	})
}

// chunkData drives chunk.html: one Chunk call, 1 KiB of output, per round.
type chunkData struct {
	Rounds []struct{}
	calls  *atomic.Int64
}

func (this chunkData) Chunk() string {
	this.calls.Add(1)
	return strings.Repeat("c", 1024)
}

func TestW15StopsAtBound(t *testing.T) {
	page := NewPage(testPages, "testdata/pages/chunk.html")
	data := chunkData{Rounds: make([]struct{}, 10*1024+1), calls: &atomic.Int64{}}
	rec := httptest.NewRecorder()
	r := pageRequest()
	Controller{Logger: &levelLogger{}}.RenderPage(rec, r, http.StatusOK, page, data)

	wantInternalProblem(t, rec, r)
	if n := data.calls.Load(); n > 1026 {
		t.Errorf("Chunk called %d times, want at most 1026", n)
	}
}
