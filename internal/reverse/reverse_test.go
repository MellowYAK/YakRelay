package reverse

import (
	"context"
	"fmt"
	"github.com/MellowYAK/YakRelay/internal/traffic"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTwoIndependentHTTPSRoutes(t *testing.T) {
	hub := New()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/tunnel/") {
			key := strings.TrimPrefix(r.URL.Path, "/tunnel/")
			if r.Header.Get("Authorization") != "Bearer desktop-token" || r.Header.Get("X-YakRelay-Revision") != "rev" {
				http.Error(w, "denied", 401)
				return
			}
			hub.Attach(w, r, key, "rev", func(_ context.Context, token string) bool { return token == "desktop-token" })
			return
		}
		hub.Forward(w, r, strings.TrimPrefix(r.URL.Path, "/mcp/"), "rev")
	}))
	defer server.Close()
	// Each endpoint is an independent application, with unrelated paths.
	origin := func(path, credential, name string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != path || r.Header.Get("Authorization") != credential || r.Header.Get("Cookie") != "" {
				t.Error("origin target or credential boundary")
				http.Error(w, "denied", 403)
				return
			}
			if r.Method == "POST" {
				b, _ := io.ReadAll(r.Body)
				if string(b) != "request" {
					t.Error("body mismatch")
				}
			}
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Mcp-Session-Id", "fixture-"+name)
			fmt.Fprintf(w, "data: %s\n\n", name)
			w.(http.Flusher).Flush()
		}))
	}
	one := origin("/custom-one", "Bearer native-one", "one")
	defer one.Close()
	two := origin("/custom-two", "", "two")
	defer two.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var wg sync.WaitGroup
	monitors := map[string]*traffic.Monitor{"one": {}, "two": {}}
	start := func(key, local, native string) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = RunObserved(ctx, server.URL, "/tunnel/"+key, "rev", local, native, nil, server.Client(), func(context.Context) (string, error) { return "desktop-token", nil }, func(string, string) {}, monitors[key])
		}()
	}
	start("one", one.URL+"/custom-one", "native-one")
	start("two", two.URL+"/custom-two", "")
	defer func() { cancel(); wg.Wait() }()
	deadline := time.Now().Add(5 * time.Second)
	for !hub.Connected("one", "rev") || !hub.Connected("two", "rev") {
		if time.Now().After(deadline) {
			t.Fatal("both HTTPS tunnels did not connect")
		}
		time.Sleep(10 * time.Millisecond)
	}
	check := func(key string) {
		q, _ := http.NewRequest("POST", server.URL+"/mcp/"+key, strings.NewReader("request"))
		q.Header.Set("Authorization", "Bearer cloud-secret")
		q.Header.Set("Cookie", "private=secret")
		q.Header.Set("Accept", "text/event-stream")
		r, e := server.Client().Do(q)
		if e != nil {
			t.Error(e)
			return
		}
		defer r.Body.Close()
		b, e := io.ReadAll(r.Body)
		if e != nil || r.StatusCode != 200 || string(b) != "data: "+key+"\n\n" || r.Header.Get("Mcp-Session-Id") != "fixture-"+key {
			t.Error("incorrect route", key, r.StatusCode, string(b), e)
		}
	}
	var requests sync.WaitGroup
	for _, key := range []string{"one", "two"} {
		requests.Add(1)
		go func(k string) { defer requests.Done(); check(k) }(key)
	}
	requests.Wait()
	for key, m := range monitors {
		deadline := time.Now().Add(2 * time.Second)
		for {
			s := m.Snapshot()
			if s.Active == 0 && s.Requests == 1 {
				if s.Received != 7 || s.Sent != uint64(len("data: "+key+"\n\n")) || len(s.Recent) != 1 || s.Recent[0].Status != 200 {
					t.Fatalf("incorrect local traffic %s: %+v", key, s)
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("missing completed local traffic %s: %+v", key, s)
			}
			time.Sleep(time.Millisecond)
		}
	}
	hub.Revoke("one")
	deadline = time.Now().Add(3 * time.Second)
	for hub.Connected("one", "rev") {
		if time.Now().After(deadline) {
			t.Fatal("revocation failed")
		}
		time.Sleep(time.Millisecond)
	}
	if !hub.Connected("two", "rev") {
		t.Fatal("unrelated tunnel stopped")
	}
	r, e := server.Client().Get(server.URL + "/mcp/one")
	if e != nil {
		t.Fatal(e)
	}
	r.Body.Close()
	if r.StatusCode != 503 {
		t.Fatal(r.StatusCode)
	}
}
