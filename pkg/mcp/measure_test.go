package mcp

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/mcp/internal/measure"
)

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
