package postgres

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/aghchan/simplegoapp/pkg/logger"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const slowQuery = 200 * time.Millisecond

// explained matches a placeholder as the postgres dialector's Explain leaves
// it when it is given no value to write in: `$1` comes back as `$1$`.
var explained = regexp.MustCompile(`\$(\d+)\$`)

// stateInText matches the code as pgconn ends an error's text with it.
var stateInText = regexp.MustCompile(`\(SQLSTATE ([0-9A-Z]{5})\)`)

// queryLog is gorm's logger over the framework's. A statement is logged in its
// parameterized form and an error by kind only: bound values and a driver's
// message, which quotes them, are caller data and stay out of the log.
type queryLog struct {
	logger logger.Logger
}

func newQueryLog(logger logger.Logger) queryLog {
	return queryLog{logger: logger}
}

// markKey keys a call's "logged" mark in its context: the statement's context
// is all gorm hands the logger that ties a Trace to the call behind it.
type markKey struct{}

// withMark returns ctx with a new mark, which Trace sets when it logs a failed
// statement.
func withMark(ctx context.Context) (context.Context, *bool) {
	logged := new(bool)

	return context.WithValue(ctx, markKey{}, logged), logged
}

func (this queryLog) LogMode(gormlogger.LogLevel) gormlogger.Interface {
	return this
}

// Info, Warn and Error log gorm's format string without its arguments, which
// can carry an error's text.
func (this queryLog) Info(_ context.Context, format string, _ ...interface{}) {
	this.logger.Info("postgres", "message", format)
}

func (this queryLog) Warn(_ context.Context, format string, _ ...interface{}) {
	this.logger.Warn("postgres", "message", format)
}

func (this queryLog) Error(_ context.Context, format string, _ ...interface{}) {
	this.logger.Error("postgres", "message", format)
}

func (this queryLog) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	elapsed := time.Since(begin)
	failed := err != nil && !errors.Is(err, gorm.ErrRecordNotFound)
	if !failed && elapsed <= slowQuery {
		return
	}

	sql, rows := fc()
	sql = explained.ReplaceAllString(sql, "$$$1")
	kv := []interface{}{"sql", sql, "rows", rows, "ms", elapsed.Milliseconds()}
	if failed {
		this.logger.Error("postgres query failed", append(kv, "error", errorKind(err))...)
		// gorm also traces statements no run started, which carry no mark
		if logged, ok := ctx.Value(markKey{}).(*bool); ok {
			*logged = true
		}

		return
	}

	this.logger.Warn("postgres query slow", kv...)
}

// ParamsFilter drops the bound values, so gorm explains the statement with its
// placeholders left in.
func (this queryLog) ParamsFilter(ctx context.Context, sql string, params ...interface{}) (string, []interface{}) {
	return dropParams(ctx, sql, params...)
}

func dropParams(_ context.Context, sql string, _ ...interface{}) (string, []interface{}) {
	return sql, nil
}

// errorKind names an error without its text. When a write fails and its
// rollback fails too, gorm joins the two with the first, the cause, flattened
// to text, so errors.As cannot reach its code: the last code in the text is
// taken instead. A caller's value sits inside a driver message, before that
// message's own code, so the last code is the driver's.
func errorKind(err error) string {
	var state interface{ SQLState() string }

	switch {
	case errors.As(err, &state):
		return "SQLSTATE " + state.SQLState()
	case errors.Is(err, context.Canceled):
		return "context canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "context deadline exceeded"
	}

	if codes := stateInText.FindAllStringSubmatch(err.Error(), -1); len(codes) > 0 {
		return "SQLSTATE " + codes[len(codes)-1][1] + ", joined"
	}

	return fmt.Sprintf("%T", err)
}
