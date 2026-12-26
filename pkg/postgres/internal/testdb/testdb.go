// Package testdb holds what pkg/postgres's own tests and postgrestest share:
// the test server's address, and the rule that skips or fails a test when
// nothing listens there.
package testdb

import (
	"fmt"
	"net"
	"os"
	"runtime"
	"testing"
	"time"
)

// Addr is a variable so that a test can name a closed port.
var Addr = "localhost:5434"

const notRunning = "postgres not running on :5434; start with: " +
	"docker run -d --rm --name simplegoapp-test-pg -e POSTGRES_PASSWORD=password -e POSTGRES_DB=simplegoapp_test -p 5434:5432 postgres:16-alpine"

// Config is what postgres.NewService takes for a database on the test server.
func Config(database string) map[string]interface{} {
	return map[string]interface{}{
		"postgres_user":     "postgres",
		"postgres_password": "password",
		"postgres_host":     "localhost",
		"postgres_port":     "5434",
		"postgres_database": database,
	}
}

// Require skips the test when Addr accepts no connection, and fails it under
// REQUIRE_POSTGRES=1, which CI sets so that a green run skipped nothing.
func Require(t testing.TB) {
	t.Helper()

	conn, err := net.DialTimeout("tcp", Addr, time.Second)
	if err == nil {
		conn.Close()

		return
	}
	if os.Getenv("REQUIRE_POSTGRES") == "1" {
		t.Fatal("REQUIRE_POSTGRES=1 and " + notRunning)
	}
	t.Skip(notRunning)
}

// ClosePort points Addr at a port nothing listens on until the test ends.
func ClosePort(t testing.TB) {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("finding a free port: %v", err)
	}
	listener.Close()

	open := Addr
	Addr = listener.Addr().String()
	t.Cleanup(func() { Addr = open })
}

// Outcome runs run as a test of its own and reports how it ended, for a test of
// a helper that skips or fails its caller.
func Outcome(run func(t testing.TB)) (skipped, failed bool, message string) {
	t := &recorder{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer t.cleanUp()
		run(t)
	}()
	<-done

	return t.skipped, t.failed, t.message
}

// recorder has only the methods the helpers under test call; any other panics
// on the nil TB, which is there for the interface's unexported method.
type recorder struct {
	testing.TB

	skipped, failed bool
	message         string
	cleanups        []func()
}

func (this *recorder) Helper() {}

func (this *recorder) Cleanup(cleanup func()) {
	this.cleanups = append(this.cleanups, cleanup)
}

func (this *recorder) Skip(args ...interface{}) {
	this.skipped, this.message = true, fmt.Sprint(args...)
	runtime.Goexit()
}

func (this *recorder) Fatal(args ...interface{}) {
	this.failed, this.message = true, fmt.Sprint(args...)
	runtime.Goexit()
}

func (this *recorder) Fatalf(format string, args ...interface{}) {
	this.Fatal(fmt.Sprintf(format, args...))
}

func (this *recorder) Errorf(format string, args ...interface{}) {
	this.failed, this.message = true, fmt.Sprintf(format, args...)
}

func (this *recorder) cleanUp() {
	for i := len(this.cleanups) - 1; i >= 0; i-- {
		this.cleanups[i]()
	}
}
