package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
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

	for _, key := range []string{"ticketmaster_api_key", "postgres_user", "postgres_password"} {
		if m[key] != "" {
			t.Errorf("%s = %v, want empty", key, m[key])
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
}

// TestOtherStartersSignIn holds what the Mainline reviewer, who starts this
// server too, is told about sign-in.
func TestOtherStartersSignIn(t *testing.T) {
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
