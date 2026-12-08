package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptrace"
	"reflect"
	"sync/atomic"
	"time"

	"github.com/aghchan/simplegoapp/pkg/http/apierror"
	"github.com/aghchan/simplegoapp/pkg/logger"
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
	// noRedirectClient shares httpClient's timeout and transport but hands a
	// 3xx back to the caller instead of following it.
	noRedirectClient = &http.Client{
		Timeout:   httpClient.Timeout,
		Transport: httpClient.Transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	// ErrTooLarge is returned when a response body, or its Content-Length,
	// passes the caller's limit.
	ErrTooLarge = errors.New("http: response body too large")
	// ErrNotSent is returned by PostBytes when no connection was obtained, so
	// no byte of the request was written: a refused or failed dial, TLS, a
	// request that can never be sent (a bad URL or header), or ctx ending
	// before a connection.
	ErrNotSent = errors.New("http: request not sent")
	// errBodyTooLarge is ErrTooLarge, kept for GetBytes and its tests.
	errBodyTooLarge = ErrTooLarge
	// postDefaultTimeout bounds PostBytes only when its ctx has no deadline.
	postDefaultTimeout = 10 * time.Second
	// postClient has no fixed timeout: PostBytes ends at its ctx's deadline.
	postClient = &http.Client{
		Transport: httpClient.Transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			return true
		},
	}
	expectedSocketCloseErrs = []int{websocket.CloseNoStatusReceived}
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

// GetBytes fetches url without following redirects and reads at most maxBytes
// of the body. Every status returns with a nil error; a Content-Length or
// body over maxBytes returns ErrTooLarge.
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

	if resp.ContentLength > maxBytes {
		return resp.StatusCode, nil, errBodyTooLarge
	}

	body, err = io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	if int64(len(body)) > maxBytes {
		return resp.StatusCode, nil, errBodyTooLarge
	}

	return resp.StatusCode, body, nil
}

// PostBytes posts body to url without following redirects and reads at most
// maxBytes of the response. Every status returns with a nil error. Once a
// response has arrived, status and respHeader come back with every outcome; a
// failure with no response returns 0 and a nil header. Errors, told apart with
// errors.Is:
//   - ErrNotSent when no connection was obtained (a refused or failed dial,
//     TLS, a request that can never be sent, or ctx ending before a
//     connection); it also wraps ctx's error when ctx had ended;
//   - ErrTooLarge when the body or its Content-Length passes maxBytes;
//   - ctx's error when ctx ended after a connection was obtained, whether or
//     not the request was written;
//   - a plain error for any other failure.
//
// The call ends at ctx's deadline, or after 10s when ctx has none.
func PostBytes(ctx context.Context, url string, header Header, body []byte, maxBytes int64) (status int, respHeader Header, respBody []byte, err error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, postDefaultTimeout)
		defer cancel()
	}

	// GotConn fires before any byte is written, on HTTP/1.1 (in getConn) and
	// on HTTP/2 (right before the connection's RoundTrip), and again on each
	// internal retry. WroteRequest is not safe here: over HTTP/2 it fires on
	// the stream goroutine and RoundTrip can return ctx.Err() before it does.
	// So ErrNotSent means no connection was ever obtained. This relies on
	// net/http's *Transport firing GotConn: a test seam replaces the dialer,
	// never the RoundTripper, or every failure would read as ErrNotSent.
	var connected atomic.Bool
	trace := &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) { connected.Store(true) },
	}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, nil, nil, fmt.Errorf("%w: %w", ErrNotSent, err)
	}
	for k, v := range header {
		req.Header[k] = append([]string(nil), v...)
	}

	resp, err := postClient.Do(req)
	if err != nil {
		if !connected.Load() {
			if ctx.Err() != nil {
				// net/http reports context.Cause(ctx), which can hide Canceled.
				return 0, nil, nil, fmt.Errorf("%w: %w: %w", ErrNotSent, ctx.Err(), err)
			}
			return 0, nil, nil, fmt.Errorf("%w: %w", ErrNotSent, err)
		}
		if ctx.Err() != nil {
			return 0, nil, nil, ctx.Err()
		}
		return 0, nil, nil, err
	}
	defer resp.Body.Close()

	if resp.ContentLength > maxBytes {
		return resp.StatusCode, resp.Header, nil, ErrTooLarge
	}

	// Read maxBytes, then probe for one more byte: maxBytes+1 would overflow.
	respBody, err = io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	if err == nil && int64(len(respBody)) >= maxBytes {
		var probe [1]byte
		var n int
		n, err = io.ReadFull(resp.Body, probe[:])
		if n > 0 {
			return resp.StatusCode, resp.Header, nil, ErrTooLarge
		}
		if err == io.EOF {
			err = nil
		}
	}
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

func (this Controller) Upgrade(w http.ResponseWriter, req *http.Request) (*websocket.Conn, chan []byte, error) {
	conn, err := upgrader.Upgrade(w, req, nil)
	if err != nil {
		this.Logger.Error(
			"upgrading to socket",
			"error", err,
			"path", req.RequestURI,
		)

		return nil, nil, err
	}

	out := make(chan []byte, 1)
	go func(conn *websocket.Conn, out <-chan []byte) {
		writeSocket(conn, out)
	}(conn, out)

	return conn, out, nil
}

func (this Controller) ReadSocket(conn *websocket.Conn) ([]byte, error) {
	_, message, err := conn.ReadMessage()
	if err != nil {
		if !errors.Is(err, io.ErrUnexpectedEOF) &&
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
	if err != nil {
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

	if err := codec.Decode(req.Body, v); err != nil {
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
	if err := codec.Encode(w, v); err != nil {
		this.Logger.Error("encoding response", "err", err, "path", req.RequestURI)
	}
}

// Problem renders err per RFC 9457; unrecognized errors are logged before
// being masked as generic 500s.
func (this Controller) Problem(w ResponseWriter, req *Request, err error) {
	e := &apierror.Error{}
	if !errors.As(err, &e) {
		this.Logger.Error(
			"unhandled error",
			"err", err,
			"path", req.RequestURI,
			"request_id", req.Context().Value(RequestIDKey),
		)
	}

	apierror.Write(w, req, err)
}

func writeSocket(conn *websocket.Conn, out <-chan []byte) {
	for msg := range out {
		if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
			return
		}
	}
}
