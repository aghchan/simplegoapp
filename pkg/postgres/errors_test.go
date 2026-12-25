package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

type codeError struct{ code string }

func (this codeError) Error() string    { return "failed " + marker + " (SQLSTATE " + this.code + ")" }
func (this codeError) SQLState() string { return this.code }

// assertCallError checks err is the package's wrapper, reads want and holds no
// marker.
func assertCallError(t *testing.T, err error, want string) {
	t.Helper()
	if _, ok := err.(*callError); !ok {
		t.Fatalf("err is %T, want *callError", err)
	}
	if err.Error() != want || strings.Contains(err.Error(), marker) {
		t.Errorf("err = %q, want %q", err, want)
	}
}

func TestErrorsCarryNoDriverText(t *testing.T) {
	causes := []struct {
		name string
		err  error
		want string
	}{
		{"plain error", errors.New(`parsing "` + marker + `"`), "postgres: *errors.errorString"},
		{"driver error", stateError{`invalid input syntax: "` + marker + `"`}, "postgres: SQLSTATE 22P02"},
		{"canceled", fmt.Errorf("%s: %w", marker, context.Canceled), "postgres: context canceled"},
		{"timed out", fmt.Errorf("%s: %w", marker, context.DeadlineExceeded), "postgres: context deadline exceeded"},
		{"lost connection", fmt.Errorf("%v; %w", stateError{`terminating "` + marker + `" (SQLSTATE 57P01)`}, errors.New("conn closed")), "postgres: SQLSTATE 57P01, joined"},
	}
	for _, c := range causes {
		t.Run("wrap/"+c.name, func(t *testing.T) {
			if !strings.Contains(c.err.Error(), marker) {
				t.Fatalf("control: the cause %q lacks the marker", c.err)
			}
			got := wrap(c.err)
			assertCallError(t, got, c.want)
			if errors.Unwrap(got) != c.err {
				t.Errorf("Unwrap = %v, want the cause", errors.Unwrap(got))
			}
			if again := wrap(got); again != got {
				t.Errorf("wrap of a wrapped error = %#v, want it unchanged", again)
			}
		})
	}
	if got := wrap(nil); got != nil {
		t.Errorf("wrap(nil) = %v, want nil", got)
	}
}

func TestCode(t *testing.T) {
	duplicate := codeError{"23505"}
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"driver error", duplicate, "23505"},
		{"wrapped driver error", wrap(duplicate), "23505"},
		{"wrapped plain error", wrap(errors.New("boom")), ""},
		{"joined, the code only in the text", wrap(fmt.Errorf("%v; %w", duplicate, errors.New("conn closed"))), ""},
		{"joined, the rollback has a code", wrap(fmt.Errorf("%v; %w", duplicate, codeError{"57P01"})), "57P01"},
		{"nil", nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Code(c.err); got != c.want {
				t.Errorf("Code = %q, want %q", got, c.want)
			}
		})
	}

	if got := wrap(duplicate).Error(); got != "postgres: SQLSTATE 23505" {
		t.Errorf("Error() = %q, want the kind", got)
	}
	// errorKind does read a joined error's text for the log; Code must not
	if got := wrap(fmt.Errorf("%v; %w", duplicate, errors.New("conn closed"))).Error(); got != "postgres: SQLSTATE 23505, joined" {
		t.Errorf("Error() = %q, want the joined kind", got)
	}
}

func TestNotFoundPassesThrough(t *testing.T) {
	if got := wrap(ErrNotFound); got != ErrNotFound {
		t.Errorf("wrap(ErrNotFound) = %#v, want ErrNotFound itself", got)
	}

	joined := wrap(fmt.Errorf("%v; %w", errors.New(marker), ErrNotFound))
	if strings.Contains(joined.Error(), marker) {
		t.Errorf("a joined ErrNotFound shows the text in front of it: %q", joined)
	}
	if joined == ErrNotFound || !errors.Is(joined, ErrNotFound) {
		t.Errorf("a joined ErrNotFound = %#v, want it wrapped and still matching ErrNotFound", joined)
	}
}
