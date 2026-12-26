package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/mcp/internal/wire"
)

const testResource = "https://a.example/mcp"

type logLine struct {
	level, msg string
	kv         map[string]any
}

type recordingLogger struct {
	mu   sync.Mutex
	logs []logLine
	// sent, when not nil, also receives each line; a full channel drops it.
	sent chan logLine
}

func newRecordingLogger() *recordingLogger {
	return &recordingLogger{sent: make(chan logLine, 4096)}
}

func (this *recordingLogger) record(level, msg string, kvs []interface{}) {
	kv := map[string]any{}
	for i := 0; i+1 < len(kvs); i += 2 {
		kv[fmt.Sprint(kvs[i])] = kvs[i+1]
	}
	line := logLine{level: level, msg: msg, kv: kv}
	this.mu.Lock()
	this.logs = append(this.logs, line)
	this.mu.Unlock()
	if this.sent != nil {
		select {
		case this.sent <- line:
		default:
		}
	}
}

// waitLine returns the next line sent with msg, failing after d.
func (this *recordingLogger) waitLine(t *testing.T, msg string, d time.Duration) logLine {
	t.Helper()
	timeout := time.After(d)
	for {
		select {
		case l := <-this.sent:
			if l.msg == msg {
				return l
			}
		case <-timeout:
			t.Fatalf("no %q line within %v:\n%s", msg, d, this.text())
			return logLine{}
		}
	}
}

// noLineWithin fails if a line with msg is sent within d.
func (this *recordingLogger) noLineWithin(t *testing.T, msg string, d time.Duration) {
	t.Helper()
	timeout := time.After(d)
	for {
		select {
		case l := <-this.sent:
			if l.msg == msg {
				t.Fatalf("a second %q line: %+v", msg, l)
			}
		case <-timeout:
			return
		}
	}
}

func (this *recordingLogger) Info(msg string, kvs ...interface{})  { this.record("info", msg, kvs) }
func (this *recordingLogger) Warn(msg string, kvs ...interface{})  { this.record("warn", msg, kvs) }
func (this *recordingLogger) Error(msg string, kvs ...interface{}) { this.record("error", msg, kvs) }
func (this *recordingLogger) Fatal(msg string, kvs ...interface{}) { this.record("fatal", msg, kvs) }

func (this *recordingLogger) lines() []logLine {
	this.mu.Lock()
	defer this.mu.Unlock()
	return append([]logLine(nil), this.logs...)
}

func (this *recordingLogger) find(msg string) []logLine {
	var out []logLine
	for _, l := range this.lines() {
		if l.msg == msg {
			out = append(out, l)
		}
	}
	return out
}

// text is every level, message, key and %v value, one log line per text line.
func (this *recordingLogger) text() string {
	var b strings.Builder
	for _, l := range this.lines() {
		fmt.Fprintf(&b, "%s %s", l.level, l.msg)
		for k, v := range l.kv {
			fmt.Fprintf(&b, " %s=%v", k, v)
		}
		b.WriteString("\n")
	}
	return b.String()
}

type connector struct {
	h     http.Handler
	inner *handler
	iss   *authtest.Issuer
	log   *recordingLogger
}

func newConnector(t testing.TB, tools ...Tool) *connector {
	t.Helper()
	log := newRecordingLogger()
	c := newConnectorLog(t, log, tools...)
	c.log = log
	return c
}

// newConnectorLog builds a connector whose handler logs to log; sign-in keeps
// its own logger. Its log field is left nil.
func newConnectorLog(t testing.TB, log logger.Logger, tools ...Tool) *connector {
	t.Helper()
	iss := authtest.NewIssuer(t)
	inner := NewHandler(log, Info{Name: "test", Version: "1.0.0"}, tools).(*handler)
	return &connector{
		h:     auth.NewService(iss.Config(testResource), logger.NewService(), nil).Middleware()(inner),
		inner: inner,
		iss:   iss,
	}
}

func (this *connector) token(subject string) string {
	return this.iss.Token("RS256", this.iss.Claims(subject, testResource, time.Now()))
}

func mcpRequest(token, body string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return req
}

// post sends body as subject; an empty subject sends no token.
func (this *connector) post(subject, body string) *httptest.ResponseRecorder {
	token := ""
	if subject != "" {
		token = this.token(subject)
	}
	w := httptest.NewRecorder()
	this.h.ServeHTTP(w, mcpRequest(token, body))
	return w
}

func rpc(method, params string) string { return wire.Request(method, params) }

func toolCall(name, args string) string { return wire.ToolCall(name, args) }

type callResult struct {
	IsError    bool
	Text       string
	Structured json.RawMessage
	ErrCode    int
}

func decodeCall(t *testing.T, w *httptest.ResponseRecorder) callResult {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
	}
	var env struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			StructuredContent json.RawMessage `json:"structuredContent"`
		} `json:"result"`
		Error struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("body not json: %v: %s", err, w.Body.String())
	}
	r := callResult{IsError: env.Result.IsError, Structured: env.Result.StructuredContent, ErrCode: env.Error.Code}
	if len(env.Result.Content) > 0 {
		r.Text = env.Result.Content[0].Text
	}
	return r
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

type nestedIn struct {
	Flag bool `json:"flag"`
}

type echoIn struct {
	Text   string   `json:"text" jsonschema:"the text to echo"`
	Count  *int     `json:"count"`
	Nested nestedIn `json:"nested"`
}

type echoOut struct {
	Text    string `json:"text"`
	Subject string `json:"subject"`
}

var echoRuns atomic.Int32

func echoTool() Tool {
	return NewTool(Spec{Name: "echo", Title: "Echo", Description: "Echoes the text back", ReadOnly: true},
		func(ctx context.Context, in echoIn) (echoOut, error) {
			echoRuns.Add(1)
			id, _ := auth.FromContext(ctx)
			return echoOut{Text: in.Text, Subject: id.Subject}, nil
		})
}

type noteIn struct {
	Note string `json:"note"`
}

type noteOut struct {
	Saved bool `json:"saved"`
}

func writeNoteTool() Tool {
	return NewTool(Spec{Name: "write_note", Title: "Write note", Description: "Writes a note", Destructive: true, Idempotent: true},
		func(ctx context.Context, in noteIn) (noteOut, error) {
			return noteOut{Saved: true}, nil
		})
}

func TestRecordingLogger(t *testing.T) {
	log := &recordingLogger{}
	log.Info("hello", "k", 1)
	log.Error("boom", "err", "x")
	if got := log.find("hello"); len(got) != 1 || got[0].kv["k"] != 1 || len(log.lines()) != 2 {
		t.Fatalf("lines = %+v", log.lines())
	}
	if text := log.text(); !strings.Contains(text, "info hello k=1\n") || !strings.Contains(text, "error boom err=x\n") {
		t.Fatalf("text = %q", text)
	}
}
