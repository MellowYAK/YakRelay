package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/MellowYAK/YakRelay/internal/management"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestDashboardConnectionControls(t *testing.T) {
	const rev = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	base := "https://relay.example.invalid"
	root := t.TempDir()
	t.Setenv("LOCALAPPDATA", root)
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	p := management.Project{Name: "ExampleMCP", Slug: "examplemcp", Revision: rev, LocalURL: "http://" + listener.Addr().String() + "/mcp", PublicURL: base + "/alice/examplemcp/mcp", Connection: &management.ConnectionStatus{State: "offline", Approved: true, RelayPort: 20002, Pin: strings.Repeat("a", 64), SSHAccount: "yakrelay-device-desktop"}}
	p.Connection.Revision = rev
	p.Connection.LocalURL = p.LocalURL
	p.Connection.BridgeDigest = strings.Repeat("b", 64)
	dir := filepath.Join(root, "YakRelayClient", "connections", "relay.example.invalid", "alice", "examplemcp")
	if e = os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(transportConfig{Base: base, Account: "alice", Project: p.Slug, Revision: rev, LocalURL: p.LocalURL, AdapterPort: 18012})
	if e = os.WriteFile(filepath.Join(dir, "connection.json"), b, 0600); e != nil {
		t.Fatal(e)
	}
	s := New()
	s.base = base
	s.user = management.User{Name: "ALICE", Slug: "alice"}
	s.access = "fixture-access"
	s.expires = time.Now().Add(time.Minute)
	started := make(chan struct{}, 4)
	s.transports.runner = func(ctx context.Context, _ transportConfig, log func(string, string)) error {
		log("ssh_running", "Fixture owned process started")
		started <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	}
	s.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var v any
		status := 200
		switch r.URL.Path {
		case "/api/v1/projects":
			v = []management.Project{p}
		case "/api/v1/projects/examplemcp/connection":
			v = *p.Connection
			if r.Method == "POST" {
				x := *p.Connection
				x.State = "private_mcp_verified"
				v = x
			}
		case "/alice/examplemcp/mcp":
			if r.Header.Get("Authorization") != "" {
				t.Error("management token leaked to public MCP")
			}
			status = 503
		default:
			t.Error("unexpected request " + r.URL.Path)
			status = 404
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Header.Get("Authorization") != "Bearer fixture-access" {
			t.Error("missing bearer")
		}
		b, _ := json.Marshal(v)
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(string(b)))}, nil
	})}
	defer s.transports.stopAll()
	h := s.Handler()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://"+Address+s.Path(), nil))
	for _, v := range []string{"Connect", "Disconnect", "Reconnect", "Test connection", "Copy URL", "View logs", "Approved · private tunnel offline"} {
		if !strings.Contains(w.Body.String(), v) {
			t.Fatal("missing control", v)
		}
	}
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "script-src 'nonce-") {
		t.Fatal("copy script policy")
	}
	post := func(action, origin string) *httptest.ResponseRecorder {
		f := url.Values{"slug": {"examplemcp"}, "revision": {p.Revision}, "expected_url": {p.LocalURL}, "auto": {"yes"}}
		r := httptest.NewRequest("POST", "http://"+Address+s.Path()+action, strings.NewReader(f.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	wait := func() {
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			t.Fatal("worker not started")
		}
	}
	if w = post("connect", "https://foreign.invalid"); w.Code != 403 {
		t.Fatal("foreign origin accepted")
	}
	w = post("connect", "http://"+Address)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	wait()
	if !s.transports.view(s.transportKey(p.Slug)).Active {
		t.Fatal("connect did not start worker")
	}
	w = post("reconnect", "http://"+Address)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	wait()
	w = post("test", "http://"+Address)
	if !strings.Contains(w.Body.String(), "Private MCP initialize: passed") || !strings.Contains(w.Body.String(), "Public MCP HTTP 503") {
		t.Fatal("test did not show evidence")
	}
	w = post("disconnect", "http://"+Address)
	if w.Code != 200 || s.transports.view(s.transportKey(p.Slug)).Active {
		t.Fatal("disconnect failed")
	}
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer origin.Close()
	p.LocalURL = origin.URL + "/mcp"
 if err:=s.approveLocalBinding(p,p.LocalURL);err==nil{t.Fatal("same revision endpoint drift accepted")}
 p.Revision=strings.Repeat("b",32)
 p.Connection.Revision=p.Revision
	p.Connection.Transport = "https"
	p.Connection.State = "dynamic_ready"
	p.Connection.LocalURL = p.LocalURL
	key := s.transportKey(p.Slug) + "|" + p.Revision
	for _, action := range []string{"connect", "reconnect"} {
		w = post(action, "http://"+Address)
		if s.nativeState(key) != "key_required" || !strings.Contains(w.Body.String(), "HTTP 403") || s.transports.view(s.transportKey(p.Slug)).Active {
			t.Fatal("access denial not reported correctly", action)
		}
	}
	s.nativePlans[key] = nativePlan{Register: "https://example.invalid/register"}
	w = post("disconnect", "http://"+Address)
	if s.nativeState(key) != "" || s.nativePlans[key].Register != "" || s.tests[key] != "" || strings.Contains(w.Body.String(), "HTTP 403") {
		t.Fatal("stale access prompt after disconnect")
	}
	p.Connection.Approved = false
	p.Connection.State = "binding_mismatch"
	w = post("connect", "http://"+Address)
	if !strings.Contains(w.Body.String(), "No connection started") && !strings.Contains(w.Body.String(), "no connection started") {
		t.Fatal("mismatch not shown")
	}
	if s.transports.view(s.transportKey(p.Slug)).Active {
		t.Fatal("mismatch started worker")
	}
}
func TestSupervisorReconnectAndStop(t *testing.T) {
	sup := newSupervisor()
	sup.retryDelay = 5 * time.Millisecond
	calls := make(chan int, 4)
	n := 0
	sup.runner = func(ctx context.Context, _ transportConfig, _ func(string, string)) error {
		n++
		calls <- n
		if n == 1 {
			return fmt.Errorf("synthetic lost connection")
		}
		<-ctx.Done()
		return ctx.Err()
	}
	if e := sup.start("fixture", transportConfig{}, true, func(context.Context) (bool, error) { return true, nil }); e != nil {
		t.Fatal(e)
	}
	for i := 1; i <= 2; i++ {
		select {
		case x := <-calls:
			if x != i {
				t.Fatal(x)
			}
		case <-time.After(time.Second):
			t.Fatal("retry missing")
		}
	}
	if !sup.stop("fixture") || sup.view("fixture").Active {
		t.Fatal("owned worker did not stop")
	}
	if e := sup.start("denied", transportConfig{}, true, func(context.Context) (bool, error) { return false, nil }); e != nil {
		t.Fatal(e)
	}
	time.Sleep(30 * time.Millisecond)
	if sup.view("denied").Active || sup.view("denied").State != "approval_required" {
		t.Fatal("denied worker not stopped")
	}
}
