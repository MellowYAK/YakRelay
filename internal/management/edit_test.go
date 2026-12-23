package management

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

const revA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
const revB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

type editableFixture struct{ fixtureStore }

func (s *editableFixture) Edit(_ context.Context, sub, old, rev string, p Project) (Project, error) {
	list := s.items[sub]
	for i, x := range list {
		if x.Slug != old {
			continue
		}
		if x.Revision != rev {
			return Project{}, ErrConflict
		}
		for j, y := range list {
			if j != i && y.Slug == p.Slug {
				return Project{}, ErrConflict
			}
		}
		p.Revision = x.Revision
		if x.Slug != p.Slug || x.LocalURL != p.LocalURL {
			p.Revision = revB
		}
		list[i] = p
		return p, nil
	}
	return Project{}, ErrMissing
}
func (s *editableFixture) Delete(_ context.Context, sub, slug, rev string) error {
	for i, x := range s.items[sub] {
		if x.Slug == slug {
			if x.Revision != rev {
				return ErrConflict
			}
			s.items[sub] = append(s.items[sub][:i], s.items[sub][i+1:]...)
			return nil
		}
	}
	return ErrMissing
}
func TestProjectEdits(t *testing.T) {
	old := Project{Name: "ExampleMCP", Slug: "examplemcp", LocalURL: "http://127.0.0.1:8766/mcp", Revision: revA}
	s := &editableFixture{fixtureStore{map[string][]Project{"alice-sub": {old, {Name: "Existing", Slug: "existing", LocalURL: old.LocalURL, Revision: revA}}}}}
	h := API{Store: s, Auth: fixtureAuth{}, Base: "https://relay.example.invalid"}.Handler()
	call := func(method, slug, token string, body any, want int) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "/api/v1/projects/"+slug, strings.NewReader(string(b)))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, slug, w.Code, want, w.Body.String())
		}
		return w
	}
	in := EditInput{Name: "ExampleMCP read", Slug: old.Slug, LocalURL: old.LocalURL, Revision: revA}
	call("PUT", "examplemcp", "bad-token", in, 401)
	call("PUT", "examplemcp", "other-token", in, 404)
	call("DELETE", "examplemcp", "other-token", map[string]string{"revision": revA}, 404)
	w := call("PUT", "examplemcp", "alice-token", in, 200)
	var p Project
	if json.Unmarshal(w.Body.Bytes(), &p) != nil || p.Name != in.Name || p.PublicURL != "https://relay.example.invalid/alice/examplemcp/mcp" || p.Revision != revA {
		t.Fatal(w.Body.String())
	}
	in.Slug = "existing"
	call("PUT", "examplemcp", "alice-token", in, 409)
	in.Slug = "examplemcp"
	in.LocalURL = "http://192.168.1.1:8767/mcp"
	call("PUT", "examplemcp", "alice-token", in, 400)
	in.LocalURL = "http://127.0.0.1:8767/mcp"
	in.Slug = "examplemcp-read"
	w = call("PUT", "examplemcp", "alice-token", in, 200)
	if json.Unmarshal(w.Body.Bytes(), &p) != nil || p.PublicURL != "https://relay.example.invalid/alice/examplemcp-read/mcp" || p.Revision != revB || p.LocalURL != in.LocalURL {
		t.Fatal(w.Body.String())
	}
	call("DELETE", "examplemcp-read", "alice-token", map[string]string{"revision": revA}, 409)
	call("DELETE", "examplemcp-read", "alice-token", map[string]string{"revision": revB}, 200)
	call("DELETE", "examplemcp-read", "alice-token", map[string]string{"revision": revB}, 404)
	if len(s.items["alice-sub"]) != 1 || s.items["alice-sub"][0].Slug != "existing" {
		t.Fatal("unexpected deletion")
	}
}
