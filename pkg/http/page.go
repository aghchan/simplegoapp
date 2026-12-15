package http

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"net/http"

	"github.com/aghchan/simplegoapp/pkg/http/apierror"
)

// maxPageBytes is the most a rendered page may hold.
const maxPageBytes = 1 << 20

// pageCSP lets a page load only its own styles and images and post only to
// itself, and never be framed.
const pageCSP = "default-src 'none'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; form-action 'self'; frame-ancestors 'none'; base-uri 'none'"

var errPageTooLarge = errors.New("http: page too large")

// Page is an HTML template parsed once at startup. It is safe for concurrent
// use.
type Page struct {
	name string
	tmpl *template.Template
}

// NewPage parses the template name from fs. A template that does not parse
// panics with its name, so call it from a package-level variable beside the
// //go:embed line and the program stops when it starts.
func NewPage(fs embed.FS, name string) *Page {
	tmpl, err := template.ParseFS(fs, name)
	if err != nil {
		panic(fmt.Sprintf("http: page %s does not parse: %v", name, err))
	}
	return &Page{name: name, tmpl: tmpl}
}

// pageBuffer refuses, whole, any write that would take it past maxPageBytes,
// which ends the template's run there.
type pageBuffer struct {
	bytes.Buffer
}

func (this *pageBuffer) Write(p []byte) (int, error) {
	if this.Len()+len(p) > maxPageBytes {
		return 0, errPageTooLarge
	}
	return this.Buffer.Write(p)
}

// RenderPage runs page with data and sends it with status and the page
// headers. A status outside 200-599, or 204 or 304, which carry no body, is a
// programming error and panics before anything is written. A template that
// fails, or a page over 1 MiB, is logged with the page's name and never the
// error text, which can hold the page's data, and answered with the 500
// problem; no byte of the page is sent.
func (this Controller) RenderPage(w ResponseWriter, r *Request, status int, page *Page, data any) {
	if status < 200 || status > 599 || status == http.StatusNoContent || status == http.StatusNotModified {
		panic(fmt.Sprintf("http: page %s rendered with status %d", page.name, status))
	}

	var buf pageBuffer
	if err := page.tmpl.Execute(&buf, data); err != nil {
		this.Logger.Error("page render failed", "page", page.name, "request_id", r.Context().Value(RequestIDKey))
		this.Problem(w, r, apierror.Internal("internal server error"))
		return
	}

	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", pageCSP)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	w.Write(buf.Bytes())
}
