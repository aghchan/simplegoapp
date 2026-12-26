package auth

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
)

const testResource = "https://a.example/mcp"

const testMetadataURL = "https://a.example/.well-known/oauth-protected-resource/mcp"

type recordingLogger struct {
	mu      sync.Mutex
	entries []string
	leak    leakCheck // the secrets no line may hold, for a log of newSessionServiceFor
}

func (this *recordingLogger) record(msg string, kvs ...interface{}) {
	this.mu.Lock()
	defer this.mu.Unlock()
	this.entries = append(this.entries, fmt.Sprint(append([]interface{}{msg}, kvs...)...))
}

func (this *recordingLogger) Info(msg string, kvs ...interface{})  { this.record(msg, kvs...) }
func (this *recordingLogger) Warn(msg string, kvs ...interface{})  { this.record(msg, kvs...) }
func (this *recordingLogger) Error(msg string, kvs ...interface{}) { this.record(msg, kvs...) }
func (this *recordingLogger) Fatal(msg string, kvs ...interface{}) { this.record(msg, kvs...) }

func (this *recordingLogger) Entries() []string {
	this.mu.Lock()
	defer this.mu.Unlock()
	return append([]string(nil), this.entries...)
}

func newTestService(t *testing.T, iss *authtest.Issuer) *service {
	t.Helper()
	return NewService(iss.Config(testResource), &recordingLogger{}, nil).(*service)
}

// serve runs req through the middleware around a handler that answers 200 and
// the caller's subject, or "none".
func serve(s *service, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	s.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		subject := "none"
		if id, ok := FromContext(r.Context()); ok {
			subject = id.Subject
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(subject))
	})).ServeHTTP(rec, req)
	return rec
}
