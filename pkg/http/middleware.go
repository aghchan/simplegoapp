package http

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/aghchan/simplegoapp/pkg/http/apierror"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/pagectx"
)

type Middleware func(http.Handler) http.Handler

type ctxKey string

const RequestIDKey ctxKey = "request_id"

// Chain wraps h with mws, first entry outermost.
func Chain(h http.Handler, mws ...Middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

// validRequestID reports whether id is 1-64 bytes, each in A-Z a-z 0-9 . _ -.
func validRequestID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '.', c == '_', c == '-':
		default:
			return false
		}
	}
	return true
}

func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-Id")
		if !validRequestID(id) {
			b := make([]byte, 8)
			rand.Read(b)
			id = hex.EncodeToString(b)
		}

		w.Header().Set("X-Request-Id", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), RequestIDKey, id)))
	})
}

func Recover(log logger.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sw := &statusWriter{ResponseWriter: w}
			defer func() {
				rec := recover()
				if rec == nil {
					return
				}
				if rec == http.ErrAbortHandler {
					panic(rec)
				}

				kv := []interface{}{"panic", rec}
				if _, ok := pagectx.LogPath(r.Context()); ok {
					// On a logged-path request the value can quote a page's
					// capability; a runtime.Error's text is the runtime's own.
					if _, isRuntime := rec.(runtime.Error); !isRuntime {
						kv = nil
					}
				}
				log.Error("panic recovered", append(kv,
					"stack", string(debug.Stack()),
					"request_id", r.Context().Value(RequestIDKey),
				)...)
				if sw.status == 0 {
					apierror.Write(w, r, apierror.Internal("internal server error"))
				}
			}()
			next.ServeHTTP(sw, r)
		})
	}
}

// statusWriter records the status code; Hijack passes through for websockets.
// Flusher/Pusher are not passed through; streaming handlers are unsupported.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (this *statusWriter) WriteHeader(code int) {
	this.status = code
	this.ResponseWriter.WriteHeader(code)
}

func (this *statusWriter) Write(b []byte) (int, error) {
	if this.status == 0 {
		this.status = 200
	}
	return this.ResponseWriter.Write(b)
}

func (this *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return this.ResponseWriter.(http.Hijacker).Hijack()
}

func RequestLogger(log logger.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := &statusWriter{ResponseWriter: w}
			next.ServeHTTP(sw, r)
			status := sw.status
			if status == 0 {
				status = 200
			}
			path, ok := pagectx.LogPath(r.Context())
			if !ok {
				path = r.URL.Path
			}
			log.Info(
				"request",
				"method", r.Method,
				"path", path,
				"status", status,
				"duration_ms", time.Since(start).Milliseconds(),
				"request_id", r.Context().Value(RequestIDKey),
			)
		})
	}
}

// bufferedWriter holds the response so a timeout can never race a
// half-written body.
type bufferedWriter struct {
	header http.Header
	buf    bytes.Buffer
	status int
	limit  int  // the most bytes buf may hold; 0 is no limit
	over   bool // a write was refused for the limit
}

func (this *bufferedWriter) Header() http.Header  { return this.header }
func (this *bufferedWriter) WriteHeader(code int) { this.status = code }
func (this *bufferedWriter) Write(b []byte) (int, error) {
	if this.status == 0 {
		this.status = 200
	}
	if this.limit > 0 && this.buf.Len()+len(b) > this.limit {
		this.over = true
		return 0, errAnswerTooLarge
	}
	return this.buf.Write(b)
}

// replaceOver turns an answer that lost a write to the limit into the 500
// problem. The new buffer has no limit, since one can be below the problem's
// own size.
func (this *bufferedWriter) replaceOver(r *http.Request, log logger.Logger) {
	if !this.over {
		return
	}
	log.Error("response too large", "request_id", r.Context().Value(RequestIDKey), "limit", this.limit)
	*this = bufferedWriter{header: http.Header{}}
	apierror.Write(this, r, apierror.Internal("internal server error"))
}

func (this *bufferedWriter) flush(w http.ResponseWriter) {
	for k, vs := range this.header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	if this.status == 0 {
		this.status = 200
	}
	w.WriteHeader(this.status)
	w.Write(this.buf.Bytes())
}

// afterBuffered is a test hook: nil in production, set once by the package's
// TestMain. It runs after the handler goroutine has reported, with the request
// the handler got.
var afterBuffered func(*http.Request)

