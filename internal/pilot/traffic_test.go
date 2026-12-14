package pilot

import (
	"github.com/MellowYAK/YakRelay/internal/traffic"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestManagedAdapterTraffic(t *testing.T) {
	native := "synthetic-native-key-for-fixture-01234567890"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+native {
			t.Error("native credential lost")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: private-response\n\n")
		w.(http.Flusher).Flush()
	}))
	defer upstream.Close()
	m := &traffic.Monitor{}
	h, err := ManagedAdapterObserved(upstream.URL+"/mcp", digest(fixtureToken), native, m)
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"invalid", fixtureToken} {
		body := `{"method":"tools/call","params":{"private":"sensitive"}}`
		q := httptest.NewRequest("POST", "/mcp", strings.NewReader(body))
		q.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, q)
		if token == "invalid" {
			if w.Code != 403 || m.Snapshot().Requests != 0 {
				t.Fatal("unauthorized traffic counted as forwarded")
			}
			continue
		}
		s := m.Snapshot()
		if w.Code != 200 || s.Active != 0 || s.Requests != 1 || s.Received != uint64(len(body)) || s.Sent != uint64(w.Body.Len()) || s.Recent[0].Operation != "tools/call" || s.Recent[0].Status != 200 {
			t.Fatalf("bad observed response: %+v", s)
		}
	}
}
