package management

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestUsageCallNamesOnly(t *testing.T) {
	for _, tc := range []struct{ body, method, tool string }{
		{``, "none", "none"},
		{`{"method":"tools/call","params":{"name":"read_file","arguments":{"path":"secret-path"}}}`, "tools/call", "read_file"},
		{`{"method":"tools/list"}`, "tools/list", "none"},
		{`[{"method":"tools/call"}]`, "batch", "none"},
		{`{"method":"tools/call","params":{"name":"x status=200\nforged"}}`, "tools/call", "other"},
		{`{"method":"tools/call","params":{"name":7}}`, "tools/call", "other"},
		{`{"method":"tools/call"}`, "tools/call", "other"},
		{`{"method":"a b"}`, "other", "none"},
		{`{"method":"` + strings.Repeat("a", 97) + `"}`, "other", "none"},
		{`{broken`, "other", "none"},
	} {
		if m, n := usageCall([]byte(tc.body)); m != tc.method || n != tc.tool {
			t.Errorf("%s: got %s %s", tc.body, m, n)
		}
	}
}

func TestUsageLineKeepsTrafficAndLeaksNothing(t *testing.T) {
	var out bytes.Buffer
	log.SetOutput(&out)
	defer log.SetOutput(os.Stderr)
	body := `{"method":"tools/call","params":{"name":"read_file","arguments":{"path":"secret-argument"}}}`
	r := httptest.NewRequest("POST", "https://relay.invalid/alice/demo/mcp", strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer secret-token")
	rec := httptest.NewRecorder()
	w, r, done := recordUsage(rec, r, OAuthGrant{Subject: "secret-subject", User: "alice", Project: "demo", Client: claudeClientID})
	got, _ := io.ReadAll(r.Body)
	w.WriteHeader(202)
	io.WriteString(w, "secret-result")
	if http.NewResponseController(w).Flush() != nil || !rec.Flushed {
		t.Fatal("streaming must keep working")
	}
	done()
	if string(got) != body || rec.Code != 202 || rec.Body.String() != "secret-result" {
		t.Fatal("traffic changed")
	}
	line := out.String()
	if !strings.Contains(line, "event=mcp_usage account=alice project=demo client=yakrelay-claude-mcp http=POST rpc=tools/call tool=read_file bytes_in=92 bytes_out=13 status=202 duration_ms=") || strings.Contains(line, "secret") || strings.Count(line, "\n") != 1 {
		t.Fatal(line)
	}
}
