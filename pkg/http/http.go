package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptrace"
	"reflect"
	"sync/atomic"
	"time"

	"github.com/aghchan/simplegoapp/pkg/http/apierror"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/pagectx"
	"github.com/gorilla/schema"
	"github.com/gorilla/websocket"
)

var (
	ErrExpectedSocketClose = errors.New("expected socket close")
	Verbs                  = map[string]bool{
		http.MethodGet:    true,
		http.MethodPut:    true,
		http.MethodPost:   true,
		http.MethodDelete: true,
	}

	httpClient = &http.Client{Timeout: 10 * time.Second}
	// noRedirectClient is GetBytes's client: httpClient's fixed 10s timeout
	// and transport, and the shared noRedirect rule.
	noRedirectClient = &http.Client{
		Timeout:       httpClient.Timeout,
		Transport:     httpClient.Transport,
		CheckRedirect: noRedirect,
	}
	// ErrTooLarge is returned when a response body, or its Content-Length,
	// passes the caller's limit.
	ErrTooLarge = errors.New("http: response body too large")
	// ErrNotSent is returned by PostBytes when the transport asked for a
	// connection and none was made, so no byte of the request was written: a
	// refused or failed dial, DNS, or TLS.
	ErrNotSent = errors.New("http: request not sent")
	// errBodyTooLarge is a second name for ErrTooLarge.
	errBodyTooLarge = ErrTooLarge
	// postDefaultTimeout bounds PostBytes only when its ctx has no deadline.
	postDefaultTimeout = 10 * time.Second
	// postClient is PostBytes's client: no fixed timeout, since PostBytes
	// ends at its ctx's deadline, and the shared noRedirect rule.
	postClient = &http.Client{
		Transport:     httpClient.Transport,
		CheckRedirect: noRedirect,
	}
	upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			return true
		},
	}
	expectedSocketCloseErrs = []int{websocket.CloseNoStatusReceived}
	// socketCloseWait is how long a close frame may take to leave; a client
	// that has stopped reading gets none.
	socketCloseWait = time.Second
)

type (
	ResponseWriter = http.ResponseWriter
	Request        = http.Request
	Header         = http.Header
)

func GET(url string, params map[string]interface{}, response interface{}) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}

	// appending to query params
	query := req.URL.Query()
	for key, value := range params {
		rValue := reflect.ValueOf(value)
		switch rValue.Type().Kind() {
		case reflect.Slice:
			for i := 0; i < rValue.Len(); i++ {
				query.Add(key, fmt.Sprintf("%v", rValue.Index(i).Interface()))
			}
		default:
			query.Add(key, fmt.Sprintf("%v", rValue.Interface()))
		}
	}

	req.URL.RawQuery = query.Encode()

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}

	defer resp.Body.Close()
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	err = json.Unmarshal(responseBody, response)
	if err != nil {
		return err
	}

	return nil
}

func POST(url string, body, response interface{}) error {
	jsonData, err := json.Marshal(body)
	if err != nil {
		return err
	}

	req, err := http.NewRequest(http.MethodPost, url, bytes.NewBuffer(jsonData))
	if err != nil {
		log.Fatal(err)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}

	defer resp.Body.Close()
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	err = json.Unmarshal(responseBody, response)
	if err != nil {
		return err
	}

	return nil
}

// noRedirect hands a 3xx back to the caller instead of following it. GetBytes
// and PostBytes share it.
func noRedirect(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

// readBounded reads at most maxBytes of resp's body, a maxBytes below 0
// counting as 0. A Content-Length or body over maxBytes returns ErrTooLarge.
// GetBytes and PostBytes share it.
func readBounded(resp *http.Response, maxBytes int64) ([]byte, error) {
	if maxBytes < 0 {
		maxBytes = 0
	}
	if resp.ContentLength > maxBytes {
		return nil, ErrTooLarge
	}

	// Read maxBytes, then probe for one more byte: maxBytes+1 would overflow
	// at math.MaxInt64.
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) == maxBytes {
		var probe [1]byte
		n, err := io.ReadFull(resp.Body, probe[:])
		if n > 0 {
			return nil, ErrTooLarge
		}
		if err != nil && err != io.EOF {
			return nil, err
		}
	}

	return body, nil
}

// GetBytes fetches url without following redirects and reads at most maxBytes
// of the body, a maxBytes below 0 counting as 0. Every status returns with a
// nil error; a Content-Length or body over maxBytes returns ErrTooLarge. The
// call ends at ctx's deadline or after a fixed 10s, whichever comes first.
func GetBytes(ctx context.Context, url string, maxBytes int64) (status int, body []byte, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, nil, err
	}

	resp, err := noRedirectClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()

	body, err = readBounded(resp, maxBytes)
	if err != nil {
		return resp.StatusCode, nil, err
	}

	return resp.StatusCode, body, nil
}

