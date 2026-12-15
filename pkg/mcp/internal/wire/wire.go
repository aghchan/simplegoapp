// Package wire builds the one JSON-RPC request envelope every size rule and
// test of pkg/mcp is measured against.
package wire

import "encoding/json"

// Request is the envelope for method; params is left out when empty.
func Request(method, params string) string {
	s := `{"jsonrpc":"2.0","id":1,"method":"` + method + `"`
	if params != "" {
		s += `,"params":` + params
	}
	return s + `}`
}

// ToolCall is a tools/call Request for the named tool; arguments is left out
// when empty.
func ToolCall(name, args string) string {
	n, err := json.Marshal(name)
	if err != nil {
		panic(err)
	}
	p := `{"name":` + string(n)
	if args != "" {
		p += `,"arguments":` + args
	}
	return Request("tools/call", p+`}`)
}
