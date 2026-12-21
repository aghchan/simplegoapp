package app

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/auth"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/llm"
	"github.com/gorilla/mux"
)

type tpGetPage struct{ pkghttp.Controller }

func (this tpGetPage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) {}

type tpPostPage struct{}

func (this tpPostPage) POST(w pkghttp.ResponseWriter, r *pkghttp.Request) {}

type tpBothPage struct{}

func (this tpBothPage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request)  {}
func (this tpBothPage) POST(w pkghttp.ResponseWriter, r *pkghttp.Request) {}

type tpPutPage struct{}

func (this tpPutPage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) {}
func (this tpPutPage) PUT(w pkghttp.ResponseWriter, r *pkghttp.Request) {}

type tpDeletePage struct{}

func (this tpDeletePage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request)    {}
func (this tpDeletePage) DELETE(w pkghttp.ResponseWriter, r *pkghttp.Request) {}

type tpSocketPage struct{}

func (this tpSocketPage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request)    {}
func (this tpSocketPage) SOCKET(w pkghttp.ResponseWriter, r *pkghttp.Request) {}

type tpNoVerbPage struct{}

type tpPtrPage struct{}

func (this *tpPtrPage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) {}

type tpLLMPage struct{ LLM llm.Service }

func (this tpLLMPage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) {}

type tpLLMNoVerbPage struct{ LLM llm.Service }

type tpLLMPutPage struct{ LLM llm.Service }

func (this tpLLMPutPage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) {}
func (this tpLLMPutPage) PUT(w pkghttp.ResponseWriter, r *pkghttp.Request) {}

type tpAuthFieldPage struct{ Auth auth.Service }

func (this tpAuthFieldPage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) {}

type tpResult struct{ Log auth.Service }

func (this *tpResult) SignedIn(ctx context.Context, who auth.Identity, data string) (string, error) {
	return "/", nil
}

func (this *tpResult) Failed(ctx context.Context, reason auth.FailReason, data string) string {
	return "/"
}

type tpValueResult struct{}

func (this tpValueResult) SignedIn(ctx context.Context, who auth.Identity, data string) (string, error) {
	return "/", nil
}

func (this tpValueResult) Failed(ctx context.Context, reason auth.FailReason, data string) string {
	return "/"
}

type tpLLMResult struct{ LLM llm.Service }

func (this *tpLLMResult) SignedIn(ctx context.Context, who auth.Identity, data string) (string, error) {
	return "/", nil
}

func (this *tpLLMResult) Failed(ctx context.Context, reason auth.FailReason, data string) string {
	return "/"
}

type tpNotResult struct{}

func TestTakePages(t *testing.T) {
	c, p, q, s, r := &tpGetPage{}, &tpBothPage{}, &tpGetPage{}, &specCtrl{}, &tpResult{}
	spec := Spec(s, func(router *Router) {})
	routes := []interface{}{"/a", c, Page("/invite/{code}", p), spec, WebSignIn(r), Page("/about", q)}

	pages, signIn, rest := takePages(routes)

	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	want := []pageRoute{
		{path: "/invite/{code}", controller: p, prefix: "/invite/", methods: []string{"GET", "POST"}},
		{path: "/about", controller: q, prefix: "", methods: []string{"GET"}},
	}
	for i, w := range want {
		got := pages[i]
		if got.path != w.path || got.controller != w.controller || got.prefix != w.prefix ||
			!reflect.DeepEqual(got.methods, w.methods) {
			t.Errorf("page %d = %+v, want %+v", i, *got, w)
		}
	}
	if signIn == nil || signIn.result != r {
		t.Errorf("signIn = %+v, want the entry holding %p", signIn, r)
	}
	if len(rest) != 3 || rest[0] != "/a" || rest[1] != c {
		t.Fatalf("rest = %v, want the pair then the spec", rest)
	}
	if got, ok := rest[2].(specRoute); !ok || got.controller != s {
		t.Errorf("rest[2] = %#v, want the spec", rest[2])
	}
	rest[0] = "/changed"
	if routes[0] != "/a" {
		t.Error("rest shares the routes slice's array")
	}

	plain := []interface{}{"/a", c, spec}
	pages, signIn, rest = takePages(plain)
	if pages != nil || signIn != nil {
		t.Errorf("takePages without pages = %v, %v; want nil, nil", pages, signIn)
	}
	if len(rest) != len(plain) || rest[0] != plain[0] || rest[1] != plain[1] {
		t.Errorf("rest = %v, want %v", rest, plain)
	}
	if got, ok := rest[2].(specRoute); !ok || got.controller != s {
		t.Errorf("rest[2] = %#v, want the spec", rest[2])
	}
}

