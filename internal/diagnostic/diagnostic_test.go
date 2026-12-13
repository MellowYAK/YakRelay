package diagnostic

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestTraceRecordsOutcomeWithoutSecrets(t *testing.T) {
	r := httptest.NewRequest("POST", "https://relay.invalid/private-session?code=secret-code", strings.NewReader("secret-body"))
	r.Header.Set("Authorization", "Bearer secret-token")
	r.Header.Set("Cookie", "secret-cookie")
	var lines []string
	w, done := Trace(httptest.NewRecorder(), r, "public_oauth", "consent", func(s string) { lines = append(lines, s) }, false)
	w.WriteHeader(http.StatusForbidden)
	done()
	all := strings.Join(lines, " ")
	if len(lines) != 2 || !strings.Contains(all, "event=start") || !strings.Contains(all, "status=403") || !strings.Contains(all, "duration_ms=") {
		t.Fatal("missing request diagnostics")
	}
	for _, secret := range []string{"secret-code", "secret-body", "secret-token", "secret-cookie", "private-session"} {
		if strings.Contains(all, secret) {
			t.Fatal("secret leaked")
		}
	}
}
func TestQuietPollStillRecordsFailure(t *testing.T) {
	var lines []string
	emit := func(s string) { lines = append(lines, s) }
	r := httptest.NewRequest("GET", "http://relay.invalid/status", nil)
	w, done := Trace(httptest.NewRecorder(), r, "desktop", "status", emit, true)
	w.WriteHeader(200)
	done()
	if len(lines) != 0 {
		t.Fatal("successful polling should not flood logs")
	}
	w, done = Trace(httptest.NewRecorder(), r, "desktop", "status", emit, true)
	w.WriteHeader(503)
	done()
	if len(lines) != 1 || !strings.Contains(lines[0], "status=503") {
		t.Fatal("failed poll missing")
	}
}
func TestLocalLogRotation(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	Local("component=test event=first")
	path := LocalPath()
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), "event=first") {
		t.Fatal("local log unavailable")
	}
	if err = os.Truncate(path, maxLocalLog); err != nil {
		t.Fatal(err)
	}
	Local("component=test event=second")
	b, err = os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), "event=second") {
		t.Fatal("new log unavailable")
	}
	if st, err := os.Stat(path + ".1"); err != nil || st.Size() != maxLocalLog {
		t.Fatal("backup unavailable")
	}
}
