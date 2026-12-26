package webapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
)

const (
	inlineOne = "window.a = 1 < 2 && \"\u00e9\";"
	inlineTwo = "\n  import('/app.js');\n"
	indexHTML = "<!doctype html><html><head><title>t</title><script>" + inlineOne + "</script>" +
		"<script src=\"/app.js\" defer></script></head><body><div id=\"root\"></div>" +
		"<script type=\"module\">" + inlineTwo + "</script></body></html>"
	appJS  = "console.log('app')"
	secret = "bytes nobody may read"
)

// policyRest is the policy after script-src's sources.
const policyRest = "; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

type logLine struct {
	level, msg string
	kvs        []interface{}
}

type fakeLogger struct {
	mu   sync.Mutex
	logs []logLine
}

func (this *fakeLogger) record(level, msg string, kvs []interface{}) {
	this.mu.Lock()
	defer this.mu.Unlock()
	this.logs = append(this.logs, logLine{level, msg, kvs})
}

func (this *fakeLogger) Info(msg string, kvs ...interface{})  { this.record("info", msg, kvs) }
func (this *fakeLogger) Warn(msg string, kvs ...interface{})  { this.record("warn", msg, kvs) }
func (this *fakeLogger) Error(msg string, kvs ...interface{}) { this.record("error", msg, kvs) }
func (this *fakeLogger) Fatal(msg string, kvs ...interface{}) { this.record("fatal", msg, kvs) }

// only returns the one line logged.
func (this *fakeLogger) only(t *testing.T) logLine {
	t.Helper()
	this.mu.Lock()
	defer this.mu.Unlock()
	if len(this.logs) != 1 {
		t.Fatalf("logged %d lines, want 1: %v", len(this.logs), this.logs)
	}
	return this.logs[0]
}

func file(body string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(body)} }

func testDist() fstest.MapFS {
	return fstest.MapFS{"index.html": file(indexHTML), "app.js": file(appJS)}
}

