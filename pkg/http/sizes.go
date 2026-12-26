package http

import (
	"bufio"
	"context"
	"errors"
	"net"
	"net/http"

	"github.com/aghchan/simplegoapp/pkg/http/apierror"
	"github.com/aghchan/simplegoapp/pkg/logger"
)

// bodyLimitKey holds LimitSizes' body limit, an int, for Upgrade.
const bodyLimitKey ctxKey = "body_limit"

// errAnswerTooLarge is what a write past the answer limit returns.
var errAnswerTooLarge = errors.New("http: response too large")

// LimitSizes bounds a request's body and its answer, each in bytes. A declared
// length over body is answered 413 before the next handler runs; an undeclared
// one fails the read that passes it. An answer over response is replaced whole,
// headers included, by the 500 problem, with one Error line. It goes directly
// inside TimeoutMW, whose buffer it bounds; a request that TimeoutMW lets past
// its buffer gets one here, so an Upgrade header lifts neither limit.
func LimitSizes(body, response int, log logger.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength > int64(body) {
				apierror.Write(w, r, errBodyOverLimit())
				return
			}
			r = r.WithContext(context.WithValue(r.Context(), bodyLimitKey, body))
			r.Body = http.MaxBytesReader(w, r.Body, int64(body))

			if buffered, ok := w.(*bufferedWriter); ok {
				buffered.limit = response
				next.ServeHTTP(buffered, r)
				buffered.replaceOver(r, log)
				return
			}

			own := &hijackWriter{
				bufferedWriter: bufferedWriter{header: http.Header{}, limit: response},
				conn:           w,
			}
			next.ServeHTTP(own, r)
			if own.hijacked {
				return
			}
			own.replaceOver(r, log)
			own.flush(w)
		})
	}
}

// hijackWriter is a bufferedWriter for a request that may take its connection.
type hijackWriter struct {
	bufferedWriter
	conn     http.ResponseWriter
	hijacked bool
}

func (this *hijackWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := this.conn.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	conn, rw, err := hijacker.Hijack()
	this.hijacked = err == nil
	return conn, rw, err
}

func errBodyOverLimit() error { return apierror.TooLarge("request body too large") }

// isBodyOverLimit reports whether err comes from reading past a body limit.
func isBodyOverLimit(err error) bool {
	var over *http.MaxBytesError
	return errors.As(err, &over)
}
