package desktop

import (
	"github.com/MellowYAK/YakRelay/internal/buildinfo"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAbout(t *testing.T) {
	s := New()
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "http://"+Address+s.Path()+"about", nil))
	for _, want := range []string{"About YakRelay", buildinfo.Version, "Installed at:", "release history", "0.1.0-dev.1"} {
		if w.Code != 200 || !strings.Contains(w.Body.String(), want) {
			t.Fatal("missing", want)
		}
	}
	w = httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "http://"+Address+"/about", nil))
	if w.Code != 404 {
		t.Fatal("unguarded about")
	}
	dir := t.TempDir()
	if !strings.Contains(installedAt(dir), "Not recorded") {
		t.Fatal("fabricated timestamp")
	}
	if e := os.WriteFile(filepath.Join(dir, "installed-at.txt"), []byte("2026-12-12T12:00:00Z"), 0600); e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(installedAt(dir), "2026-12-") {
		t.Fatal("invalid timestamp")
	}
}
