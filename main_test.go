package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/aghchan/simplegoapp/app"
	"github.com/aghchan/simplegoapp/pkg/postgres"
)

var taggedEnv = []string{
	"TWILIO_PHONE_NUMBER",
	"POSTGRES_USER",
	"POSTGRES_PASSWORD",
	"POSTGRES_HOST",
	"POSTGRES_PORT",
	"POSTGRES_DATABASE",
	"POSTGRES_SSLMODE",
	"TICKETMASTER_API_KEY",
	"AUTH_ISSUER",
	"AUTH_RESOURCE",
	"AUTH_JWKS_URL",
	"AUTH_CLIENT_ID",
	"AUTH_API_KEY",
	"AUTH_WEB_SECRET",
}

type fakePostgres struct {
	postgres.Service
}

func (this fakePostgres) RunMigrations([]interface{}) {}

func loadFlatConfig(t *testing.T, env map[string]string) map[string]interface{} {
	t.Helper()
	for _, name := range taggedEnv {
		t.Setenv(name, "")
	}
	for name, value := range env {
		t.Setenv(name, value)
	}
	t.Setenv("ENV", "PRODUCTION")

	var captured map[string]interface{}
	capture := func(c map[string]interface{}) postgres.Service {
		captured = c

		return fakePostgres{}
	}
	app.NewApp("localhost", 8080, nil, []interface{}{capture}, nil, &config{})

	if captured == nil {
		t.Fatal("config map was not captured")
	}

	return captured
}

func TestConfigYMLHasNoSecrets(t *testing.T) {
	m := loadFlatConfig(t, nil)

	for _, key := range []string{
		"ticketmaster_api_key", "postgres_user", "postgres_password", "auth_api_key", "auth_web_secret",
	} {
		if m[key] != "" {
			t.Errorf("%s = %v, want empty", key, m[key])
		}
	}
	for key, want := range map[string]string{
		"auth_issuer":    "https://replace-me.invalid",
		"auth_resource":  "https://replace-me.invalid",
		"auth_client_id": "client_REPLACE_ME",
	} {
		if m[key] != want {
			t.Errorf("%s = %v, want %s", key, m[key], want)
		}
	}
	if m["postgres_sslmode"] != "require" {
		t.Errorf("postgres_sslmode = %v, want require", m["postgres_sslmode"])
	}
}

func TestConfigEnvWins(t *testing.T) {
	m := loadFlatConfig(t, map[string]string{
		"TWILIO_PHONE_NUMBER":  "+15550001111",
		"TICKETMASTER_API_KEY": "tm-test",
	})

	if m["twilio_number"] != "+15550001111" {
		t.Errorf("twilio_number = %v", m["twilio_number"])
	}
	if m["ticketmaster_api_key"] != "tm-test" {
		t.Errorf("ticketmaster_api_key = %v", m["ticketmaster_api_key"])
	}
}

func flatKeys(t *testing.T, path string) (map[string]bool, map[string]interface{}) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]map[string]interface{}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}

	keys := map[string]bool{}
	values := map[string]interface{}{}
	for section, fields := range doc {
		for key, value := range fields {
			keys[section+"."+key] = true
			values[section+"."+key] = value
		}
	}

	return keys, values
}

func TestCIConfigTracksConfigYML(t *testing.T) {
	prod, _ := flatKeys(t, "config.yml")
	ci, ciValues := flatKeys(t, ".basetobase/ci/local.yml")

	if !reflect.DeepEqual(prod, ci) {
		t.Errorf("config.yml keys %v differ from CI local.yml keys %v", prod, ci)
	}
	if ciValues["postgres.sslmode"] != "disable" {
		t.Errorf("CI postgres.sslmode = %v, want disable", ciValues["postgres.sslmode"])
	}
	if secret, ok := ciValues["auth.web_secret"]; !ok || secret != "" {
		t.Errorf("CI auth.web_secret = %v, want it present and empty", secret)
	}
}

// madeUp stands for a secret in a test: 48 characters that are no one's key.
const madeUp = "0123456789abcdef0123456789abcdef0123456789abcdef"

