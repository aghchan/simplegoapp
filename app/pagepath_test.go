package app

import (
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/gorilla/mux"
)

func TestW13TemplateRules(t *testing.T) {
	cases := []struct {
		template, sample, prefix string
	}{
		{"/invite/{code}", "/invite/x", "/invite/"},
		{"/invite/x{code}", "/invite/xx", "/invite/"},
		{"/n/{x:[0-9]{3}}/b", "/n/x/b", "/n/"},
		{"/about", "/about", ""},
		{"/", "/", ""},
		{"/{slug}", "/x", "/"},
		{"/invite-{code}", "/invite-x", "/"},
		{"/a/{x}/.", "/a/x/.", "/a/"},
	}
	for _, c := range cases {
		sample, prefix, err := splitTemplate(c.template)
		if err != nil || sample != c.sample || prefix != c.prefix {
			t.Errorf("splitTemplate(%q) = %q, %q, %v; want %q, %q, nil",
				c.template, sample, prefix, err, c.sample, c.prefix)
		}
	}
	for _, template := range []string{"/a/{x", "/a/x}", "/a/{x}}", "/{{x}"} {
		if _, _, err := splitTemplate(template); err == nil || err.Error() != "unbalanced braces" {
			t.Errorf("splitTemplate(%q) err = %v, want unbalanced braces", template, err)
		}
	}

	for _, c := range []byte("A_b~c-.!$&'()*+,;=:@[]/") {
		if !pagePathChar(c) {
			t.Errorf("pagePathChar(%q) = false, want true", c)
		}
	}
	for _, c := range append([]byte("% \"#<>?\\^|`\t\x7f"), "é"...) {
		if pagePathChar(c) {
			t.Errorf("pagePathChar(%q) = true, want false", c)
		}
	}

	if got := probeRaw("/q/{x:[^?]+}"); got != "/q/%7Bx:[%5E%3F]+%7D" {
		t.Errorf("probeRaw = %q, want /q/%%7Bx:[%%5E%%3F]+%%7D", got)
	}
}

var uncleanCases = []struct {
	path    string
	unclean bool
}{
	{"", true},
	{"*", true},
	{"//invite/x", true},
	{"/a/./b", true},
	{"/a/../b", true},
	{"/invite/..", true},
	{"/invite/.", true},
	{"/fetch/http://x/", true},
	{"/", false},
	{"/invite/abc/", false},
	{"/a..b/x", false},
	{"/.well-known/x", false},
	{"/a/.b", false},
}

func TestW22Unclean(t *testing.T) {
	for _, c := range uncleanCases {
		if got := unclean(c.path); got != c.unclean {
			t.Errorf("unclean(%q) = %v, want %v", c.path, got, c.unclean)
		}
	}
}

func TestUncleanAgreesWithCleanPath(t *testing.T) {
	extra := []string{"/.", "/..", ".", "..", "a", "a/b", "/a/", "/a//", "/a/./", "/a/../", "/..a", "/a.", "/a/b/.."}
	for _, c := range uncleanCases {
		extra = append(extra, c.path)
	}
	for _, p := range extra {
		if got, want := unclean(p), cleanPath(p) != p; got != want {
			t.Errorf("unclean(%q) = %v, but cleanPath gives %q", p, got, cleanPath(p))
		}
	}
}

func FuzzUnclean(f *testing.F) {
	for _, c := range uncleanCases {
		f.Add(c.path)
	}
	f.Fuzz(func(t *testing.T, p string) {
		if got, want := unclean(p), cleanPath(p) != p; got != want {
			t.Errorf("unclean(%q) = %v, but cleanPath gives %q", p, got, cleanPath(p))
		}
	})
}

// testRoutes builds the logged routes as mountPages would, taking each
// template's regexp from mux.
func testRoutes(t *testing.T, templates ...string) []loggedRoute {
	t.Helper()
	var routes []loggedRoute
	for _, template := range templates {
		expr, err := mux.NewRouter().Path(template).GetPathRegexp()
		if err != nil {
			t.Fatalf("GetPathRegexp(%q): %v", template, err)
		}
		_, prefix, err := splitTemplate(template)
		if err != nil {
			t.Fatalf("splitTemplate(%q): %v", template, err)
		}
		route := loggedRoute{template: template, re: regexp.MustCompile(expr), prefix: prefix}
		if prefix != "" {
			route.masked = prefix + "…"
		}
		routes = append(routes, route)
	}
	return routes
}