// TimeoutMW buffers responses and emits a 504 problem on deadline; websocket
// upgrades bypass it (buffering breaks hijacking). Handler goroutines keep
// running after a timeout until they observe ctx cancellation.
func TimeoutMW(d time.Duration) Middleware {
	return func(next http.Handler) http.Handler {
		buffered := Buffered(d, nil)(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
				next.ServeHTTP(w, r)
				return
			}
			buffered.ServeHTTP(w, r)
		})
	}
}

// maxStackFrames bounds the stack a panic line carries.
const maxStackFrames = 32

// bufferedResult is what the handler goroutine hands the caller before the
// cut: a panic to raise again, or that a 500 is to be written.
type bufferedResult struct {
	panicked interface{}
	write500 bool
}

// Buffered runs the next handler on a goroutine with a deadline d, into a
// buffer that is copied to the client, or answers apierror.Timeout() when the
// deadline comes first. With a nil log, a panic before the cut is raised again
// on the caller's goroutine and one after it is dropped. With a log, a panic
// is logged as "panic before timeout" (and answered with the 500 problem) or
// "panic after timeout", never raised. http.ErrAbortHandler before the cut is
// raised again in both modes.
func Buffered(d time.Duration, log logger.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()

			buffered := &bufferedWriter{header: http.Header{}}
			var mu sync.Mutex
			cut, finished := false, false
			done := make(chan bufferedResult, 1)
			// the handler can outlive the cut, and it still costs its place
			held := placeFrom(ctx)
			held.hold()
			go func() {
				rr := r.WithContext(ctx)
				defer func() {
					p := recover()
					var stack string
					if p != nil && log != nil {
						stack = panicStack()
					}

					// A context already done is the cut, even if the caller
					// has not taken the lock yet: it will write the 504.
					mu.Lock()
					if ctx.Err() != nil {
						cut = true
					}
					before := !cut
					finished = before
					mu.Unlock()

					// Before the report on done: a client that has its answer
					// may send its next request at once, and with one place it
					// would meet a 429.
					held.drop()
					switch {
					case !before:
						if p != nil && p != http.ErrAbortHandler && log != nil {
							logPanic(log, "panic after timeout", rr, p, stack)
						}
					case p != nil && p != http.ErrAbortHandler && log != nil:
						logPanic(log, "panic before timeout", rr, p, stack)
						done <- bufferedResult{write500: true}
					default:
						done <- bufferedResult{panicked: p}
					}
					if afterBuffered != nil {
						afterBuffered(rr)
					}
				}()
				next.ServeHTTP(buffered, rr)
			}()

			var res bufferedResult
			select {
			case res = <-done:
			case <-ctx.Done():
				mu.Lock()
				if !finished {
					cut = true
					mu.Unlock()
					apierror.Write(w, r, apierror.Timeout())
					return
				}
				mu.Unlock()
				res = <-done
			}

			switch {
			case res.panicked != nil:
				panic(res.panicked)
			case res.write500:
				apierror.Write(w, r, apierror.Internal("internal server error"))
			default:
				buffered.flush(w)
			}
		})
	}
}

func logPanic(log logger.Logger, msg string, r *http.Request, p interface{}, stack string) {
	log.Error(
		msg,
		"request_id", r.Context().Value(RequestIDKey),
		"panic_type", fmt.Sprintf("%T", p),
		"stack", stack,
	)
}

// panicStack lists at most 32 frames as "<function> <file>:<line>", one per
// line. It holds no argument values.
func panicStack() string {
	pcs := make([]uintptr, maxStackFrames)
	n := runtime.Callers(2, pcs)
	frames := runtime.CallersFrames(pcs[:n])
	var lines []string
	for {
		frame, more := frames.Next()
		lines = append(lines, fmt.Sprintf("%s %s:%d", frame.Function, frame.File, frame.Line))
		if !more || len(lines) == maxStackFrames {
			break
		}
	}
	return strings.Join(lines, "\n")
}

func CORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := os.Getenv("CORS_ORIGIN")
		if os.Getenv("ENV") != "PRODUCTION" {
			origin = "*"
		}
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
		}

		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", r.Header.Get("Access-Control-Request-Headers"))
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

var authMiddleware Middleware

// SetAuthMiddleware installs the app's auth layer. Call before NewApp only:
// the hook is read once at startup and is not synchronized.
func SetAuthMiddleware(mw Middleware) { authMiddleware = mw }

// HasAuthMiddleware reports whether a hook is installed.
func HasAuthMiddleware() bool { return authMiddleware != nil }

func Auth() Middleware {
	return func(next http.Handler) http.Handler {
		if authMiddleware == nil {
			return next
		}
		return authMiddleware(next)
	}
}