// start builds the app main builds, in dir and over a fake Postgres. It
// returns the app's handler, or what NewApp panicked with.
func start(t *testing.T, dir string) (handler http.Handler, panicked string) {
	t.Helper()
	t.Chdir(dir)

	constructors := services()
	replaced := 0
	for i, constructor := range constructors {
		typ := reflect.TypeOf(constructor)
		if typ.NumOut() == 1 && typ.Out(0) == reflect.TypeOf(new(postgres.Service)).Elem() {
			constructors[i] = func() postgres.Service { return fakePostgres{} }
			replaced++
		}
	}
	if replaced != 1 {
		t.Fatalf("services() has %d constructors of postgres.Service, want 1", replaced)
	}

	defer func() {
		if r := recover(); r != nil {
			panicked = fmt.Sprint(r)
		}
	}()

	return app.NewApp("localhost", 8080, routes(), constructors, models(), &config{}).Handler(), ""
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// emptyEnv empties every variable the config reads, then sets env.
func emptyEnv(t *testing.T, env map[string]string) {
	t.Helper()
	for _, name := range taggedEnv {
		t.Setenv(name, "")
	}
	for name, value := range env {
		t.Setenv(name, value)
	}
}

// localDir is a directory holding CI's file as local.yml and no export.
func localDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	copyFile(t, ".basetobase/ci/local.yml", filepath.Join(dir, "local.yml"))

	return dir
}

func TestG2ProductionStart(t *testing.T) {
	production := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		copyFile(t, "config.yml", filepath.Join(dir, "config.yml"))
		index := filepath.Join(dir, "kit", "fixture", "dist", "index.html")
		if err := os.MkdirAll(filepath.Dir(index), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(index, []byte("<!DOCTYPE html><html><head></head><body></body></html>"), 0o644); err != nil {
			t.Fatal(err)
		}

		return dir
	}

	for _, c := range []struct {
		name   string
		env    map[string]string
		panics string
	}{
		{"both secrets set", map[string]string{"AUTH_API_KEY": madeUp, "AUTH_WEB_SECRET": madeUp}, ""},
		{"no API key", map[string]string{"AUTH_WEB_SECRET": madeUp}, "auth_api_key"},
		{"no web secret", map[string]string{"AUTH_API_KEY": madeUp}, "auth_web_secret"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := production(t)
			emptyEnv(t, c.env)
			t.Setenv("ENV", "PRODUCTION")

			handler, panicked := start(t, dir)

			if c.panics == "" {
				if panicked != "" || handler == nil {
					t.Fatalf("start panicked with %q, want a handler", panicked)
				}
				return
			}
			if !strings.Contains(panicked, c.panics) {
				t.Errorf("start panicked with %q, want a panic naming %s", panicked, c.panics)
			}
		})
	}

	t.Run("outside production, CI's file and no secret", func(t *testing.T) {
		dir := localDir(t)
		emptyEnv(t, nil)
		t.Setenv("ENV", "")

		_, panicked := start(t, dir)

		if !strings.Contains(panicked, "auth_web_secret") {
			t.Errorf("start panicked with %q, want a panic naming auth_web_secret", panicked)
		}
	})
}

func TestG4NoExport(t *testing.T) {
	dir := localDir(t)
	emptyEnv(t, map[string]string{"AUTH_WEB_SECRET": madeUp})
	t.Setenv("ENV", "")

	handler, panicked := start(t, dir)
	if panicked != "" {
		t.Fatalf("start panicked with %q", panicked)
	}
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

		return rec
	}

	home := get("/")
	if home.Code != http.StatusServiceUnavailable {
		t.Errorf("GET / = %d, want 503", home.Code)
	}
	if got := home.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("GET / Content-Type = %q, want application/problem+json", got)
	}
	var problem struct {
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(home.Body.Bytes(), &problem); err != nil {
		t.Fatalf("GET / body does not parse: %v", err)
	}
	if problem.Detail != "web app not built" {
		t.Errorf("GET / detail = %q, want %q", problem.Detail, "web app not built")
	}

	if code := get("/health").Code; code != http.StatusOK {
		t.Errorf("GET /health = %d, want 200", code)
	}
	for _, path := range []string{"/hello", "/v1/orders"} {
		if code := get(path).Code; code != http.StatusUnauthorized {
			t.Errorf("GET %s with no caller = %d, want 401", path, code)
		}
	}
}

