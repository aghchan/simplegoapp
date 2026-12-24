package postgres

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/logger"
	"gorm.io/gorm"
)

type logCall struct {
	level string
	msg   string
	kv    []interface{}
}

type recordingLogger struct {
	calls []logCall
}

func (this *recordingLogger) record(level, msg string, kv []interface{}) {
	this.calls = append(this.calls, logCall{level: level, msg: msg, kv: kv})
}

func (this *recordingLogger) Info(msg string, kv ...interface{})  { this.record("info", msg, kv) }
func (this *recordingLogger) Warn(msg string, kv ...interface{})  { this.record("warn", msg, kv) }
func (this *recordingLogger) Error(msg string, kv ...interface{}) { this.record("error", msg, kv) }
func (this *recordingLogger) Fatal(msg string, kv ...interface{}) { this.record("fatal", msg, kv) }

func (this *recordingLogger) loggedError(t *testing.T) string {
	t.Helper()
	if len(this.calls) != 1 || this.calls[0].msg != "connecting to postgres" {
		t.Fatalf("calls = %+v", this.calls)
	}
	kv := this.calls[0].kv
	if len(kv) != 2 || kv[0] != "error" {
		t.Fatalf("kv = %v", kv)
	}
	s, ok := kv[1].(string)
	if !ok {
		t.Fatalf("logged error is %T, want string", kv[1])
	}

	return s
}

func stubOpen(t *testing.T, fn func(dsn string, logger logger.Logger) (*gorm.DB, error)) {
	t.Helper()
	orig := open
	open = fn
	t.Cleanup(func() { open = orig })
}

func TestConnectPanicsOnDSNError(t *testing.T) {
	t.Setenv("ENV", "")
	calls := 0
	stubOpen(t, func(string, logger.Logger) (*gorm.DB, error) { calls++; return nil, nil })

	c := dsnConfig(sp("bogus"))
	_, wantErrDSN := dsn(c)

	defer func() {
		r := recover()
		if err, ok := r.(error); !ok || err.Error() != wantErrDSN.Error() {
			t.Fatalf("panic = %v, want %v", r, wantErrDSN)
		}
		if calls != 0 {
			t.Fatalf("open called %d times", calls)
		}
	}()
	connect(&recordingLogger{}, c)
}

func TestConnectRedactsPassword(t *testing.T) {
	t.Setenv("ENV", "")
	c := dsnConfig(nil)
	c["postgres_user"] = "app"
	c["postgres_password"] = "p@ss/w:rd?#1"
	full, err := dsn(c)
	if err != nil {
		t.Fatal(err)
	}
	raw, escaped := "p@ss/w:rd?#1", "p%40ss%2Fw%3Ard%3F%231"

	var stubErr error
	stubOpen(t, func(d string, _ logger.Logger) (*gorm.DB, error) {
		stubErr = fmt.Errorf("failed: raw %s escaped %s dsn %s", raw, escaped, d)
		return nil, stubErr
	})

	log := &recordingLogger{}
	connect(log, c)

	for _, s := range []string{raw, escaped, full} {
		if !strings.Contains(stubErr.Error(), s) {
			t.Fatalf("control: stub error lacks %q", s)
		}
	}
	got := log.loggedError(t)
	for _, s := range []string{raw, escaped, full} {
		if strings.Contains(got, s) {
			t.Fatalf("logged %q contains %q", got, s)
		}
	}
	if want := "failed: raw xxxxx escaped xxxxx dsn xxxxx"; got != want {
		t.Fatalf("logged %q, want %q", got, want)
	}
}

func TestConnectEmptyPasswordRedactsDSNOnly(t *testing.T) {
	t.Setenv("ENV", "")
	c := dsnConfig(nil)
	c["postgres_password"] = ""
	full, _ := dsn(c)
	stubOpen(t, func(d string, _ logger.Logger) (*gorm.DB, error) {
		return nil, errors.New("dial " + d + " refused")
	})

	log := &recordingLogger{}
	connect(log, c)

	if got := log.loggedError(t); got != "dial xxxxx refused" {
		t.Fatalf("logged %q (dsn %q)", got, full)
	}
}

func TestConnectRedactsShortPassword(t *testing.T) {
	t.Setenv("ENV", "")
	stubOpen(t, func(string, logger.Logger) (*gorm.DB, error) {
		return nil, errors.New("password authentication failed")
	})

	log := &recordingLogger{}
	connect(log, dsnConfig(nil))

	if got := log.loggedError(t); got != "xxxxx authentication failed" {
		t.Fatalf("logged %q", got)
	}
}

func TestConnectRedactsOnePass(t *testing.T) {
	t.Setenv("ENV", "")
	c := dsnConfig(nil)
	c["postgres_password"] = "x"
	stubOpen(t, func(string, logger.Logger) (*gorm.DB, error) {
		return nil, errors.New("x failed")
	})

	log := &recordingLogger{}
	connect(log, c)

	if got := log.loggedError(t); got != "xxxxx failed" {
		t.Fatalf("logged %q", got)
	}
}
