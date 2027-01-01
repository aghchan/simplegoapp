package main

import (
	"os"
	"slices"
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
