package mcpedge

import (
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/MellowYAK/YakRelay/internal/management"
	"github.com/MellowYAK/YakRelay/internal/pilot"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const bridge = "synthetic-bridge-token-12345678901234567890"
const native = "synthetic-native-token-12345678901234567890"

type auth struct{}

func (auth) Subject(_ context.Context, t string) (string, error) {
	if t == "owner-oauth" {
		return "owner", nil
	}
	if t == "other-oauth" {
		return "other", nil
	}
	return "", fmt.Errorf("invalid")
}

type store struct {
	origin   string
	mismatch bool
	revision string
}

func (s *store) User(_ context.Context, id string) (management.User, error) {
	if id == "owner" {
		return management.User{Slug: "alice", Name: "ALICE"}, nil
	}
	return management.User{Slug: "other", Name: "OTHER"}, nil
}
func (s *store) List(_ context.Context, id string) ([]management.Project, error) {
	if id != "owner" || s.mismatch {
		return nil, nil
	}
	return []management.Project{{Slug: "examplemcp", Name: "ExampleMCP", LocalURL: s.origin, Revision: s.revision}}, nil
}
func (s *store) Add(context.Context, string, management.Project) (management.Project, error) {
	panic("not used")
}
func hash(t string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(t))) }
func TestOAuthGateway(t *testing.T) {
	var called atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called.Add(1)
		if r.Header.Get("Authorization") != "Bearer "+native || r.Header.Get("Cookie") != "" || r.Header.Get("X-Fake") != "" || r.URL.Path != "/mcp" || r.Header.Get("Mcp-Protocol-Version") != "2025-06-18" {
			t.Error("unexpected upstream credentials/headers")
			http.Error(w, "invalid", 400)
			return
		}
		w.Header().Set("Mcp-Session-Id", "fixture")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"result":{}}`)
	}))
	defer origin.Close()
	raw := origin.URL + "/mcp"
	adapter, e := pilot.ManagedAdapter(raw, hash(bridge), native)
	if e != nil {
		t.Fatal(e)
	}
	var ln net.Listener
	var port int
	for port = 20100; port < 20200; port++ {
		ln, e = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if e == nil {
			break
		}
	}
	if ln == nil {
		t.Fatal("no test port")
	}
	tls := httptest.NewUnstartedServer(adapter)
	tls.Listener.Close()
	tls.Listener = ln
	tls.StartTLS()
	defer tls.Close()
	r := pilot.Route{User: "alice", Project: "examplemcp", Device: "desktop", Origin: raw, RelayPort: port, TokenSHA256: hash(bridge), AdapterCertSHA256: fmt.Sprintf("%x", sha256.Sum256(tls.Certificate().Raw))}
	reg := pilot.Registry{Schema: 1, Users: []pilot.User{{ID: "alice", Name: "ALICE"}}, Routes: []pilot.Route{r}}
	s := &store{origin: raw, revision: strings.Repeat("a", 32)}
	cfg := Config{Base: "https://relay.example.invalid", Issuer: "https://relay.example.invalid/auth/realms/yakrelay", Registry: reg, BridgeToken: bridge, ApprovedRevision: s.revision, Store: s, Auth: auth{}}
	h, e := New(cfg)
	if e != nil {
		t.Fatal(e)
	}
	request := func(method, path, token string, code int) *httptest.ResponseRecorder {
		q := httptest.NewRequest(method, path, strings.NewReader("{}"))
		if token != "" {
			q.Header.Set("Authorization", "Bearer "+token)
		}
		q.Header.Set("Cookie", "must-not-forward")
		q.Header.Set("X-Fake", "must-not-forward")
		q.Header.Set("Mcp-Protocol-Version", "2025-06-18")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, q)
		if w.Code != code {
			t.Fatalf("%s %d want %d", path, w.Code, code)
		}
		return w
	}
	m := request("GET", "/.well-known/oauth-protected-resource"+r.Path(), "", 200)
	if !strings.Contains(m.Body.String(), cfg.Base+r.Path()) || strings.Contains(m.Body.String(), native) {
		t.Fatal("metadata")
	}
	rootMetadata := request("GET", "/.well-known/oauth-protected-resource", "", 200)
	if rootMetadata.Body.String() != m.Body.String() {
		t.Fatal("single-resource metadata mismatch")
	}
	w := request("POST", r.Path(), "", 401)
	if !strings.Contains(w.Header().Get("WWW-Authenticate"), cfg.Base+"/.well-known/oauth-protected-resource"+r.Path()) {
		t.Fatal("missing discovery challenge")
	}
	request("POST", r.Path(), bridge, 401)
	request("POST", r.Path(), "other-oauth", 403)
	request("POST", "/other/examplemcp/mcp", "owner-oauth", 404)
	s.mismatch = true
	request("POST", r.Path(), "owner-oauth", 403)
	s.mismatch = false
	w = request("POST", r.Path(), "owner-oauth", 200)
	if w.Header().Get("Mcp-Session-Id") != "fixture" || called.Load() != 1 {
		t.Fatal("session or isolation failed")
	}
	s.revision = strings.Repeat("b", 32)
	request("POST", r.Path(), "owner-oauth", 403)
	if called.Load() != 1 {
		t.Fatal("stale approval reached origin")
	}
	cfg.BridgeToken = native
	if _, e = New(cfg); e == nil {
		t.Fatal("wrong bridge accepted")
	}
}
