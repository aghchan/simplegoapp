package mcp

import (
	"net/http"
	"net/http/httptest"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestM12RealListener(t *testing.T) {
	c := newConnector(t, echoTool())
	srv := httptest.NewServer(c.h)
	defer srv.Close()

	do := func(t *testing.T, change func(*http.Request)) *http.Response {
		t.Helper()
		req := mcpRequest(c.token("user-1"), rpc("ping", ""))
		req.RequestURI = ""
		u := srv.URL + "/mcp"
		parsed, _ := http.NewRequest(http.MethodPost, u, req.Body)
		parsed.Header = req.Header
		if change != nil {
			change(parsed)
		}
		resp, err := http.DefaultClient.Do(parsed)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = resp.Body.Close() })
		return resp
	}

	cases := []struct {
		name   string
		change func(*http.Request)
		want   int
	}{
		{"no accept", func(r *http.Request) { r.Header.Del("Accept") }, 400},
		{"text/plain", func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }, 415},
		{"old protocol", func(r *http.Request) { r.Header.Set("MCP-Protocol-Version", "1999-01-01") }, 400},
		{"current protocol", func(r *http.Request) { r.Header.Set("MCP-Protocol-Version", "2025-11-25") }, 200},
		{"foreign host", func(r *http.Request) { r.Host = "thetraveler.example.com" }, 200},
		{"origin", func(r *http.Request) { r.Header.Set("Origin", "https://claude.ai") }, 200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := do(t, tc.change).StatusCode; got != tc.want {
				t.Fatalf("status = %d, want %d", got, tc.want)
			}
		})
	}

	t.Run("control: SDK default refuses foreign host", func(t *testing.T) {
		server := sdk.NewServer(&sdk.Implementation{Name: "x", Version: "1"}, nil)
		ctl := httptest.NewServer(sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server },
			&sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
		defer ctl.Close()
		req, _ := http.NewRequest(http.MethodPost, ctl.URL+"/mcp", mcpRequest("", rpc("ping", "")).Body)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Host = "thetraveler.example.com"
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != 403 {
			t.Fatalf("status = %d, want 403", resp.StatusCode)
		}
	})

	t.Run("unchanged", func(t *testing.T) {
		resp := do(t, nil)
		if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/json" || resp.Header.Get("Mcp-Session-Id") != "" {
			t.Fatalf("status %d, headers %v", resp.StatusCode, resp.Header)
		}
	})
}
