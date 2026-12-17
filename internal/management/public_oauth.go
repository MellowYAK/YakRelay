package management

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"github.com/MellowYAK/YakRelay/internal/diagnostic"
	"github.com/MellowYAK/YakRelay/internal/reverse"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

const OAuthScope = "yakrelay.mcp.access"
const oauthClientID = "yakrelay-public-mcp"
const chatGPTCallback = "https://chatgpt.com/connector_platform_oauth_redirect"
const claudeClientID = "yakrelay-claude-mcp"
const claudeCallback = "https://claude.ai/api/mcp/auth_callback"
const brokerClientID = "yakrelay-oauth-broker"

func registeredClient(id, redirect string) bool {
	return id == oauthClientID && redirect == chatGPTCallback || id == claudeClientID && redirect == claudeCallback
}
func clientForRedirect(redirect string) string {
	switch redirect {
	case chatGPTCallback:
		return oauthClientID
	case claudeCallback:
		return claudeClientID
	}
	return ""
}
func knownClient(id string) bool { return id == oauthClientID || id == claudeClientID }

type OAuthGrant struct{ Subject, User, Project, Revision, Client string }
type PublicStore interface {
	Store
	LookupPublic(context.Context, string, string) (string, Project, error)
	IssueOAuth(context.Context, OAuthGrant, string, string) error
	RotateOAuth(context.Context, string, OAuthGrant, string, string) error
	AccessOAuth(context.Context, string) (OAuthGrant, error)
	RevokeOAuth(context.Context, string, string) error
}
type brokerIdentity interface {
	Login(string, string) string
	Exchange(context.Context, string, string) (string, error)
}
type oauthFlow struct {
	Grant                               OAuthGrant
	State, Challenge, Verifier, Browser string
	Trace                               string
	Redirect                            string
	Until                               time.Time
}
type OAuthBroker struct {
	Base                    string
	Store                   PublicStore
	Hub                     *reverse.Hub
	Identity                brokerIdentity
	Modern                  func(http.ResponseWriter, *http.Request, http.Handler, string, string)
	mu                      sync.Mutex
	pending, consent, codes map[string]oauthFlow
}

