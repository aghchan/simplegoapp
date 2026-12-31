package apierror

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/aghchan/simplegoapp/pkg/pagectx"
)

type Error struct {
	Status int
	Code   string
	Detail string
}

func (this *Error) Error() string { return this.Code + ": " + this.Detail }

func Invalid(detail string) *Error { return &Error{Status: 400, Code: "invalid", Detail: detail} }
func Unauthorized(detail string) *Error {
	return &Error{Status: 401, Code: "unauthorized", Detail: detail}
}
func Forbidden(detail string) *Error { return &Error{Status: 403, Code: "forbidden", Detail: detail} }
func NotFound(detail string) *Error  { return &Error{Status: 404, Code: "not_found", Detail: detail} }
func Conflict(detail string) *Error  { return &Error{Status: 409, Code: "conflict", Detail: detail} }
func NotAcceptable(detail string) *Error {
	return &Error{Status: 406, Code: "not_acceptable", Detail: detail}
}
func UnsupportedMedia(detail string) *Error {
	return &Error{Status: 415, Code: "unsupported_media_type", Detail: detail}
}
func Timeout() *Error               { return &Error{Status: 504, Code: "timeout", Detail: "request timed out"} }
func Internal(detail string) *Error { return &Error{Status: 500, Code: "internal", Detail: detail} }
func Unavailable(detail string) *Error {
	return &Error{Status: 503, Code: "unavailable", Detail: detail}
}
func TooLarge(detail string) *Error {
	return &Error{Status: 413, Code: "payload_too_large", Detail: detail}
}

// TooMany refuses a caller that is over its own share, where Unavailable
// refuses because the server is full.
func TooMany(detail string) *Error {
	return &Error{Status: 429, Code: "too_many_requests", Detail: detail}
}

func MethodNotAllowed() *Error {
	return &Error{Status: 405, Code: "method_not_allowed", Detail: "method not allowed"}
}

type problem struct {
	Type     string `json:"type"`
	Title    string `json:"title"`
	Status   int    `json:"status"`
	Detail   string `json:"detail,omitempty"`
	Code     string `json:"code"`
	Instance string `json:"instance,omitempty"`
}

// Write renders err as an RFC 9457 problem; unknown errors become a generic
// 500 so internals never reach clients. On a request with a logged path it
// omits instance: the path can hold a page's capability, and a template is
// not a URI.
func Write(w http.ResponseWriter, r *http.Request, err error) {
	e := &Error{}
	if !errors.As(err, &e) {
		e = &Error{Status: 500, Code: "internal", Detail: "internal server error"}
	}

	instance := r.URL.Path
	if _, ok := pagectx.LogPath(r.Context()); ok {
		instance = ""
	}

	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(e.Status)
	json.NewEncoder(w).Encode(problem{
		Type:     "about:blank",
		Title:    http.StatusText(e.Status),
		Status:   e.Status,
		Detail:   e.Detail,
		Code:     e.Code,
		Instance: instance,
	})
}
