// Package management implements an opt-in central management API. Authentication
// is delegated to the configured OIDC provider; the database owns project reservations.
package management

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/MellowYAK/YakRelay/internal/diagnostic"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/MellowYAK/YakRelay/internal/origin"
	"github.com/MellowYAK/YakRelay/internal/reverse"
)

var ErrMissing = errors.New("not found")
var ErrConflict = errors.New("conflict")
var slug = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,47}$")

type User struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}
type Project struct {
	Name       string            `json:"name"`
	Slug       string            `json:"slug"`
	LocalURL   string            `json:"local_url"`
	PublicURL  string            `json:"public_url"`
	Revision   string            `json:"revision"`
	Connection *ConnectionStatus `json:"connection,omitempty"`
	State      string            `json:"state"`
}
type Store interface {
	User(context.Context, string) (User, error)
	List(context.Context, string) ([]Project, error)
	Add(context.Context, string, Project) (Project, error)
}
type Authenticator interface {
	Subject(context.Context, string) (string, error)
}
type API struct {
	Store      Store
	Auth       Authenticator
	Base       string
	Connection *ConnectionApproval
	Dynamic    *reverse.Hub
	Public     *OAuthBroker
}

func ValidSlug(s string) bool { return slug.MatchString(s) }
func CanonicalBase(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == "" && u.RawPath == "" && u.Port() == "" && u.String() == raw
}
func (a API) Handler() http.Handler {
	m := http.NewServeMux()
	a.registerEdits(m)
	a.registerConnections(m)
	a.registerReverse(m)
	m.HandleFunc("GET /api/v1/me", a.withUser(func(w http.ResponseWriter, r *http.Request, u User, _ string) { send(w, 200, u) }))
	m.HandleFunc("GET /api/v1/projects", a.withUser(func(w http.ResponseWriter, r *http.Request, u User, sub string) {
		p, e := a.Store.List(r.Context(), sub)
		if e != nil {
			send(w, 503, map[string]string{"error": "storage unavailable"})
			return
		}
		if p == nil {
			p = []Project{}
		}
		for i := range p {
			a.decorate(u, &p[i])
			st := a.connectionStatus(r.Context(), u, sub, p[i], false)
			p[i].Connection = &st
		}
		send(w, 200, p)
	}))
	m.HandleFunc("POST /api/v1/projects", a.withUser(func(w http.ResponseWriter, r *http.Request, u User, sub string) {
		if r.Header.Get("Content-Type") != "application/json" {
			send(w, 415, map[string]string{"error": "JSON required"})
			return
		}
		var p Project
		var input struct {
			Name     string `json:"name"`
			LocalURL string `json:"local_url"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		d.DisallowUnknownFields()
		if d.Decode(&input) != nil {
			send(w, 400, map[string]string{"error": "invalid request"})
			return
		}
		var extra any
		if d.Decode(&extra) != io.EOF {
			send(w, 400, map[string]string{"error": "invalid request"})
			return
		}
		p.Name = strings.TrimSpace(input.Name)
		p.Slug = strings.ToLower(p.Name)
		o, e := origin.Parse(input.LocalURL)
		if e != nil || !strings.HasPrefix(o.URL, "http://") || !ValidSlug(p.Slug) {
			send(w, 400, map[string]string{"error": "invalid project name or loopback HTTP URL"})
			return
		}
		p.LocalURL = o.URL
		p, e = a.Store.Add(r.Context(), sub, p)
		if errors.Is(e, ErrConflict) {
			send(w, 409, map[string]string{"error": "project already reserved with different URL"})
			return
		}
		if e != nil {
			send(w, 503, map[string]string{"error": "storage unavailable"})
			return
		}
		a.decorate(u, &p)
		send(w, 201, p)
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if a.Public != nil && a.Public.Match(r.URL.Path) {
			a.Public.ServeHTTP(w, r)
			return
		}
		route := "unknown"
		switch r.URL.Path {
		case "/api/v1/me":
			route = "account"
		case "/api/v1/projects":
			route = "projects"
		default:
			if strings.HasPrefix(r.URL.Path, "/api/v1/projects/") {
				switch {
				case strings.HasSuffix(r.URL.Path, "/tunnel"):
					route = "tunnel"
				case strings.HasSuffix(r.URL.Path, "/connection"):
					route = "connection"
				default:
					route = "project"
				}
			}
		}
		w, finish := diagnostic.Trace(w, r, "management", route, diagnostic.Server, r.Method == "GET" && (route == "projects" || route == "connection"))
		defer finish()
		if r.URL.RawPath != "" || r.URL.RawQuery != "" || r.Header.Get("Origin") != "" || r.Header.Get("Cookie") != "" {
			send(w, 400, map[string]string{"error": "unsupported request"})
			return
		}
		m.ServeHTTP(w, r)
	})
}
func (a API) decorate(u User, p *Project) {
	p.PublicURL = a.Base + "/" + u.Slug + "/" + p.Slug + "/mcp"
	p.State = "pending_transport"
	st := a.Connection.match(u, *p)
	p.Connection = &st
}
// signIn records how the account check that ends a client sign-in went.
// Only a fixed result and a validated account name are written.
func signIn(r *http.Request, result, account string) {
	if r.URL.Path != "/api/v1/me" {
		return
	}
	line := "component=sign_in step=account result=" + result
	if ValidSlug(account) {
		line += " account=" + account
	}
	diagnostic.Server(line)
}
func (a API) withUser(fn func(http.ResponseWriter, *http.Request, User, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v := r.Header.Values("Authorization")
		if len(v) != 1 || !strings.HasPrefix(v[0], "Bearer ") || len(v[0]) < 8 || len(v[0]) > 16384 {
			signIn(r, "no_token", "")
			send(w, 401, map[string]string{"error": "authentication required"})
			return
		}
		sub, e := a.Auth.Subject(r.Context(), strings.TrimPrefix(v[0], "Bearer "))
		if e != nil || sub == "" {
			signIn(r, "token_rejected", "")
			send(w, 401, map[string]string{"error": "authentication failed"})
			return
		}
		u, e := a.Store.User(r.Context(), sub)
		if errors.Is(e, ErrMissing) {
			signIn(r, "account_not_provisioned", "")
			send(w, 403, map[string]string{"error": "account not provisioned"})
			return
		}
		if e != nil || !ValidSlug(u.Slug) {
			signIn(r, "account_unavailable", "")
			send(w, 503, map[string]string{"error": "account unavailable"})
			return
		}
		signIn(r, "ok", u.Slug)
		fn(w, r, u, sub)
	}
}
func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
