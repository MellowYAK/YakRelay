package management

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/MellowYAK/YakRelay/internal/pilot"
)

func TestPrivateConnectionStatus(t *testing.T) {
	const bridge = "fixture-bridge-012345678901234567890123456"
	var calls atomic.Int32
	tlsServer := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+bridge || r.URL.Path != "/mcp" || r.Method != "POST" {
			t.Error("unexpected test request")
			http.Error(w, "denied", 403)
			return
		}
		var request struct {
			Method string `json:"method"`
		}
		if json.NewDecoder(r.Body).Decode(&request) != nil || request.Method != "initialize" {
			t.Error("unexpected MCP method")
			http.Error(w, "denied", 400)
			return
		}
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18","serverInfo":{"name":"fixture"}}}`)
	}))
	var ln net.Listener
	var err error
	var port int
	for port = 20500; port < 20600; port++ {
		ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			break
		}
	}
	if ln == nil {
		t.Fatal("no fixture port")
	}
	tlsServer.Listener.Close()
	tlsServer.Listener = ln
	tlsServer.StartTLS()
	defer tlsServer.Close()
	p := Project{Slug: "examplemcp", Name: "ExampleMCP", LocalURL: "http://127.0.0.1:8767/mcp", Revision: revA}
	route := pilot.Route{User: "alice", Project: "examplemcp", Device: "desktop", Origin: p.LocalURL, RelayPort: port, TokenSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(bridge))), AdapterCertSHA256: fmt.Sprintf("%x", sha256.Sum256(tlsServer.Certificate().Raw))}
	approval := &ConnectionApproval{Route: route, Revision: revA, SSHAccount: "yakrelay-device-desktop", BridgeToken: bridge}
	if e := approval.Validate(); e != nil {
		t.Fatal(e)
	}
	s := &fixtureStore{map[string][]Project{"alice-sub": {p}}}
	h := API{Store: s, Auth: fixtureAuth{}, Base: "https://relay.example.invalid", Connection: approval}.Handler()
	req := func(method, token string, code int, state string) {
		r := httptest.NewRequest(method, "/api/v1/projects/examplemcp/connection", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("got %d want %d", w.Code, code)
		}
		if strings.Contains(w.Body.String(), bridge) {
			t.Fatal("credential leaked")
		}
		if code == 200 {
			var st ConnectionStatus
			if json.Unmarshal(w.Body.Bytes(), &st) != nil || st.State != state {
				t.Fatal(w.Body.String())
			}
		}
	}
	req("GET", "bad", 401, "")
	req("POST", "other-token", 404, "")
	req("GET", "alice-token", 200, "private_tls_verified")
	if calls.Load() != 0 {
		t.Fatal("status called MCP")
	}
	req("POST", "alice-token", 200, "private_mcp_verified")
	if calls.Load() != 1 {
		t.Fatal("initialize not called")
	}
	s.items["alice-sub"][0].Revision = revB
	req("POST", "alice-token", 200, "binding_mismatch")
	if calls.Load() != 1 {
		t.Fatal("stale binding reached MCP")
	}
	s.items["alice-sub"][0].Revision = revA
	approval.Route.AdapterCertSHA256 = strings.Repeat("0", 64)
	req("GET", "alice-token", 200, "offline")
	req("POST", "alice-token", 200, "offline")
	if calls.Load() != 1 {
		t.Fatal("wrong pin reached MCP")
	}
}

func TestReadInitializeSSE(t *testing.T) {
	b, e := readInitializeResponse(strings.NewReader(": keepalive\n\ndata: {\"id\":1}\n\n"), "text/event-stream; charset=utf-8")
	if e != nil || string(b) != "{\"id\":1}" {
		t.Fatal("SSE event not parsed", e)
	}
	if _, e = readInitializeResponse(strings.NewReader("data: incomplete"), "text/event-stream"); e == nil {
		t.Fatal("incomplete event accepted")
	}
}