func TestW22LogPath(t *testing.T) {
	routes := testRoutes(t, "/invite/{code}", "/auth/web/callback")
	for i, want := range []string{`^/invite/(?P<v0>[^/]+)$`, `^/auth/web/callback$`} {
		if got := routes[i].re.String(); got != want {
			t.Fatalf("route %d regexp = %q, want %q", i, got, want)
		}
	}

	cases := []struct{ path, want string }{
		{"/invite/M", "/invite/{code}"},
		{"/invite/M/", "/invite/…"},
		{"/invite/M/x", "/invite/…"},
		{"/invite/M/..", "/invite/…"},
		{"/invite/M/../x", "/invite/…"},
		{"/invite/M/../../orders", "/invite/…"},
		{"//invite/M", "/invite/{code}"},
		{"/x/../invite/M", "/invite/{code}"},
		{"/./invite/M", "/invite/{code}"},
		{"//invite/M/..", "/invite"},
		{"//invite/M/../../orders", "/orders"},
		{"/invite/../M", "/invite/…"},
		{"/nope/M", ""},
		{"/INVITE/M", ""},
		{"/invited/M", ""},
		{"/auth/web/callback", "/auth/web/callback"},
		{"/auth/web/callback/", ""},
		{"//auth/web/callback", "/auth/web/callback"},
		{"", "/"},
		{"*", "/*"},
		{"/fetch/http://x/", "/fetch/http:/x/"},
	}
	for _, c := range cases {
		if got := logPath(routes, c.path); got != c.want {
			t.Errorf("logPath(%q) = %q, want %q", c.path, got, c.want)
		}
	}

	others := []struct {
		templates  []string
		path, want string
	}{
		{[]string{"/invite/new", "/invite/{code}"}, "/invite/new", "/invite/new"},
		{[]string{"/invite/{code}", "/invite/new"}, "/invite/new", "/invite/{code}"},
		{[]string{"/a/{x}", "/a/b/{y}"}, "/a/b/c/d", "/a/…"},
		{[]string{"/invite/x{code}"}, "/invite/M", "/invite/…"},
		{[]string{"/"}, "/nope", ""},
		{[]string{"/about"}, "/about/x", ""},
	}
	for _, c := range others {
		if got := logPath(testRoutes(t, c.templates...), c.path); got != c.want {
			t.Errorf("routes %q: logPath(%q) = %q, want %q", c.templates, c.path, got, c.want)
		}
	}
}

func TestW22LogPathAllocs(t *testing.T) {
	routes := testRoutes(t, "/invite/{code}", "/auth/web/callback")
	const marker = "MARKER-code-7f3a"
	for _, p := range []string{"/invite/" + marker, "/invite/" + marker + "/", "/nope/x"} {
		if n := testing.AllocsPerRun(100, func() { logPath(routes, p) }); n != 0 {
			t.Errorf("logPath(%q) allocates %v times", p, n)
		}
	}
	for _, p := range []string{"/invite/" + marker, "/invite/" + marker + "/", "/nope/x", "//invite/" + marker + "/.."} {
		if n := testing.AllocsPerRun(100, func() { unclean(p) }); n != 0 {
			t.Errorf("unclean(%q) allocates %v times", p, n)
		}
	}
}

func TestW13FieldMatcher(t *testing.T) {
	const llm = "github.com/aghchan/simplegoapp/pkg/llm"
	const decide = "github.com/aghchan/simplegoapp/pkg/decide"
	for _, c := range []struct {
		pkgPath, typeName string
		refused           bool
	}{
		{llm, "Service", true},
		{llm, "ChatService", true},
		{decide, "Service", true},
		{"example.com/other", "Service", false},
		{llm, "Request", false},
		{decide, "ChatService", false},
	} {
		if got := refusedField(c.pkgPath, c.typeName); got != c.refused {
			t.Errorf("refusedField(%q, %q) = %v, want %v", c.pkgPath, c.typeName, got, c.refused)
		}
	}
}

func TestW13AppImports(t *testing.T) {
	// go test puts its own GOROOT/bin first on PATH.
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("finding go: %v", err)
	}
	out, err := exec.Command(goBin, "list", "-deps", "github.com/aghchan/simplegoapp/app").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	for _, dep := range strings.Fields(string(out)) {
		switch dep {
		case "github.com/aghchan/simplegoapp/pkg/llm", "github.com/aghchan/simplegoapp/pkg/decide":
			t.Errorf("package app depends on %s", dep)
		}
	}
	if !strings.Contains(string(out), "github.com/aghchan/simplegoapp/pkg/pagectx") {
		t.Errorf("go list -deps output lacks a known dependency:\n%s", out)
	}
}
