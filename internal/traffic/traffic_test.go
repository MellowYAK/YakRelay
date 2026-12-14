package traffic

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPrivacyAndCounters(t *testing.T) {
	m := &Monitor{}
	r := m.Begin("POST", []byte(`{"method":"tools/call","params":{"name":"SECRET_TOOL","arguments":{"token":"SECRET_TOKEN"}},"id":"PRIVATE_ID"}`))
	if m.Snapshot().Active != 1 {
		t.Fatal("not active")
	}
	w := &Writer{ResponseWriter: httptest.NewRecorder(), Request: r}
	w.WriteHeader(201)
	_, _ = w.Write([]byte("SECRET_RESPONSE"))
	r.End()
	r.End()
	s := m.Snapshot()
	if s.Active != 0 || s.Requests != 1 || s.Sent != 15 || s.Recent[0].Status != 201 || s.Recent[0].Operation != "tools/call" {
		t.Fatalf("bad counters %+v", s)
	}
	r = m.Begin("POST", []byte(`{"method":"SECRET_UNKNOWN"}`))
	r.End()
	b, _ := json.Marshal(m.Snapshot())
	if strings.Contains(string(b), "SECRET") || strings.Contains(string(b), "PRIVATE") {
		t.Fatal("payload leaked")
	}
	for i := 0; i < 30; i++ {
		r = m.Begin("GET", nil)
		r.End()
	}
	if len(m.Snapshot().Recent) != 20 {
		t.Fatal("history unbounded")
	}
}