// PostBytes posts body to url with the caller's header, adding no
// Content-Type of its own, without following redirects, and reads at most
// maxBytes of the response, a maxBytes below 0 counting as 0. Every status
// returns with a nil error. Once the response headers have arrived, status and
// respHeader come back with every outcome; a failure before them returns 0 and
// a nil header. The call ends at ctx's deadline, or after 10s when ctx has
// none. Errors, told apart with errors.Is, in this order:
//   - ctx.Err() alone when the call's ctx has ended, whatever else failed;
//   - ErrNotSent when the transport asked for a connection and none was made
//     (a refused or failed dial, DNS, or TLS), so no byte was written;
//   - ErrTooLarge when the body or its Content-Length passes maxBytes;
//   - a plain error otherwise: a failure after a connection was made, which
//     may follow a write; a request that cannot be built or that the
//     transport refuses before asking for a connection (a bad URL, scheme,
//     host or header); and a transport that fires neither hook.
//
// Only ErrNotSent is safe to retry. A header holding Idempotency-Key or
// X-Idempotency-Key lets net/http replay the request on a new connection
// after a reused one failed.
func PostBytes(ctx context.Context, url string, header Header, body []byte, maxBytes int64) (status int, respHeader Header, respBody []byte, err error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, postDefaultTimeout)
		defer cancel()
	}

	// net/http's *Transport fires GetConn once a request has passed its own
	// header, scheme and host checks, and GotConn before any byte is written,
	// on HTTP/1.1 and HTTP/2, on each attempt. So GetConn without GotConn
	// means nothing was written, and a GotConn on any attempt makes the error
	// plain. The flags belong to this call's own trace.
	var asked, connected atomic.Bool
	trace := &httptrace.ClientTrace{
		GetConn: func(string) { asked.Store(true) },
		GotConn: func(httptrace.GotConnInfo) { connected.Store(true) },
	}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		if ctx.Err() != nil {
			return 0, nil, nil, ctx.Err()
		}
		return 0, nil, nil, err
	}
	for k, v := range header {
		req.Header[k] = append([]string(nil), v...)
	}

	resp, err := postClient.Do(req)
	if err != nil {
		// ctx.Err(), not err: net/http reports context.Cause(ctx), which can
		// hide Canceled.
		if ctx.Err() != nil {
			return 0, nil, nil, ctx.Err()
		}
		if asked.Load() && !connected.Load() {
			return 0, nil, nil, fmt.Errorf("%w: %w", ErrNotSent, err)
		}
		return 0, nil, nil, err
	}
	defer resp.Body.Close()

	respBody, err = readBounded(resp, maxBytes)
	if err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return resp.StatusCode, resp.Header, nil, err
	}

	return resp.StatusCode, resp.Header, respBody, nil
}

type Controller struct {
	Logger logger.Logger
}

// logTypeOnly logs msg at Error with req's logged path and err's type, then
// kv, and reports whether req has a logged path; without one it logs nothing.
// A logged-path request's address, query, body and error text can hold a
// page's capability, so its lines carry none of them.
func (this Controller) logTypeOnly(req *http.Request, msg string, err error, kv ...interface{}) bool {
	path, ok := pagectx.LogPath(req.Context())
	if !ok {
		return false
	}
	this.Logger.Error(msg, append([]interface{}{"path", path, "err_type", fmt.Sprintf("%T", err)}, kv...)...)
	return true
}

// Upgrade makes the request a websocket and starts the goroutine that sends
// what the handler puts on the returned channel, which the handler must close.
// A message over the request's body limit closes the socket; a handler that
// needs another size calls SetReadLimit on the connection before its first
// read.
func (this Controller) Upgrade(w http.ResponseWriter, req *http.Request) (*websocket.Conn, chan []byte, error) {
	conn, err := upgrader.Upgrade(w, req, nil)
	if err != nil {
		if this.logTypeOnly(req, "upgrading to socket", err) {
			return nil, nil, err
		}
		this.Logger.Error(
			"upgrading to socket",
			"error", err,
			"path", req.RequestURI,
		)

		return nil, nil, err
	}
	if limit, ok := req.Context().Value(bodyLimitKey).(int); ok {
		conn.SetReadLimit(int64(limit))
	}

	out := make(chan []byte, 1)
	go func(conn *websocket.Conn, out <-chan []byte) {
		writeSocket(conn, out)
	}(conn, out)

	return conn, out, nil
}

