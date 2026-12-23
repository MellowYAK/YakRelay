package management

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fixtureAuth struct{}

func (fixtureAuth) Subject(_ context.Context, t string) (string, error) {
	if t == "alice-token" {
		return "alice-sub", nil
	}
	if t == "other-token" {
		return "other-sub", nil
	}
	if t == "unknown-token" {
		return "unknown-sub", nil
	}
	return "", errors.New("invalid")
}

type fixtureStore struct{ items map[string][]Project }

func (s *fixtureStore) User(_ context.Context, id string) (User, error) {
	switch id {
	case "alice-sub":
		return User{"alice", "ALICE"}, nil
	case "other-sub":
		return User{"other", "OTHER"}, nil
	}
	return User{}, ErrMissing
}
func (s *fixtureStore) List(_ context.Context, id string) ([]Project, error) {
	return append([]Project(nil), s.items[id]...), nil
}
func (s *fixtureStore) Add(_ context.Context, id string, p Project) (Project, error) {
	for _, old := range s.items[id] {
		if old.Slug == p.Slug {
			if old.LocalURL != p.LocalURL {
				return Project{}, ErrConflict
			}
			return old, nil
		}
	}
	s.items[id] = append(s.items[id], p)
	return p, nil
}
func TestManagementIsolation(t *testing.T) {
	s := &fixtureStore{map[string][]Project{}}
	h := API{Store: s, Auth: fixtureAuth{}, Base: "https://relay.example.invalid"}.Handler()
	req := func(method, path, token, body string, code int) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s %s: %d != %d: %s", method, path, w.Code, code, w.Body.String())
		}
		return w
	}
	req("GET", "/api/v1/me", "invalid", "", 401)
	req("GET", "/api/v1/me", "unknown-token", "", 403)
	req("POST", "/api/v1/projects", "alice-token", `{"name":"ExampleMCP","local_url":"http://127.0.0.1:8766/mcp"}`, 201)
	req("POST", "/api/v1/projects", "alice-token", `{"name":"ExampleMCP","local_url":"http://127.0.0.1:8766/mcp"}`, 201)
	req("POST", "/api/v1/projects", "alice-token", `{"name":"ExampleMCP","local_url":"http://127.0.0.1:9999/mcp"}`, 409)
	req("POST", "/api/v1/projects", "alice-token", `{"name":"bad","local_url":"http://192.168.1.1:8766/mcp"}`, 400)
	req("POST", "/api/v1/projects", "alice-token", `{"name":"bad","local_url":"http://127.0.0.1:8766/mcp","subject":"other-sub"}`, 400)
	w := req("GET", "/api/v1/projects", "other-token", "", 200)
	if strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatal("cross-user leak")
	}
	w = req("GET", "/api/v1/projects", "alice-token", "", 200)
	var p []Project
	if json.Unmarshal(w.Body.Bytes(), &p) != nil || len(p) != 1 || p[0].PublicURL != "https://relay.example.invalid/alice/examplemcp/mcp" || p[0].State != "pending_transport" {
		t.Fatal(w.Body.String())
	}
}
func TestOIDCIntrospection(t *testing.T) {
	var issuer string
	mode := "ok"
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "management" || p != "fixture-secret" || r.URL.Path != "/realms/yakrelay/protocol/openid-connect/token/introspect" || r.FormValue("token") != "fixture-token" {
			http.Error(w, "bad request", 400)
			return
		}
		v := map[string]any{"active": true, "iss": issuer, "sub": "fixture-sub", "azp": "desktop", "aud": []string{"management"}, "exp": time.Now().Add(time.Minute).Unix(), "typ": "Bearer", "scope": "openid yakrelay.mcp.read"}
		switch mode {
		case "inactive":
			v["active"] = false
		case "issuer":
			v["iss"] = "https://bad.invalid"
		case "aud":
			v["aud"] = "bad"
		case "azp":
			v["azp"] = "bad"
		case "exp":
			v["exp"] = time.Now().Add(-time.Minute).Unix()
		case "scope":
			v["scope"] = "openid"
		case "nbf":
			v["nbf"] = time.Now().Add(time.Minute).Unix()
		case "type":
			v["typ"] = "Refresh"
		}
		json.NewEncoder(w).Encode(v)
	}))
	defer s.Close()
	issuer = s.URL + "/realms/yakrelay"
	o := OIDC{Issuer: issuer, ClientID: "management", Secret: "fixture-secret", Audience: "management", AuthorizedParty: "desktop", RequiredScope: "yakrelay.mcp.read", Client: s.Client()}
	if sub, e := o.Subject(context.Background(), "fixture-token"); e != nil || sub != "fixture-sub" {
		t.Fatal(sub, e)
	}
	for _, v := range []string{"inactive", "issuer", "aud", "azp", "exp", "type", "scope", "nbf"} {
		mode = v
		if _, e := o.Subject(context.Background(), "fixture-token"); e == nil {
			t.Fatal("accepted", v)
		}
	}
}

func TestOIDCResourceURLClientUsesFormAuthentication(t *testing.T) {
	var issuer string
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.FormValue("client_id") != "https://relay.example/alice/examplemcp/mcp" || r.FormValue("client_secret") != "fixture-secret" {
			http.Error(w, "incorrect client authentication", 401)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"active": true, "iss": issuer, "sub": "owner", "azp": "chatgpt", "aud": "https://relay.example/alice/examplemcp/mcp", "exp": time.Now().Add(time.Minute).Unix(), "typ": "Bearer", "scope": "yakrelay.mcp.write"})
	}))
	defer s.Close()
	issuer = s.URL + "/realms/yakrelay"
	o := OIDC{Issuer: issuer, ClientID: "https://relay.example/alice/examplemcp/mcp", Secret: "fixture-secret", Audience: "https://relay.example/alice/examplemcp/mcp", AuthorizedParty: "chatgpt", RequiredScope: "yakrelay.mcp.write", Client: s.Client()}
	if sub, err := o.Subject(context.Background(), "fixture-token"); err != nil || sub != "owner" {
		t.Fatal(sub, err)
	}
}
