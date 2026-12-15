package mcp

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/mcp/internal/measure"
)

// withMeasureHook sets measure.Current to a fresh hook until the test ends.
func withMeasureHook(t *testing.T) *measure.Hook {
	t.Helper()
	h := &measure.Hook{}
	if !measure.Current.CompareAndSwap(nil, h) {
		t.Fatal("measure.Current is already set")
	}
	t.Cleanup(func() { measure.Current.Store(nil) })
	return h
}

func TestMeasureHookUnsetIsProduction(t *testing.T) {
	if measure.Current.Load() != nil {
		t.Fatal("measure.Current is set outside a test that sets it")
	}
	c := newConnector(t, echoTool())
	r := decodeCall(t, c.post("user-1", toolCall("echo", `{"text":"hi","nested":{"flag":true}}`)))
	want, _ := json.Marshal(echoOut{"hi", "user-1"})
	if r.IsError || r.Text != string(want) || !bytes.Equal(r.Structured, want) {
		t.Fatalf("result = %+v, want %s", r, want)
	}
	lines := c.log.find("tool call")
	if len(lines) != 1 || lines[0].level != "info" || lines[0].kv["outcome"] != "ok" || lines[0].kv["tool"] != "echo" {
		t.Fatalf("log = %s", c.log.text())
	}
}

func TestMeasureHookSetRegistersReadersAndCounts(t *testing.T) {
	h := withMeasureHook(t)
	c := newConnector(t, echoTool())
	if got := h.Readers(); got != 0 {
		t.Fatalf("Readers idle = %d, want 0", got)
	}
	if got := c.inner.readerCount(); got != 0 {
		t.Fatalf("readerCount idle = %d, want 0", got)
	}
	r := decodeCall(t, c.post("user-1", toolCall("echo", `{"text":"hi","nested":{"flag":true}}`)))
	if r.IsError {
		t.Fatalf("result = %+v", r)
	}
	if got := h.Entered(); got != 1 {
		t.Fatalf("Entered = %d, want 1", got)
	}
}

func TestMeasureHookStandIn(t *testing.T) {
	h := withMeasureHook(t)
	c := newConnector(t, echoTool())
	h.SetStandIn([]byte(`{"text":"stand","subject":"in"}`))
	r := decodeCall(t, c.post("user-1", toolCall("echo", `{"text":"hi","nested":{"flag":true}}`)))
	if r.IsError || r.Text != `{"text":"stand","subject":"in"}` {
		t.Fatalf("result = %+v", r)
	}
	h.SetStandIn(bytes.Repeat([]byte("x"), maxResultBytes+1))
	r = decodeCall(t, c.post("user-1", toolCall("echo", `{"text":"hi","nested":{"flag":true}}`)))
	if !r.IsError || r.Text != "result too large" {
		t.Fatalf("oversized stand-in: %+v", r)
	}
	lines := c.log.find("tool call")
	if last := lines[len(lines)-1]; last.level != "error" || last.kv["outcome"] != "result too large" {
		t.Fatalf("log = %s", c.log.text())
	}
}