// ReadSocket reads the next message. A read that meets a deadline the handler
// set is the socket's stated end and no failure: the client is sent a close
// with code 1001 and nothing is logged, since any client reaches it by waiting.
func (this Controller) ReadSocket(conn *websocket.Conn) ([]byte, error) {
	_, message, err := conn.ReadMessage()
	if err != nil {
		var timeout net.Error
		if errors.Is(err, websocket.ErrReadLimit) {
			// the client's fault, so no Error line that any client can cause
			this.Logger.Warn("socket message too large")
		} else if errors.As(err, &timeout) && timeout.Timeout() {
			conn.WriteControl(
				websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.CloseGoingAway, ""),
				time.Now().Add(socketCloseWait),
			)
		} else if !errors.Is(err, io.ErrUnexpectedEOF) &&
			!websocket.IsCloseError(err, expectedSocketCloseErrs...) {
			this.Logger.Error(
				"reading from socket",
				"err", err,
			)
		}

		return nil, err
	}

	return message, nil
}

func (this Controller) SendMessage(out chan []byte, message interface{}) error {
	b, err := json.Marshal(message)
	if err != nil {
		this.Logger.Error(
			"marshaling message",
			"err", err,
			"message", message,
		)

		return err
	}

	out <- b

	return nil
}

func (this Controller) ParseParams(req *Request, obj interface{}) error {
	decoder := schema.NewDecoder()
	err := decoder.Decode(obj, req.URL.Query())
	if err != nil {
		if this.logTypeOnly(req, "parsing query params", err) {
			return err
		}
		this.Logger.Error(
			"parsing query params",
			"err", err,
			"params", req.URL.Query(),
			"path", req.RequestURI,
		)

		return err
	}

	return nil
}

func (this Controller) ParseBody(req *Request, obj interface{}) error {
	err := json.NewDecoder(req.Body).Decode(obj)
	if isBodyOverLimit(err) {
		return errBodyOverLimit()
	}
	if err != nil {
		if this.logTypeOnly(req, "parsing payload", err) {
			return err
		}
		this.Logger.Error(
			"parsing payload",
			"err", err,
			"body", req.Body,
			"path", req.RequestURI,
		)

		return err
	}

	return nil
}

// Bind decodes the request body per Content-Type (JSON when absent).
func (this Controller) Bind(req *Request, v interface{}) error {
	codec, err := requestCodec(req)
	if err != nil {
		return err
	}

	if err := codec.Decode(req.Body, v); isBodyOverLimit(err) {
		return errBodyOverLimit()
	} else if err != nil {
		return apierror.Invalid("malformed request body")
	}

	return nil
}

// Respond encodes v per Accept (JSON when absent); nil v writes no body.
func (this Controller) Respond(w ResponseWriter, req *Request, status int, v interface{}) {
	codec, err := responseCodec(req)
	if err != nil {
		this.Problem(w, req, err)
		return
	}

	if v == nil {
		w.WriteHeader(status)
		return
	}

	w.Header().Set("Content-Type", codec.MediaType())
	w.WriteHeader(status)
	// LimitSizes logs a refused write itself
	if err := codec.Encode(w, v); err != nil && !errors.Is(err, errAnswerTooLarge) {
		if !this.logTypeOnly(req, "encoding response", err) {
			this.Logger.Error("encoding response", "err", err, "path", req.RequestURI)
		}
	}
}

// Problem renders err per RFC 9457; unrecognized errors are logged before
// being masked as generic 500s. A failed read past the body limit is the 413.
func (this Controller) Problem(w ResponseWriter, req *Request, err error) {
	if isBodyOverLimit(err) {
		err = errBodyOverLimit()
	}
	e := &apierror.Error{}
	requestID := req.Context().Value(RequestIDKey)
	if !errors.As(err, &e) && !this.logTypeOnly(req, "unhandled error", err, "request_id", requestID) {
		this.Logger.Error(
			"unhandled error",
			"err", err,
			"path", req.RequestURI,
			"request_id", requestID,
		)
	}

	apierror.Write(w, req, err)
}

// writeSocket sends what arrives on out until out is closed. Once a write has
// failed it discards the rest: a handler left waiting to send would never reach
// the read that tells it the client has gone.
func writeSocket(conn *websocket.Conn, out <-chan []byte) {
	for msg := range out {
		if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
			for range out {
			}
			return
		}
	}
}
