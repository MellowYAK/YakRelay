package main

import (
	"bytes"
	"github.com/MellowYAK/YakRelay/internal/buildinfo"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVersion(t *testing.T) {
	var a, b bytes.Buffer
	if run([]string{"version"}, &a, &b) != 0 || strings.TrimSpace(a.String()) != buildinfo.Version {
		t.Fatal(a.String())
	}
}
func TestListen(t *testing.T) {
	for _, s := range []string{"0.0.0.0:8000", "[::]:8000", "localhost:8000", "127.0.0.1:0", "127.0.0.1:65536", "192.168.1.1:80"} {
		if _, e := localListen(s); e == nil {
			t.Fatalf("accepted %s", s)
		}
	}
	for _, s := range []string{"127.0.0.1:8000", "[::1]:8000"} {
		if _, e := localListen(s); e != nil {
			t.Fatal(e)
		}
	}
}
func TestHealth(t *testing.T) {
	for _, c := range []struct {
		path string
		code int
	}{{"/healthz", 200}, {"/readyz", 503}, {"/mcp", 404}} {
		w := httptest.NewRecorder()
		handler().ServeHTTP(w, httptest.NewRequest("GET", c.path, nil))
		if w.Code != c.code {
			t.Fatalf("%s: %d", c.path, w.Code)
		}
		if c.code != 404 && !strings.Contains(w.Body.String(), `"relay_ready":false`) {
			t.Fatal(w.Body.String())
		}
	}
}

func TestStartAddress(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"start"}, defaultListen},
		{[]string{"start", "--headless"}, defaultListen},
		{[]string{"start", "--headless", "--listen", "127.0.0.1:9000"}, "127.0.0.1:9000"},
		{[]string{"serve-dev", "127.0.0.1:9001"}, "127.0.0.1:9001"},
	} {
		got, err := startAddress(tc.args)
		if err != nil || got != tc.want {
			t.Fatalf("%v: %s %v", tc.args, got, err)
		}
	}
	for _, args := range [][]string{{"start", "--web-ui"}, {"start", "--headless", "--web-ui"}, {"start", "--listen"}, {"start", "--headless", "--headless"}, {"start", "--other"}} {
		if _, err := startAddress(args); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}
