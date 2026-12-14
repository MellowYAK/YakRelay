package desktop

import (
	"github.com/MellowYAK/YakRelay/internal/traffic"
	"net/http/httptest"
	"strings"
	"testing"
 "time"
)

func TestLocalTrafficIsolation(t *testing.T) {
	s := New()
	s.user.Slug = "account"
	s.access = "DO_NOT_EXPOSE"
 s.expires=time.Now().Add(time.Hour)
	m := &traffic.Monitor{}
	r := m.Begin("POST", []byte(`{"method":"tools/call","params":{"secret":"DO_NOT_EXPOSE"}}`))
	r.End()
	s.transports.workers[s.transportKey("mine")] = &managedRun{monitor: m}
	s.transports.workers[s.base+"|other|private"] = &managedRun{monitor: m}
	for _, tc := range []struct {
		path, origin string
		code         int
	}{{s.Path() + "traffic", "", 200}, {"/traffic", "", 404}, {s.Path() + "traffic", "https://foreign.invalid", 403}} {
		req := httptest.NewRequest("GET", "http://"+Address+tc.path, nil)
		req.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		if w.Code != tc.code {
			t.Fatalf("status %d expected %d", w.Code, tc.code)
		}
		if tc.code == 200 && (!strings.Contains(w.Body.String(), "mine") || strings.Contains(w.Body.String(), "private") || strings.Contains(w.Body.String(), "DO_NOT_EXPOSE") || w.Header().Get("Cache-Control") != "no-store") {
			t.Fatal("scope or privacy failure")
		}
	}
	s.access = ""
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "http://"+Address+s.Path()+"traffic", nil))
	if w.Code != 401 {
		t.Fatal("signed-out access accepted")
	}
}