func muxPathError(t *testing.T, path string) string {
	t.Helper()
	_, err := mux.NewRouter().NewRoute().Path(path).GetPathRegexp()
	if err == nil {
		t.Fatalf("mux accepts %q", path)
	}
	return err.Error()
}

func TestW13TakePagesPanics(t *testing.T) {
	get := &tpGetPage{}
	const llmField = "field LLM of %s is llm.Service, which a page or app.WebSignIn value never holds"
	cases := []struct {
		name   string
		routes []interface{}
		want   string
	}{
		{"PUT", []interface{}{Page("/a", &tpPutPage{})},
			"app.Page path /a: app.tpPutPage has PUT; a page has only GET and POST"},
		{"DELETE", []interface{}{Page("/a", &tpDeletePage{})},
			"app.Page path /a: app.tpDeletePage has DELETE; a page has only GET and POST"},
		{"SOCKET", []interface{}{Page("/a", &tpSocketPage{})},
			"app.Page path /a: app.tpSocketPage has SOCKET; a page has only GET and POST"},
		{"no verb", []interface{}{Page("/a", &tpNoVerbPage{})},
			"app.Page path /a: app.tpNoVerbPage has neither GET nor POST"},
		{"page llm field", []interface{}{Page("/a", &tpLLMPage{})},
			fmt.Sprintf(llmField, "app.tpLLMPage")},
		{"sign-in llm field", []interface{}{WebSignIn(&tpLLMResult{})},
			fmt.Sprintf(llmField, "app.tpLLMResult")},
		{"sign-in not implementing", []interface{}{WebSignIn(&tpNotResult{})},
			"app.WebSignIn value *app.tpNotResult must be a non-nil pointer to a struct implementing auth.WebSignInResult"},
		{"sign-in non-pointer", []interface{}{WebSignIn(tpValueResult{})},
			"app.WebSignIn value app.tpValueResult must be a non-nil pointer to a struct implementing auth.WebSignInResult"},
		{"sign-in nil", []interface{}{WebSignIn(nil)},
			"app.WebSignIn value <nil> must be a non-nil pointer to a struct implementing auth.WebSignInResult"},
		{"sign-in typed nil", []interface{}{WebSignIn((*tpResult)(nil))},
			"app.WebSignIn value *app.tpResult must be a non-nil pointer to a struct implementing auth.WebSignInResult"},
		{"sign-in twice", []interface{}{WebSignIn(&tpResult{}), WebSignIn(&tpResult{})},
			"app.WebSignIn registered twice"},
		{"duplicate names", []interface{}{Page("/invite/{code}", get), Page("/invite/{id}", get)},
			"app.Page paths /invite/{code} and /invite/{id} are the same template"},
		{"duplicate patterns", []interface{}{Page("/a/{x:[0-9]+}", get), Page("/a/{y:[0-9]+}", get)},
			"app.Page paths /a/{x:[0-9]+} and /a/{y:[0-9]+} are the same template"},
		{"duplicate after another page", []interface{}{Page("/a/{x}", get), Page("/b", get), Page("/a/{y}", get)},
			"app.Page paths /a/{x} and /a/{y} are the same template"},
		{"first segment variable", []interface{}{Page("/{slug}", get)},
			"app.Page path /{slug} has a variable in its first segment"},
		{"first segment pattern", []interface{}{Page("/{kind:[a-z]+}/x", get)},
			"app.Page path /{kind:[a-z]+}/x has a variable in its first segment"},
		{"first segment suffix", []interface{}{Page("/invite-{code}", get)},
			"app.Page path /invite-{code} has a variable in its first segment"},
		{"percent", []interface{}{Page("/my%20invites/{code}", get)},
			"app.Page path /my%20invites/{code} holds '%', which a page path's fixed text cannot hold"},
		{"space", []interface{}{Page("/my invites/{code}", get)},
			"app.Page path /my invites/{code} holds ' ', which a page path's fixed text cannot hold"},
		{"non-ASCII", []interface{}{Page("/café/{code}", get)},
			"app.Page path /café/{code} holds 'é', which a page path's fixed text cannot hold"},
		{"pipe", []interface{}{Page("/a|b/{x}", get)},
			"app.Page path /a|b/{x} holds '|', which a page path's fixed text cannot hold"},
		{"caret", []interface{}{Page("/a^b", get)},
			"app.Page path /a^b holds '^', which a page path's fixed text cannot hold"},
		{"quote", []interface{}{Page(`/a"b/{x}`, get)},
			`app.Page path /a"b/{x} holds '"', which a page path's fixed text cannot hold`},
		{"question mark", []interface{}{Page("/a?b/{x}", get)},
			"app.Page path /a?b/{x} holds '?', which a page path's fixed text cannot hold"},
		{"hash", []interface{}{Page("/a#b/{x}", get)},
			"app.Page path /a#b/{x} holds '#', which a page path's fixed text cannot hold"},
		{"angle brackets", []interface{}{Page("/a<b>/{x}", get)},
			"app.Page path /a<b>/{x} holds '<', which a page path's fixed text cannot hold"},
		{"backslash", []interface{}{Page(`/a\b/{x}`, get)},
			`app.Page path /a\b/{x} holds '\\', which a page path's fixed text cannot hold`},
		{"backtick", []interface{}{Page("/a`b/{x}", get)},
			"app.Page path /a`b/{x} holds '`', which a page path's fixed text cannot hold"},
		{"tab", []interface{}{Page("/a\tb/{x}", get)},
			"app.Page path /a\tb/{x} holds '\\t', which a page path's fixed text cannot hold"},
		{"delete byte", []interface{}{Page("/a\x7fb/{x}", get)},
			"app.Page path /a\x7fb/{x} holds '\\x7f', which a page path's fixed text cannot hold"},
		{"unbalanced", []interface{}{Page("/a/{x", get)},
			"app.Page path /a/{x does not parse as a route: unbalanced braces"},
		{"bad pattern", []interface{}{Page("/a/{x:[}", get)},
			"app.Page path /a/{x:[} does not parse as a route: " + muxPathError(t, "/a/{x:[}")},
		{"empty variable", []interface{}{Page("/a/{}", get)},
			"app.Page path /a/{} does not parse as a route: " + muxPathError(t, "/a/{}")},
		{"empty pattern", []interface{}{Page("/a/{x:}", get)},
			"app.Page path /a/{x:} does not parse as a route: " + muxPathError(t, "/a/{x:}")},
		{"empty name", []interface{}{Page("/a/{:x}", get)},
			"app.Page path /a/{:x} does not parse as a route: " + muxPathError(t, "/a/{:x}")},
		{"relative", []interface{}{Page("invite/{code}", get)},
			"app.Page path invite/{code} must start with /"},
		{"double slash", []interface{}{Page("//invite/{code}", get)},
			"app.Page path //invite/{code} must be a clean path"},
		{"dot segment", []interface{}{Page("/a/./b", get)},
			"app.Page path /a/./b must be a clean path"},
		{"dot-dot segment", []interface{}{Page("/a/../b/{x}", get)},
			"app.Page path /a/../b/{x} must be a clean path"},
		{"trailing dot", []interface{}{Page("/a/{x}/.", get)},
			"app.Page path /a/{x}/. must be a clean path"},
		{"nil controller", []interface{}{Page("/a", nil)},
			"app.Page path /a: controller must be a non-nil pointer to a struct, got <nil>"},
		{"non-pointer controller", []interface{}{Page("/a", tpGetPage{})},
			"app.Page path /a: controller must be a non-nil pointer to a struct, got app.tpGetPage"},
		{"typed nil controller", []interface{}{Page("/a", (*tpGetPage)(nil))},
			"app.Page path /a: controller must be a non-nil pointer to a struct, got *app.tpGetPage"},
		{"pointer to non-struct", []interface{}{Page("/a", new(int))},
			"app.Page path /a: controller must be a non-nil pointer to a struct, got *int"},

		// Two mistakes at once: the earlier check in the order wins.
		{"1 before 2", []interface{}{Page("a", nil)},
			"app.Page path a: controller must be a non-nil pointer to a struct, got <nil>"},
		{"2 before 3", []interface{}{Page("a/{x", get)},
			"app.Page path a/{x must start with /"},
		{"3 before 4", []interface{}{Page("/a|b/{}", get)},
			"app.Page path /a|b/{} does not parse as a route: " + muxPathError(t, "/a|b/{}")},
		{"4 before 5", []interface{}{Page("/a|b/./{x}", get)},
			"app.Page path /a|b/./{x} holds '|', which a page path's fixed text cannot hold"},
		{"4 before 6", []interface{}{Page("/a|{x}", get)},
			"app.Page path /a|{x} holds '|', which a page path's fixed text cannot hold"},
		{"5 before 6", []interface{}{Page("/{x}/.", get)},
			"app.Page path /{x}/. must be a clean path"},
		{"6 before 7", []interface{}{Page("/{x}", &tpNoVerbPage{})},
			"app.Page path /{x} has a variable in its first segment"},
		{"6 before 8", []interface{}{Page("/{x}", &tpPutPage{})},
			"app.Page path /{x} has a variable in its first segment"},
		{"7 before 9", []interface{}{Page("/a", &tpLLMNoVerbPage{})},
			"app.Page path /a: app.tpLLMNoVerbPage has neither GET nor POST"},
		{"8 before 9", []interface{}{Page("/a", &tpLLMPutPage{})},
			"app.Page path /a: app.tpLLMPutPage has PUT; a page has only GET and POST"},
		{"9 before 10", []interface{}{Page("/a/{x}", get), Page("/a/{y}", &tpLLMPage{})},
			fmt.Sprintf(llmField, "app.tpLLMPage")},
		{"twice before value", []interface{}{WebSignIn(&tpResult{}), WebSignIn(nil)},
			"app.WebSignIn registered twice"},
		{"sign-in value before fields", []interface{}{WebSignIn(tpLLMResult{})},
			"app.WebSignIn value app.tpLLMResult must be a non-nil pointer to a struct implementing auth.WebSignInResult"},

		// Entries are checked in slice order.
		{"earlier page first", []interface{}{Page("/a", &tpPutPage{}), WebSignIn(nil)},
			"app.Page path /a: app.tpPutPage has PUT; a page has only GET and POST"},
		{"earlier sign-in first", []interface{}{WebSignIn(nil), Page("/a", &tpPutPage{})},
			"app.WebSignIn value <nil> must be a non-nil pointer to a struct implementing auth.WebSignInResult"},
		{"earlier page before duplicate", []interface{}{Page("/a/{x}", get), Page("/b", nil), Page("/a/{y}", get)},
			"app.Page path /b: controller must be a non-nil pointer to a struct, got <nil>"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := panicOf(func() { takePages(c.routes) })
			if got != c.want {
				t.Errorf("panic = %#v\nwant    %#v", got, c.want)
			}
		})
	}
}

