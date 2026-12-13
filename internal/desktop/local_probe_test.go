package desktop

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLocalProbeGenericEndpoint(t *testing.T) {
	var mode string
	var calls int
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/custom-rpc" || r.Method != "POST" {
			t.Error("unexpected target or method")
			w.WriteHeader(400)
			return
		}
		if r.Header.Get("Authorization") != "" {
			t.Error("unexpected credential")
		}
		switch mode {
		case "auth":
			w.WriteHeader(401)
		case "redirect":
			http.Redirect(w, r, "/other", 302)
		case "bad":
			w.Write([]byte("not MCP"))
		case "sse":
			w.Header().Set("Content-Type", "text/event-stream")
			w.Write([]byte("data: {\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"protocolVersion\":\"2025-06-18\",\"serverInfo\":{\"name\":\"generic fixture\"}}}\n\n"))
		default:
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18","serverInfo":{"name":"generic fixture"}}}`))
		}
	}))
	defer h.Close()
	for _, x := range []struct{ mode, want string }{{"", "initialize passed"}, {"auth", "authentication required"}, {"redirect", "HTTP Found"}, {"bad", "invalid initialize response"}, {"sse", "initialize passed"}} {
		mode = x.mode
		if got := probeLocalMCP(context.Background(), h.URL+"/custom-rpc"); !strings.Contains(got, x.want) {
			t.Fatal(mode, got)
		}
	}
	if calls != 5 {
		t.Fatal("unexpected request count", calls)
	}
	if got := probeLocalMCP(context.Background(), "http://192.168.0.1:8000/mcp"); !strings.Contains(got, "unsupported") {
		t.Fatal(got)
	}
}