// ask sends one request for path, set as given and not cleaned.
func ask(h http.Handler, method, path string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/", nil)
	r.URL.Path = path
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func scriptHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

func etagOf(body string) string {
	sum := sha256.Sum256([]byte(body))
	return `"` + hex.EncodeToString(sum[:])[:32] + `"`
}

// wantHeaders checks the four headers every answer carries.
func wantHeaders(t *testing.T, rec *httptest.ResponseRecorder, policy string) {
	t.Helper()
	for name, want := range map[string]string{
		"Content-Security-Policy": policy,
		"X-Content-Type-Options":  "nosniff",
		"Referrer-Policy":         "no-referrer",
		"Cache-Control":           "no-cache",
	} {
		if got := rec.Header().Values(name); !slices.Equal(got, []string{want}) {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func wantProblem(t *testing.T, rec *httptest.ResponseRecorder, status int, detail string) {
	t.Helper()
	var p struct {
		Status int    `json:"status"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("not a problem: %v: %.200s", err, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("Content-Type = %q", ct)
	}
	if rec.Code != status || p.Status != status || p.Detail != detail {
		t.Errorf("got %d %+v, want %d %q", rec.Code, p, status, detail)
	}
	if etag := rec.Header().Get("ETag"); etag != "" {
		t.Errorf("ETag = %s on a problem", etag)
	}
}

func wantNoSecret(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if strings.Contains(rec.Body.String(), secret) {
		t.Errorf("the answer holds the secret: %.200s", rec.Body)
	}
}

func wantIndex(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusOK || rec.Body.String() != indexHTML {
		t.Errorf("got %d %.200s, want index.html", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
}

// panicOf returns what New panics with, or nil.
func panicOf(dist fs.FS, production bool, log *fakeLogger) (got any) {
	defer func() { got = recover() }()
	New(dist, production, log)
	return nil
}

func TestV1Headers(t *testing.T) {
	h := New(testDist(), true, &fakeLogger{})
	policy := "default-src 'self'; script-src 'self' " + scriptHash(inlineOne) + " " + scriptHash(inlineTwo) + policyRest

	for path, body := range map[string]string{"/": indexHTML, "/app.js": appJS, "/trips/42": indexHTML} {
		t.Run(path, func(t *testing.T) {
			rec := ask(h, http.MethodGet, path)
			if rec.Code != http.StatusOK || rec.Body.String() != body {
				t.Fatalf("got %d %.200s", rec.Code, rec.Body)
			}
			wantHeaders(t, rec, policy)
			etag := rec.Header().Get("ETag")
			if etag != etagOf(body) {
				t.Errorf("ETag = %s, want %s", etag, etagOf(body))
			}

			rec = ask(h, http.MethodGet, path, "If-None-Match", etag)
			if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
				t.Errorf("If-None-Match: got %d with %d bytes, want 304 with none", rec.Code, rec.Body.Len())
			}
			wantHeaders(t, rec, policy)
			if got := rec.Header().Get("ETag"); got != etag {
				t.Errorf("304 ETag = %s, want %s", got, etag)
			}

			// net/http drops Cache-Control and ETag from the 416 it writes itself.
			rec = ask(h, http.MethodGet, path, "Range", "bytes=9999999-")
			if rec.Code != http.StatusOK || rec.Body.String() != body {
				t.Errorf("Range: got %d %.200s, want the whole file", rec.Code, rec.Body)
			}
			wantHeaders(t, rec, policy)
		})
	}

	t.Run("/missing.js", func(t *testing.T) {
		rec := ask(h, http.MethodGet, "/missing.js")
		wantProblem(t, rec, http.StatusNotFound, "no such route")
		wantHeaders(t, rec, policy)
	})

	t.Run("no inline script", func(t *testing.T) {
		h := New(fstest.MapFS{"index.html": file("<script src=\"/a.js\"></script>")}, true, &fakeLogger{})
		wantHeaders(t, ask(h, http.MethodGet, "/"), "default-src 'self'; script-src 'self'"+policyRest)
	})
}

func TestV2Types(t *testing.T) {
	types := map[string]string{
		"a.html": "text/html; charset=utf-8", "a.js": "text/javascript; charset=utf-8",
		"a.css": "text/css; charset=utf-8", "a.json": "application/json", "a.map": "application/json",
		"a.txt": "text/plain; charset=utf-8", "a.svg": "image/svg+xml", "a.png": "image/png",
		"a.jpg": "image/jpeg", "a.jpeg": "image/jpeg", "a.gif": "image/gif", "a.webp": "image/webp",
		"a.ico": "image/x-icon", "a.woff": "font/woff", "a.woff2": "font/woff2", "a.ttf": "font/ttf",
		"a.otf": "font/otf", "a.wasm": "application/wasm",
		"UPPER.PNG": "image/png", "a.xyz": "application/octet-stream", "noextension": "application/octet-stream",
	}
	dist := testDist()
	for name := range types {
		dist["assets/"+name] = file("bytes of " + name)
	}
	h := New(dist, true, &fakeLogger{})

	for name, want := range types {
		t.Run(name, func(t *testing.T) {
			body := "bytes of " + name
			rec := ask(h, http.MethodGet, "/assets/"+name)
			if rec.Code != http.StatusOK || rec.Body.String() != body {
				t.Errorf("GET: got %d %q", rec.Code, rec.Body)
			}
			if got := rec.Header().Get("Content-Type"); got != want {
				t.Errorf("GET: Content-Type = %q, want %q", got, want)
			}

			rec = ask(h, http.MethodHead, "/assets/"+name)
			if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
				t.Errorf("HEAD: got %d with %d bytes, want 200 with none", rec.Code, rec.Body.Len())
			}
			if got := rec.Header().Get("Content-Type"); got != want {
				t.Errorf("HEAD: Content-Type = %q, want %q", got, want)
			}
			if got := rec.Header().Get("Content-Length"); got != strconv.Itoa(len(body)) {
				t.Errorf("HEAD: Content-Length = %q, want %d", got, len(body))
			}
			if got := rec.Header().Get("ETag"); got != etagOf(body) {
				t.Errorf("HEAD: ETag = %s, want %s", got, etagOf(body))
			}
		})
	}
}

func TestV3Fallback(t *testing.T) {
	dist := testDist()
	dist["assets/a.js"] = file("a")
	h := New(dist, true, &fakeLogger{})

	for _, path := range []string{"/", "/trips/42", "/signin", "/assets", "/assets/", "/v1.2/trips", "/v1.2/"} {
		t.Run(path, func(t *testing.T) { wantIndex(t, ask(h, http.MethodGet, path)) })
	}
	t.Run("/missing.js", func(t *testing.T) {
		wantProblem(t, ask(h, http.MethodGet, "/missing.js"), http.StatusNotFound, "no such route")
	})
}

func TestV6NoIndex(t *testing.T) {
	const missing = "app.WebApp: index.html missing from the web export"
	dist := func() fstest.MapFS {
		return fstest.MapFS{"config.yml": file(secret), ".env": file(secret)}
	}

	t.Run("production", func(t *testing.T) {
		if got := panicOf(dist(), true, &fakeLogger{}); got != missing {
			t.Errorf("panic = %v, want %q", got, missing)
		}
	})

	t.Run("elsewhere", func(t *testing.T) {
		log := &fakeLogger{}
		h := New(dist(), false, log)
		for _, path := range []string{"/", "/config.yml", "/.env"} {
			rec := ask(h, http.MethodGet, path)
			wantProblem(t, rec, http.StatusServiceUnavailable, "web app not built")
			wantNoSecret(t, rec)
			wantHeaders(t, rec, "default-src 'self'; script-src 'self'"+policyRest)
		}
		if line := log.only(t); line.msg != "app.WebApp: no web export" {
			t.Errorf("logged %v", line)
		}
	})

	t.Run("a directory that does not exist", func(t *testing.T) {
		h := New(os.DirFS(filepath.Join(t.TempDir(), "dist")), false, &fakeLogger{})
		wantProblem(t, ask(h, http.MethodGet, "/"), http.StatusServiceUnavailable, "web app not built")
	})

	t.Run("index.html is not a regular file", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "real.html"), []byte(indexHTML), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("real.html", filepath.Join(dir, "index.html")); err != nil {
			t.Fatal(err)
		}
		if got := panicOf(os.DirFS(dir), true, &fakeLogger{}); got != missing {
			t.Errorf("symlink: panic = %v, want %q", got, missing)
		}
		if got := panicOf(fstest.MapFS{"index.html/a.js": file("a")}, true, &fakeLogger{}); got != missing {
			t.Errorf("directory: panic = %v, want %q", got, missing)
		}
	})

	t.Run("over a bound", func(t *testing.T) {
		dist := manyFiles(10_001)
		if got := panicOf(dist, false, &fakeLogger{}); got != nil {
			t.Errorf("panic = %v, want none", got)
		}
	})
}

// manyFiles is n one-byte files, none of them index.html.
func manyFiles(n int) fstest.MapFS {
	dist := fstest.MapFS{}
	for i := range n {
		dist[fmt.Sprintf("f%d.txt", i)] = file("x")
	}
	return dist
}

// openedFS records the names opened through it.
type openedFS struct {
	fs.FS
	names []string
}

func (this *openedFS) Open(name string) (fs.File, error) {
	this.names = append(this.names, name)
	return this.FS.Open(name)
}

func TestV7Bounds(t *testing.T) {
	const maxBytes = 32 << 20
	sized := func(total int) fstest.MapFS {
		return fstest.MapFS{
			"index.html":        file(indexHTML),
			"big.js":            {Data: bytes.Repeat([]byte("a"), total-len(indexHTML))},
			".skipped/huge.bin": file("not counted"),
		}
	}
	counted := func(total int) fstest.MapFS {
		dist := manyFiles(total - 1)
		dist["index.html"] = file(indexHTML)
		dist[".skipped"] = file("not counted")
		return dist
	}

	t.Run("at the bound", func(t *testing.T) {
		for name, c := range map[string]struct {
			dist         fs.FS
			files, bytes int
		}{
			"32 MiB":       {sized(maxBytes), 2, maxBytes},
			"10,000 files": {counted(10_000), 10_000, 9_999 + len(indexHTML)},
		} {
			t.Run(name, func(t *testing.T) {
				log := &fakeLogger{}
				wantIndex(t, ask(New(c.dist, true, log), http.MethodGet, "/"))
				line := log.only(t)
				got := fmt.Sprint(line.level, " ", line.msg, " ", line.kvs)
				want := fmt.Sprintf("info app.WebApp: web export loaded [files %d bytes %d]", c.files, c.bytes)
				if got != want {
					t.Errorf("logged %q, want %q", got, want)
				}
			})
		}
	})

	t.Run("one byte over", func(t *testing.T) {
		dist := &openedFS{FS: sized(maxBytes + 1)}
		// index.html sorts after big.js, so the walk passes the bound on it.
		if got, want := panicOf(dist, false, &fakeLogger{}), "app.WebApp: the web export is over 32 MiB"; got != want {
			t.Errorf("panic = %v, want %q", got, want)
		}
		if slices.Contains(dist.names, "index.html") {
			t.Errorf("read the file that passes the bound: %q", dist.names)
		}
	})

	t.Run("one file over", func(t *testing.T) {
		if got, want := panicOf(counted(10_001), false, &fakeLogger{}), "app.WebApp: the web export is over 10,000 files"; got != want {
			t.Errorf("panic = %v, want %q", got, want)
		}
	})
}

// writeDist writes a dist beside secret.txt and returns its path.
func writeDist(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "dist")
	if err := os.MkdirAll(filepath.Join(dir, ".well-hidden"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"secret.txt":             secret,
		"dist/index.html":        indexHTML,
		"dist/.env":              secret,
		"dist/.well-hidden/x.js": secret,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("../secret.txt", filepath.Join(dir, "link.js")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("..", filepath.Join(dir, "up")); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestV7NotServed(t *testing.T) {
	log := &fakeLogger{}
	h := New(os.DirFS(writeDist(t)), true, log)
	if got, want := fmt.Sprint(log.only(t).kvs), fmt.Sprintf("[files 1 bytes %d]", len(indexHTML)); got != want {
		t.Errorf("kept %s, want %s", got, want)
	}
	for _, path := range []string{"/link.js", "/.well-hidden/x.js", "/.env", "/up/secret.txt"} {
		rec := ask(h, http.MethodGet, path)
		wantProblem(t, rec, http.StatusNotFound, "no such route")
		wantNoSecret(t, rec)
	}
}

func TestV8Outside(t *testing.T) {
	h := New(os.DirFS(writeDist(t)), true, &fakeLogger{})
	for _, path := range []string{"/../secret.txt", "/..", "//secret.txt", "/trips/../../secret.txt"} {
		rec := ask(h, http.MethodGet, path)
		wantProblem(t, rec, http.StatusNotFound, "no such route")
		wantNoSecret(t, rec)
	}
}
