package management

import (
	"context"
	"github.com/MellowYAK/YakRelay/internal/reverse"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDynamicOwnerTunnel(t *testing.T) {
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture-native" {
			w.WriteHeader(401)
			return
		}
		if r.Method != "POST" || r.URL.Path != "/rpc" {
			t.Error("wrong origin request")
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18","serverInfo":{"name":"independent service"}}}`)
	}))
	defer local.Close()
	p := Project{Name: "Demo", Slug: "demo", LocalURL: local.URL + "/rpc", Revision: revA}
	hub := reverse.New()
	s := httptest.NewTLSServer(API{Store: &fixtureStore{map[string][]Project{"alice-sub": {p}}}, Auth: fixtureAuth{}, Base: "https://relay.example.invalid", Dynamic: hub}.Handler())
	defer s.Close()
	request := func(method, path, token string) (int, string) {
		r, _ := http.NewRequest(method, s.URL+path, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("X-YakRelay-Revision", revA)
		resp, e := s.Client().Do(r)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	if code, _ := request("GET", "/api/v1/projects/demo/tunnel", "other-token"); code != 409 {
		t.Fatal(code)
	}
	if code, b := request("GET", "/api/v1/projects", "alice-token"); code != 200 || !strings.Contains(b, "dynamic_ready") {
		t.Fatal(code, b)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- reverse.Run(ctx, s.URL, "/api/v1/projects/demo/tunnel", revA, p.LocalURL, "fixture-native", s.Client(), func(context.Context) (string, error) { return "alice-token", nil }, func(string, string) {})
	}()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("tunnel not closed")
		}
	}()
	deadline := time.Now().Add(4 * time.Second)
	for !hub.Connected(reverseKey("alice-sub", "demo"), revA) {
		if time.Now().After(deadline) {
			t.Fatal("owner tunnel failed")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if code, b := request("POST", "/api/v1/projects/demo/connection", "alice-token"); code != 200 || !strings.Contains(b, "private_mcp_verified") {
		t.Fatal(code, b)
	}
	if code, _ := request("POST", "/api/v1/projects/demo/connection", "other-token"); code != 404 {
		t.Fatal(code)
	}
}
