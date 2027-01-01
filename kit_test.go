package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestKitModuleAndGuide(t *testing.T) {
	for path, line := range map[string]string{
		// a module of its own keeps kit/ out of this one's packages and of the zip an app downloads
		"kit/go.mod": "module github.com/aghchan/simplegoapp/kit",
		// a review calls a broken rule Important only when the rule stands under this heading
		"kit/CLAUDE.md": "## Architecture rules",
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Error(err)
			continue
		}
		if !slices.Contains(strings.Split(string(data), "\n"), line) {
			t.Errorf("%s has no line %q", path, line)
		}
	}
}

// The kit reads a reason it does not know as "unavailable", so one added to the
// server alone would tell a person the wrong thing, and no other test would fail.
func TestKitSignInReasons(t *testing.T) {
	data, err := os.ReadFile("kit/src/client/reasons.ts")
	if err != nil {
		t.Fatal(err)
	}
	list := regexp.MustCompile(`signInErrors = \[([^\]]*)\]`).FindSubmatch(data)
	if list == nil {
		t.Fatal("reasons.ts has no signInErrors list")
	}
	var known []string
	for _, match := range regexp.MustCompile(`'([^']*)'`).FindAllSubmatch(list[1], -1) {
		known = append(known, string(match[1]))
	}
	design := []string{"expired", "denied", "unavailable", "restart", "invalid_request", "not_allowed"}
	if !slices.Equal(known, design) {
		t.Errorf("signInErrors = %q, want %q", known, design)
	}

	constants, literals := serverSignInReasons(t)
	if len(constants) == 0 || len(literals) == 0 {
		t.Fatalf("pkg/auth gave the FailReason constants %q and the signInPath literals %q, want some of each", constants, literals)
	}
	for _, reason := range slices.Concat(constants, literals) {
		if !slices.Contains(known, reason) {
			t.Errorf("pkg/auth sends the reason %q, which signInErrors lacks", reason)
		}
	}
}

// serverSignInReasons reads from pkg/auth's source the values of its FailReason
// constants and the string literals it gives signInPath.
func serverSignInReasons(t *testing.T) (constants, literals []string) {
	t.Helper()
	paths, err := filepath.Glob("pkg/auth/*.go")
	if err != nil {
		t.Fatal(err)
	}
	value := func(expr ast.Expr) (string, bool) {
		literal, ok := expr.(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING {
			return "", false
		}
		text, err := strconv.Unquote(literal.Value)
		return text, err == nil
	}
	named := func(expr ast.Expr, name string) bool {
		ident, ok := expr.(*ast.Ident)
		return ok && ident.Name == name
	}

	files := token.NewFileSet()
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.ValueSpec:
				if !named(node.Type, "FailReason") {
					break
				}
				for _, expr := range node.Values {
					reason, ok := value(expr)
					if !ok {
						t.Errorf("%s: a FailReason whose value is no string literal", files.Position(expr.Pos()))
						continue
					}
					constants = append(constants, reason)
				}
			case *ast.CallExpr:
				if !named(node.Fun, "signInPath") || len(node.Args) == 0 {
					break
				}
				if reason, ok := value(node.Args[0]); ok {
					literals = append(literals, reason)
				}
			}
			return true
		})
	}
	return constants, literals
}
