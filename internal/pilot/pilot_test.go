package pilot

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

const fixtureToken = "synthetic-token-only-12345678901234567890"

func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func fixture(port int) Route {
	return Route{User: "alice", Project: "examplemcp", Device: "desktop", Origin: "http://127.0.0.1:8766/mcp", RelayPort: port, TokenSHA256: digest(fixtureToken), AdapterCertSHA256: digest("test-cert-pin")}
}
func TestRegistry(t *testing.T) {
	p := filepath.Join(t.TempDir(), "pilot.json")
	if e := Init(p, "ALICE"); e != nil {
		t.Fatal(e)
	}
	if e := Init(p, "ALICE"); e == nil {
		t.Fatal("overwrote registry")
	}
	r := fixture(20001)
	if e := Add(p, r); e != nil {
		t.Fatal(e)
	}
	before, _ := os.ReadFile(p)
	if e := Add(p, r); e == nil {
		t.Fatal("duplicate accepted")
	}
	after, _ := os.ReadFile(p)
	if string(before) != string(after) {
		t.Fatal("changed registry after rejection")
	}
	r.Project = "other"
	r.RelayPort = 20002
	if e := Add(p, r); e == nil {
		t.Fatal("reused digest accepted")
	}
	r.TokenSHA256 = digest(fixtureToken + "2")
	r.AdapterCertSHA256 = digest("second-pin")
	if e := Add(p, r); e != nil {
		t.Fatal(e)
	}
	v, e := Load(p)
	if e != nil || len(v.Routes) != 2 {
		t.Fatal(v, e)
	}
	var out strings.Builder
	Print(v, &out)
	if strings.Contains(out.String(), r.TokenSHA256) {
		t.Fatal("digest leaked")
	}
}
func TestGateway(t *testing.T) {
	var calls atomic.Int32
	var expectedHost string
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Host != expectedHost || r.URL.Path != "/mcp" || r.Header.Get("Authorization") != "Bearer "+fixtureToken {
			http.Error(w, "bad upstream", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Mcp-Session-Id", "fixture")
		io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{}}`)
	}))
	defer origin.Close()
	expectedHost = strings.TrimPrefix(origin.URL, "http://")
	adapter, e := Adapter(origin.URL+"/mcp", digest(fixtureToken))
	if e != nil {
		t.Fatal(e)
	}
	var ln net.Listener
	var err error
	var port int
	for port = 20000; port < 20100; port++ {
		ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			break
		}
	}
	if ln == nil {
		t.Fatal("fixture port unavailable")
	}
	tlsServer := httptest.NewUnstartedServer(adapter)
	tlsServer.Listener.Close()
	tlsServer.Listener = ln
	tlsServer.StartTLS()
	defer tlsServer.Close()
	r := fixture(port)
	r.Origin = origin.URL + "/mcp"
	r.AdapterCertSHA256 = fmt.Sprintf("%x", sha256.Sum256(tlsServer.Certificate().Raw))
	reg := Registry{Schema: 1, Users: []User{{"alice", "ALICE"}}, Routes: []Route{r}}
	h, e := Handler(reg)
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		method, path, token, origin string
		code                        int
	}{
		{"POST", "/alice/examplemcp/mcp", fixtureToken, "", 200}, {"POST", "/alice/examplemcp/mcp", "wrong", "", 403}, {"POST", "/alice/other/mcp", fixtureToken, "", 404}, {"POST", "/alice/examplemcp/mcp?x=1", fixtureToken, "", 400}, {"POST", "/alice/examplemcp/mcp", fixtureToken, "https://foreign.invalid", 400}, {"PUT", "/alice/examplemcp/mcp", fixtureToken, "", 405}, {"POST", "/alice/examplemcp/%6dcp", fixtureToken, "", 404},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader("{}"))
		req.Header.Set("Authorization", "Bearer "+tc.token)
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.code {
			t.Fatalf("%s %s: %d want %d", tc.method, tc.path, w.Code, tc.code)
		}
		if tc.code == 200 && w.Header().Get("Mcp-Session-Id") != "fixture" {
			t.Fatal("lost session header")
		}
	}
	reg.Routes[0].AdapterCertSHA256 = digest("wrong-cert")
	bad, e := Handler(reg)
	if e != nil {
		t.Fatal(e)
	}
	req := httptest.NewRequest("POST", r.Path(), strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer "+fixtureToken)
	w := httptest.NewRecorder()
	bad.ServeHTTP(w, req)
	if w.Code != 502 || calls.Load() != 1 {
		t.Fatal("wrong pin reached origin", w.Code, calls.Load())
	}
}
