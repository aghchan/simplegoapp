package wire

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

func TestToolCallBytes(t *testing.T) {
	got := ToolCall("t", `{"s":""}`)
	want := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"t","arguments":{"s":""}}}`
	if got != want || len(got) != 81+8 {
		t.Fatalf("ToolCall = %s (%d bytes)", got, len(got))
	}
	if got := ToolCall("t", ""); strings.Contains(got, "arguments") {
		t.Fatalf("empty args not left out: %s", got)
	}
	if got := Request("ping", ""); got != `{"jsonrpc":"2.0","id":1,"method":"ping"}` {
		t.Fatalf("Request = %s", got)
	}
	if got := Request("x", `{"a":1}`); got != `{"jsonrpc":"2.0","id":1,"method":"x","params":{"a":1}}` {
		t.Fatalf("Request with params = %s", got)
	}

	valid := regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	for _, name := range []string{"a", "echo", "write_note", "a" + strings.Repeat("9", 63), strings.Repeat("z_", 32)} {
		if !valid.MatchString(name) {
			t.Fatalf("test name %q is not a valid tool name", name)
		}
		var env struct {
			Params struct {
				Name string `json:"name"`
			} `json:"params"`
		}
		body := ToolCall(name, "")
		if !strings.Contains(body, `"name":"`+name+`"`) || json.Unmarshal([]byte(body), &env) != nil || env.Params.Name != name {
			t.Fatalf("name %q encoded as %s", name, body)
		}
	}
}
