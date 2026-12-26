package testdb

import (
	"strings"
	"testing"
)

const startHint = "postgres not running on :5434; start with: docker run -d --rm --name simplegoapp-test-pg"

func TestQ4Require(t *testing.T) {
	t.Run("open port", func(t *testing.T) {
		Require(t)
		for _, require := range []string{"", "1"} {
			t.Setenv("REQUIRE_POSTGRES", require)
			if skipped, failed, message := Outcome(Require); skipped || failed {
				t.Errorf("REQUIRE_POSTGRES=%q: skipped %v, failed %v: %s", require, skipped, failed, message)
			}
		}
	})

	t.Run("closed port", func(t *testing.T) {
		ClosePort(t)

		t.Setenv("REQUIRE_POSTGRES", "")
		skipped, failed, message := Outcome(Require)
		if !skipped || failed || !strings.HasPrefix(message, startHint) {
			t.Errorf("without REQUIRE_POSTGRES: skipped %v, failed %v: %s", skipped, failed, message)
		}

		t.Setenv("REQUIRE_POSTGRES", "1")
		skipped, failed, message = Outcome(Require)
		if skipped || !failed || !strings.HasPrefix(message, "REQUIRE_POSTGRES=1 and "+startHint) {
			t.Errorf("with REQUIRE_POSTGRES=1: skipped %v, failed %v: %s", skipped, failed, message)
		}
	})
}
