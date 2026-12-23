package desktop

import (
	"encoding/json"
	"github.com/MellowYAK/YakRelay/internal/management"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestProjectManagementForms(t *testing.T) {
	const revision = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	p := management.Project{Name: "ExampleMCP", Slug: "examplemcp", LocalURL: "http://127.0.0.1:8766/mcp", PublicURL: "https://relay.example.invalid/alice/examplemcp/mcp", Revision: revision, State: "pending_transport"}
	edits, deletes := 0, 0
	remote := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture-access" {
			t.Error("missing authenticated API request")
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/projects":
			json.NewEncoder(w).Encode([]management.Project{p})
		case "PUT /api/v1/projects/examplemcp":
			var v management.EditInput
			if json.NewDecoder(r.Body).Decode(&v) != nil || v.Revision != revision || v.Slug != "examplemcp-read" || v.LocalURL != "http://127.0.0.1:8767/mcp" {
				t.Error("invalid edit payload")
				w.WriteHeader(400)
				return
			}
			edits++
			json.NewEncoder(w).Encode(p)
		case "DELETE /api/v1/projects/examplemcp":
			var v map[string]string
			if json.NewDecoder(r.Body).Decode(&v) != nil || v["revision"] != revision {
				t.Error("invalid delete payload")
				w.WriteHeader(400)
				return
			}
			deletes++
			json.NewEncoder(w).Encode(map[string]bool{"deleted": true})
		default:
			w.WriteHeader(404)
		}
	}))
	defer remote.Close()
	s := New()
	s.base = remote.URL
	s.client = remote.Client()
	s.access = "fixture-access"
	s.expires = time.Now().Add(time.Minute)
	s.user = management.User{Name: "ALICE", Slug: "alice"}
	h := s.Handler()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://"+Address+s.Path(), nil))
	for _, v := range []string{"Edit application connection", "Remove application connection", "Public URL name", "Pending transport", "8766/mcp", revision} {
		if !strings.Contains(w.Body.String(), v) {
			t.Fatal("missing", v)
		}
	}
	post := func(path string, f url.Values, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://"+Address+s.Path()+path, strings.NewReader(f.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	edit := url.Values{"old_slug": {"examplemcp"}, "slug": {"examplemcp-read"}, "name": {"ExampleMCP read"}, "local_url": {"http://127.0.0.1:8767/mcp"}, "revision": {revision}}
	if w = post("edit", edit, "https://foreign.invalid"); w.Code != 403 || edits != 0 {
		t.Fatal("foreign origin")
	}
	if w = post("edit", edit, "http://"+Address); w.Code != 303 || edits != 1 {
		t.Fatal("edit failed", w.Code)
	}
	del := url.Values{"slug": {"examplemcp"}, "revision": {revision}, "confirm": {"wrong"}}
	if w = post("delete", del, "http://"+Address); w.Code != 200 || deletes != 0 || !strings.Contains(w.Body.String(), "Deletion not confirmed") {
		t.Fatal("confirmation failed")
	}
	del.Set("confirm", "examplemcp")
	if w = post("delete", del, "http://"+Address); w.Code != 303 || deletes != 1 {
		t.Fatal("delete failed", w.Code)
	}
}
