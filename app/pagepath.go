package app

import (
	"errors"
	"regexp"
	"strings"
)

// splitTemplate reads a page template with mux's brace-depth count, so
// {x:[0-9]{3}} is one variable. sample is t with each variable replaced by
// one x; prefix is t up to and including the last / before its first
// variable, "" when it has none.
func splitTemplate(t string) (sample, prefix string, err error) {
	var b strings.Builder
	depth, first := 0, -1
	for i := 0; i < len(t); i++ {
		switch t[i] {
		case '{':
			depth++
			if depth == 1 {
				if first < 0 {
					first = i
				}
				b.WriteByte('x')
			}
			continue
		case '}':
			depth--
			if depth < 0 {
				return "", "", errors.New("unbalanced braces")
			}
			continue
		}
		if depth == 0 {
			b.WriteByte(t[i])
		}
	}
	if depth != 0 {
		return "", "", errors.New("unbalanced braces")
	}
	if first >= 0 {
		prefix = t[:strings.LastIndexByte(t[:first], '/')+1]
	}
	return b.String(), prefix, nil
}

// pagePathChar reports whether a page path's fixed text may hold c: the bytes
// net/url keeps as sent in a request path (validEncoded), except %, which
// would let a page's escaped and decoded forms disagree.
func pagePathChar(c byte) bool {
	switch {
	case 'A' <= c && c <= 'Z', 'a' <= c && c <= 'z', '0' <= c && c <= '9':
		return true
	}
	switch c {
	case '-', '.', '_', '~', '/',
		'!', '$', '&', '\'', '(', ')', '*', '+', ',', ';', '=', ':', '@', '[', ']':
		return true
	}
	return false
}

// probeRaw is t as the server would escape it: each byte pagePathChar
// refuses is percent-encoded.
func probeRaw(t string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(t); i++ {
		c := t[i]
		if pagePathChar(c) {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&0xf])
	}
	return b.String()
}

// unclean reports, without allocating, whether cleanPath would change p, the
// paths mux answers with a redirect instead of a route.
func unclean(p string) bool {
	return p == "" || p[0] != '/' ||
		strings.Contains(p, "//") || strings.Contains(p, "/./") || strings.Contains(p, "/../") ||
		strings.HasSuffix(p, "/.") || strings.HasSuffix(p, "/..")
}

// loggedRoute is a page route or the callback as logPath reads it. masked is
// prefix followed by …, built once so logPath returns stored strings; it is
// "" when prefix is.
type loggedRoute struct {
	template       string
	re             *regexp.Regexp
	prefix, masked string
}

// logPath gives the path a log line shows for path, "" for none. It masks by
// path, never by the route that serves the request, so no route can unmask a
// page's capability. The path as sent is read first, which masks
// /invite/../<code>; an unclean path that neither form places is logged as
// mux cleans it, so no unclean path is logged as sent.
func logPath(routes []loggedRoute, path string) string {
	if logged := matchLogged(routes, path); logged != "" {
		return logged
	}
	if !unclean(path) {
		return ""
	}
	cleaned := cleanPath(path)
	if logged := matchLogged(routes, cleaned); logged != "" {
		return logged
	}
	return cleaned
}

// matchLogged gives the template of the first route whose regexp matches p,
// else the masked form of the first route whose fixed prefix p starts with.
func matchLogged(routes []loggedRoute, p string) string {
	for _, route := range routes {
		if route.re.MatchString(p) {
			return route.template
		}
	}
	for _, route := range routes {
		if route.prefix != "" && strings.HasPrefix(p, route.prefix) {
			return route.masked
		}
	}
	return ""
}

// refusedField reports whether a page or app.WebSignIn field of the named
// type is refused. It compares text, so package app need not import pkg/llm
// or pkg/decide.
func refusedField(pkgPath, typeName string) bool {
	switch pkgPath {
	case "github.com/aghchan/simplegoapp/pkg/llm":
		return typeName == "Service" || typeName == "ChatService"
	case "github.com/aghchan/simplegoapp/pkg/decide":
		return typeName == "Service"
	}
	return false
}