func TestW13TakePagesAccepts(t *testing.T) {
	get := &tpGetPage{}
	cases := [][]string{
		{"/invite/{code}", "/invite/new", "/invite", "/invite/{code}/done"},
		{"/n/{x:[0-9]{3}}/b"},
		{"/A_b~c/{x}"},
		{"/a-b/{x}"},
		{"/a@b/{x}"},
		{"/a+b/{x}"},
		{"/$&,:;=/{x}"},
		{"/a!b"},
		{"/'()*[]/{x}"},
		{"/a/{x}/b"},
		{"/a..b/{x}"},
		{"/a/{x:[0-9]+}", "/a/{y:[a-z]+}"},
		{"/a/{x:[0-9]+}", "/a/{y:[0-9a-z]+}"},
		{"/a/{y:[0-9a-z]+}", "/a/{x:[0-9]+}"},
		{"/p/{x:[0-9%]+}"},
		{"/s/{x:[a-z ]+}"},
		{"/q/{x:[^?]+}"},
		{"/v1/{id}"},
		{"/.well-known/{x}"},
		{"/auth/{x}"},
		{"/"},
	}
	for _, paths := range cases {
		var routes []interface{}
		for _, path := range paths {
			routes = append(routes, Page(path, get))
		}
		if got := panicOf(func() { takePages(routes) }); got != nil {
			t.Errorf("pages %q: panic %v", paths, got)
		}
	}

	routes := []interface{}{Page("/a", &tpAuthFieldPage{}), Page("/b", &tpPostPage{}), WebSignIn(&tpResult{})}
	if got := panicOf(func() { takePages(routes) }); got != nil {
		t.Errorf("a field of a type named Service from another package: panic %v", got)
	}
}

func TestTakePagesPointerReceiver(t *testing.T) {
	got := panicOf(func() { takePages([]interface{}{Page("/a", &tpPtrPage{})}) })
	want := "app.Page path /a: app.tpPtrPage has neither GET nor POST"
	if got != want {
		t.Errorf("panic = %#v, want %#v", got, want)
	}
}