// TestG6OtherStartersSignIn holds what the Mainline reviewer, who starts this
// server too, is told about sign-in.
func TestG6OtherStartersSignIn(t *testing.T) {
	const start = "`AUTH_WEB_SECRET=$(openssl rand -base64 48) go run . "
	const script = ".basetobase/ci/sign-in.sh"

	b, err := os.ReadFile(".basetobase/patrol/mainline.md")
	if err != nil {
		t.Fatal(err)
	}
	mainline := string(b)
	starts, refusals := 0, 0
	for _, line := range strings.Split(mainline, "\n") {
		if strings.Contains(line, "go run . ") {
			starts++
			if !strings.Contains(line, start) {
				t.Errorf("mainline.md starts the server with %q, want a command that begins %s", line, start)
			}
		}
		if strings.Contains(line, "401") && strings.Contains(line, "correct") {
			refusals++
		}
	}
	if starts != 1 {
		t.Errorf("mainline.md has %d lines that start the server, want 1", starts)
	}
	if refusals == 0 {
		t.Error("mainline.md has no line that says a 401 is correct")
	}
	for _, want := range []string{"`go run ./pkg/auth/authtest/fakeworkos -addr :9100 -client-id client_test", script} {
		if !strings.Contains(mainline, want) {
			t.Errorf("mainline.md does not name %s", want)
		}
	}

	b, err = os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	readme := string(b)
	const secret = "AUTH_WEB_SECRET=$(openssl rand -base64 48) "
	starts = 0
	for rest, at := readme, 0; ; {
		i := strings.Index(rest, "go run .")
		if i < 0 {
			break
		}
		at += i
		rest = rest[i+len("go run ."):]
		if !strings.HasPrefix(rest, "/") {
			starts++
			if !strings.HasSuffix(readme[:at], secret) {
				t.Errorf("README.md has a `go run .` that does not follow %s", secret)
			}
		}
		at += len("go run .")
	}
	if starts == 0 {
		t.Error("README.md has no line that starts the server")
	}
	for _, want := range []string{
		"go run ./pkg/auth/authtest/fakeworkos -addr :9100 -client-id client_test",
		script,
		"A `local.yml` copied before sign-in was added has no `auth` section, so the server stops at start naming an `auth` key: copy the file again.",
	} {
		if !strings.Contains(readme, want) {
			t.Errorf("README.md does not hold %q", want)
		}
	}

	guide, err := os.ReadFile(".basetobase/CLAUDE.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(guide), "ci/sign-in.sh") {
		t.Error(".basetobase/CLAUDE.md does not name ci/sign-in.sh")
	}

	info, err := os.Stat(script)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o111 != 0o111 {
		t.Errorf("%s has mode %v, want an executable file", script, info.Mode())
	}
}

func TestConfigEnvTags(t *testing.T) {
	var got []string
	typ := reflect.TypeOf(config{})
	for i := 0; i < typ.NumField(); i++ {
		section := typ.Field(i).Type
		for j := 0; j < section.NumField(); j++ {
			if env := section.Field(j).Tag.Get("env"); env != "" {
				got = append(got, env)
			}
		}
	}

	want := append([]string(nil), taggedEnv...)
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("env tags = %v, want %v", got, want)
	}
}

func isSelector(e ast.Expr, pkg, name string) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	x, ok := sel.X.(*ast.Ident)

	return ok && x.Name == pkg && sel.Sel.Name == name
}

func isIdent(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)

	return ok && id.Name == name
}

func TestMainUsesListenAddr(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	foundListen, foundNewApp := false, false
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			if n.Tok != token.DEFINE || len(n.Lhs) != 2 || len(n.Rhs) != 1 {
				return true
			}
			call, ok := n.Rhs[0].(*ast.CallExpr)
			if !ok || !isSelector(call.Fun, "app", "ListenAddr") || len(call.Args) != 2 {
				return true
			}
			host, hostOK := call.Args[0].(*ast.BasicLit)
			port, portOK := call.Args[1].(*ast.BasicLit)
			if isIdent(n.Lhs[0], "host") && isIdent(n.Lhs[1], "port") &&
				hostOK && host.Kind == token.STRING && host.Value == strconv.Quote("localhost") &&
				portOK && port.Kind == token.INT && port.Value == "8080" {
				foundListen = true
			}
		case *ast.CallExpr:
			if isSelector(n.Fun, "app", "NewApp") && len(n.Args) >= 2 &&
				isIdent(n.Args[0], "host") && isIdent(n.Args[1], "port") {
				foundNewApp = true
			}
		}

		return true
	})

	if !foundListen {
		t.Error(`main.go has no host, port := app.ListenAddr("localhost", 8080)`)
	}
	if !foundNewApp {
		t.Error("main.go has no app.NewApp call with host and port as its first two arguments")
	}
}

func TestG3ReservedPaths(t *testing.T) {
	want := app.ReservedPaths(routes())
	right, err := json.MarshalIndent(want, "", "  ")
	if err != nil {
		t.Fatal(err)
	}

	const path = "kit/fixture/reserved-paths.json"
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v\n%s must hold:\n%s", err, path, right)
	}

	var got []string
	if err := json.Unmarshal(data, &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%s is not app.ReservedPaths(routes()) (%v). It must hold:\n%s", path, err, right)
	}
}