func NewOAuthBroker(base string, s PublicStore, h *reverse.Hub, id brokerIdentity) *OAuthBroker {
	return &OAuthBroker{Base: base, Store: s, Hub: h, Identity: id, pending: map[string]oauthFlow{}, consent: map[string]oauthFlow{}, codes: map[string]oauthFlow{}}
}
func randomOAuth() string {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		panic("secure random unavailable")
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
func hashOAuth(s string) string {
	b := sha256.Sum256([]byte(s))
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func equalOAuth(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
func validVerifier(s string) bool {
	if len(s) < 43 || len(s) > 128 {
		return false
	}
	for _, c := range s {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.ContainsRune("-._~", c)) {
			return false
		}
	}
	return true
}
func validChallenge(s string) bool {
	v, e := base64.RawURLEncoding.DecodeString(s)
	return e == nil && len(v) == 32 && len(s) == 43
}
func (o *OAuthBroker) resource(u, p string) string { return o.Base + "/" + u + "/" + p + "/mcp" }
func (o *OAuthBroker) route(path string) (string, string, bool) {
	v := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(v) != 3 || v[2] != "mcp" || !ValidSlug(v[0]) || !ValidSlug(v[1]) || path != "/"+strings.Join(v, "/") {
		return "", "", false
	}
	return v[0], v[1], true
}
func (o *OAuthBroker) target(ctx context.Context, raw string) (OAuthGrant, bool) {
	if !strings.HasPrefix(raw, o.Base+"/") {
		return OAuthGrant{}, false
	}
	u, p, ok := o.route(strings.TrimPrefix(raw, o.Base))
	if !ok || raw != o.resource(u, p) {
		return OAuthGrant{}, false
	}
	sub, project, e := o.Store.LookupPublic(ctx, u, p)
	if e != nil || sub == "" || project.Slug != p || !ValidRevision(project.Revision) {
		return OAuthGrant{}, false
	}
	return OAuthGrant{Subject: sub, User: u, Project: p, Revision: project.Revision, Client: oauthClientID}, true
}
func (o *OAuthBroker) current(ctx context.Context, g OAuthGrant) bool {
	v, ok := o.target(ctx, o.resource(g.User, g.Project))
	v.Client = g.Client
	return ok && knownClient(g.Client) && v == g
}
func (o *OAuthBroker) online(g OAuthGrant) bool {
	return o.Hub.Connected(reverseKey(g.Subject, g.Project), g.Revision)
}
func (o *OAuthBroker) put(m map[string]oauthFlow, k string, f oauthFlow) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	now := time.Now()
	for _, a := range []map[string]oauthFlow{o.pending, o.consent, o.codes} {
		for k, v := range a {
			if !v.Until.After(now) {
				delete(a, k)
			}
		}
	}
	if len(o.pending)+len(o.consent)+len(o.codes) >= 256 {
		return false
	}
	m[k] = f
	return true
}
func (o *OAuthBroker) take(m map[string]oauthFlow, k, browser string, check func(oauthFlow) bool) (oauthFlow, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	f, ok := m[k]
	if !ok || !f.Until.After(time.Now()) || browser != "" && !equalOAuth(browser, f.Browser) || !check(f) {
		return oauthFlow{}, false
	}
	delete(m, k)
	return f, true
}
func oauthError(w http.ResponseWriter, status int, code string) {
	log.Printf("public_oauth event=error status=%d reason=%s", status, code)
	send(w, status, map[string]string{"error": code})
}
func oauthForm(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != "POST" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") || r.URL.RawQuery != "" {
		oauthError(w, 400, "invalid_request")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	if r.ParseForm() != nil {
		oauthError(w, 400, "invalid_request")
		return false
	}
	for _, v := range r.PostForm {
		if len(v) != 1 {
			oauthError(w, 400, "invalid_request")
			return false
		}
	}
	return true
}
func (o *OAuthBroker) Match(path string) bool {
	if strings.HasPrefix(path, "/oauth/") || path == "/.well-known/oauth-authorization-server/oauth" || strings.HasPrefix(path, "/.well-known/oauth-protected-resource/") {
		return true
	}
	_, _, ok := o.route(path)
	return ok
}
func (o *OAuthBroker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route := "unknown"
	switch r.URL.Path {
	case "/oauth/register":
		route = "register"
	case "/oauth/authorize":
		route = "authorize"
	case "/oauth/callback":
		route = "identity_callback"
	case "/oauth/consent":
		route = "consent"
	case "/oauth/token":
		route = "token"
	case "/oauth/revoke":
		route = "revoke"
	case "/.well-known/oauth-authorization-server/oauth":
		route = "issuer_metadata"
	default:
		if strings.HasPrefix(r.URL.Path, "/.well-known/oauth-protected-resource/") {
			route = "resource_metadata"
		} else if _, _, ok := o.route(r.URL.Path); ok {
			route = "mcp"
		}
	}
	w, finish := diagnostic.Trace(w, r, "public_oauth", route, diagnostic.Server, false)
	defer finish()

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	if r.URL.RawPath != "" || r.URL.ForceQuery || r.Header.Get("Upgrade") != "" {
		oauthError(w, 400, "invalid_request")
		return
	}
	if r.Method == "GET" {
		for _, v := range r.URL.Query() {
			if len(v) != 1 {
				oauthError(w, 400, "invalid_request")
				return
			}
		}
	}
	switch r.URL.Path {
	case "/.well-known/oauth-authorization-server/oauth":
		if r.Method != "GET" || r.URL.RawQuery != "" {
			http.NotFound(w, r)
			return
		}
		issuer := o.Base + "/oauth"
		send(w, 200, map[string]any{"issuer": issuer, "authorization_response_iss_parameter_supported": true, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token", "registration_endpoint": issuer + "/register", "revocation_endpoint": issuer + "/revoke", "response_types_supported": []string{"code"}, "grant_types_supported": []string{"authorization_code", "refresh_token"}, "token_endpoint_auth_methods_supported": []string{"none"}, "code_challenge_methods_supported": []string{"S256"}, "scopes_supported": []string{OAuthScope}})
		return
	case "/oauth/register":
		o.register(w, r)
		return
	case "/oauth/authorize":
		o.authorize(w, r)
		return
	case "/oauth/callback":
		o.callback(w, r)
		return
	case "/oauth/consent":
		if r.Method == "GET" {
			o.showConsent(w, r)
		} else {
			o.approve(w, r)
		}
		return
	case "/oauth/token":
		o.token(w, r)
		return
	case "/oauth/revoke":
		o.revoke(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/.well-known/oauth-protected-resource/") {
		u, p, ok := o.route(strings.TrimPrefix(r.URL.Path, "/.well-known/oauth-protected-resource"))
		if !ok || r.Method != "GET" || r.URL.RawQuery != "" {
			http.NotFound(w, r)
			return
		}
		res := o.resource(u, p)
		if _, ok = o.target(r.Context(), res); !ok {
			http.NotFound(w, r)
			return
		}
		send(w, 200, map[string]any{"resource": res, "authorization_servers": []string{o.Base + "/oauth"}, "scopes_supported": []string{OAuthScope}, "bearer_methods_supported": []string{"header"}})
		return
	}
	o.forward(w, r)
}
func (o *OAuthBroker) register(w http.ResponseWriter, r *http.Request) {
	reject := func(reason string) {
		log.Printf("public_oauth event=registration_rejected reason=%s status=400", reason)
		oauthError(w, 400, "invalid_client_metadata")
	}
	if r.Method != "POST" || r.URL.RawQuery != "" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		reject("method_query_or_content_type")
		return
	}
	var m struct {
		Redirects []string `json:"redirect_uris"`
		Auth      string   `json:"token_endpoint_auth_method"`
		Grants    []string `json:"grant_types"`
		Responses []string `json:"response_types"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	var extra any
	if d.Decode(&m) != nil || d.Decode(&extra) != io.EOF || len(m.Redirects) != 1 || clientForRedirect(strings.Join(m.Redirects, "")) == "" || (m.Auth != "" && m.Auth != "none") {
		reject("redirect_or_metadata")
		return
	}
	for _, v := range m.Grants {
		if v != "authorization_code" && v != "refresh_token" {
			reject("grant_type")
			return
		}
	}
	for _, v := range m.Responses {
		if v != "code" {
			reject("response_type")
			return
		}
	}
	client := clientForRedirect(m.Redirects[0])
	log.Printf("public_oauth event=registration_accepted client=%s status=201", client)
	send(w, 201, map[string]any{"client_id": client, "redirect_uris": m.Redirects, "token_endpoint_auth_method": "none", "grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"}, "scope": OAuthScope})
}
