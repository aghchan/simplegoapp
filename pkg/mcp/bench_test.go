package mcp

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func BenchmarkToolCall(b *testing.B) {
	for _, alg := range []string{"RS256", "ES256"} {
		b.Run(alg, func(b *testing.B) {
			c := newConnector(b, echoTool())
			token := c.iss.Token(alg, c.iss.Claims("user-1", testResource, time.Now()))
			body := toolCall("echo", `{"text":"hi","nested":{"flag":true}}`)
			b.ReportAllocs()
			for b.Loop() {
				w := httptest.NewRecorder()
				c.h.ServeHTTP(w, mcpRequest(token, body))
				if w.Code != http.StatusOK {
					b.Fatalf("status = %d: %s", w.Code, w.Body.String())
				}
			}
		})
	}
}
