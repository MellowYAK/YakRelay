package management

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/MellowYAK/YakRelay/internal/reverse"
	"html"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type oauthFixture struct {
	*fixtureStore
	mu              sync.Mutex
	access, refresh map[string]OAuthGrant
}

func (s *oauthFixture) LookupPublic(_ context.Context, u, p string) (string, Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub := u + "-sub"
	for _, x := range s.items[sub] {
		if x.Slug == p {
			return sub, x, nil
		}
	}
	return "", Project{}, ErrMissing
}
func (s *oauthFixture) IssueOAuth(_ context.Context, g OAuthGrant, a, r string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.access[a] = g
	s.refresh[r] = g
	return nil
}
func (s *oauthFixture) RotateOAuth(_ context.Context, old string, g OAuthGrant, a, r string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.refresh[old] != g {
		return ErrConflict
	}
	delete(s.refresh, old)
	s.access[a] = g
	s.refresh[r] = g
	return nil
}
func (s *oauthFixture) AccessOAuth(_ context.Context, h string) (OAuthGrant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.access[h]
	if !ok {
		return g, ErrMissing
	}
	return g, nil
}
func (s *oauthFixture) RevokeOAuth(_ context.Context, h, c string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.access, h)
	delete(s.refresh, h)
	return nil
}

type oauthIdentityFixture struct{}

func TestClaudeRegistrationIsRestricted(t *testing.T) {
	o := NewOAuthBroker("https://relay.example.invalid", nil, nil, nil)
	for _, tc := range []struct {
		redirect string
		client   string
		status   int
	}{
		{chatGPTCallback, oauthClientID, 201},
		{claudeCallback, claudeClientID, 201},
		{"https://attacker.example/callback", "", 400},
	} {
		body, _ := json.Marshal(map[string]any{"redirect_uris": []string{tc.redirect}, "token_endpoint_auth_method": "none", "grant_types": []string{"authorization_code"}, "response_types": []string{"code"}})
		r := httptest.NewRequest("POST", "https://relay.example.invalid/oauth/register", strings.NewReader(string(body)))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		o.ServeHTTP(w, r)
		if w.Code != tc.status || tc.client != "" && !strings.Contains(w.Body.String(), `"client_id":"`+tc.client+`"`) {
			t.Fatalf("registration redirect %s returned %d: %s", tc.redirect, w.Code, w.Body.String())
		}
	}
}

func (oauthIdentityFixture) Login(s, c string) string {
	return "https://identity.example/authorize?" + url.Values{"state": {s}, "code_challenge": {c}}.Encode()
}
func (oauthIdentityFixture) Exchange(_ context.Context, code, v string) (string, error) {
	if !validVerifier(v) {
		return "", ErrConflict
	}
	if code == "other" {
		return "other-sub", nil
	}
	return "alice-sub", nil
}
func TestPublicOAuthProjectFlow(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rpc" || r.Header.Get("Authorization") != "Bearer native-fixture" {
			t.Error("credential or route crossed boundary")
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18","serverInfo":{"name":"fixture"}}}`)
	}))
	defer origin.Close()
	p := Project{Name: "Demo", Slug: "demo", LocalURL: origin.URL + "/rpc", Revision: revA}
	p2 := p
	p2.Slug = "second"
	f := &oauthFixture{fixtureStore: &fixtureStore{map[string][]Project{"alice-sub": {p, p2}, "other-sub": {p}}}, access: map[string]OAuthGrant{}, refresh: map[string]OAuthGrant{}}
	hub := reverse.New()
	base := "https://relay.example.invalid"
	o := NewOAuthBroker(base, f, hub, oauthIdentityFixture{})
	h := API{Store: f, Auth: fixtureAuth{}, Base: base, Dynamic: hub, Public: o}.Handler()
	srv := httptest.NewTLSServer(h)
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- reverse.Run(ctx, srv.URL, "/api/v1/projects/demo/tunnel", revA, p.LocalURL, "native-fixture", srv.Client(), func(context.Context) (string, error) { return "alice-token", nil }, func(string, string) {})
	}()
	defer func() { cancel(); <-done }()
	deadline := time.Now().Add(4 * time.Second)
	for !hub.Connected(reverseKey("alice-sub", "demo"), revA) {
		if time.Now().After(deadline) {
			t.Fatal("tunnel unavailable")
		}
		time.Sleep(10 * time.Millisecond)
	}
	req := func(method, path, body, bearer string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, base+path, strings.NewReader(body))
		if body != "" {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	res := base + "/alice/demo/mcp"
	req("GET", "/.well-known/oauth-protected-resource/alice/demo/mcp", "", "", nil, 200)
	req("GET", "/.well-known/oauth-authorization-server/oauth", "", "", nil, 200)
	req("POST", "/alice/demo/mcp", "", "alice-token", nil, 401)
	verifier := randomOAuth()
	auth := url.Values{"client_id": {oauthClientID}, "redirect_uri": {chatGPTCallback}, "response_type": {"code"}, "state": {"client-state"}, "resource": {res}, "scope": {OAuthScope}, "code_challenge": {hashOAuth(verifier)}, "code_challenge_method": {"S256"}}
	begin := func() (string, *http.Cookie) {
		w := req("GET", "/oauth/authorize?"+auth.Encode(), "", "", nil, 303)
		u, _ := url.Parse(w.Header().Get("Location"))
		return u.Query().Get("state"), w.Result().Cookies()[0]
	}
	key, cookie := begin()
	req("GET", "/oauth/callback?state="+key+"&code=other", "", "", cookie, 403)
	key, cookie = begin()
	w := req("GET", "/oauth/callback?state="+key+"&code=owner", "", "", nil, 400)
	_ = w
	w = req("GET", "/oauth/callback?state="+key+"&code=owner", "", "", cookie, 303)
	if w.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("provider callback must not leak its URL")
	}
	consentURL, err := url.Parse(w.Header().Get("Location"))
	if err != nil || consentURL.IsAbs() || consentURL.Path != "/oauth/consent" || len(consentURL.Query()) != 1 {
		t.Fatal("expected a fresh same-origin consent page")
	}
	consent := consentURL.Query().Get("key")
	cookies := w.Result().Cookies()
	var c *http.Cookie
	for _, x := range cookies {
		if x.Name == cookieName(consent) {
			c = x
		}
	}
	if c == nil {
		t.Fatal("missing consent binding")
	}
	req("GET", consentURL.String(), "", "", nil, 400)
	w = req("GET", consentURL.String(), "", "", c, 200)
	if w.Header().Get("Referrer-Policy") != "same-origin" || !strings.Contains(w.Body.String(), "Allow application access") || !strings.Contains(w.Body.String(), "data-message") || !strings.Contains(w.Header().Get("Content-Security-Policy"), "nonce-") {
		t.Fatal("consent page must preserve same-origin POST Origin")
	}
	formBody := url.Values{"key": {consent}, "decision": {"allow"}}.Encode()
	for _, origin := range []string{"", "null", "https://untrusted.example"} {
		request := httptest.NewRequest("POST", base+"/oauth/consent", strings.NewReader(formBody))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.Header.Set("Origin", origin)
		request.AddCookie(c)
		denied := httptest.NewRecorder()
		h.ServeHTTP(denied, request)
		if denied.Code != 403 {
			t.Fatal("untrusted consent Origin accepted", origin)
		}
	}
	request := httptest.NewRequest("POST", base+"/oauth/consent", strings.NewReader(formBody))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Origin", base)
	request.AddCookie(c)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, request)
	if w.Code != 200 || w.Header().Get("Location") != "" || w.Header().Get("Referrer-Policy") != "no-referrer" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "form-action 'none'") || !strings.Contains(w.Body.String(), "window.location.replace") {
		t.Fatal("expected a completed same-origin POST and secure browser handoff", w.Code)
	}
	_, link, ok := strings.Cut(w.Body.String(), "href="+string(rune(34))+chatGPTCallback+"?")
	if !ok {
		t.Fatal("missing registered callback link")
	}
	query, _, ok := strings.Cut(link, string(rune(34)))
	if !ok {
		t.Fatal("invalid callback link")
	}
	u, err := url.Parse(chatGPTCallback + "?" + html.UnescapeString(query))
	if err != nil || u.Query().Get("state") != "client-state" || u.Query().Get("iss") != base+"/oauth" {
		t.Fatal("invalid handoff query")
	}
	code := u.Query().Get("code")
	if !validChallenge(code) {
		t.Fatal("missing authorization code")
	}
	req("GET", consentURL.String(), "", "", c, 400)
	form := url.Values{"grant_type": {"authorization_code"}, "client_id": {oauthClientID}, "resource": {res}, "redirect_uri": {chatGPTCallback}, "code": {code}, "code_verifier": {randomOAuth()}}
	req("POST", "/oauth/token", form.Encode(), "", nil, 400)
	form.Set("code_verifier", verifier)
	form.Set("resource", base+"/alice/second/mcp")
	req("POST", "/oauth/token", form.Encode(), "", nil, 400)
	form.Set("resource", res)
	w = req("POST", "/oauth/token", form.Encode(), "", nil, 200)
	var tokens map[string]any
	json.Unmarshal(w.Body.Bytes(), &tokens)
	access := tokens["access_token"].(string)
	refresh := tokens["refresh_token"].(string)
	req("POST", "/oauth/token", form.Encode(), "", nil, 400)
	var usage bytes.Buffer
	log.SetOutput(&usage)
	defer log.SetOutput(os.Stderr)
	req("POST", "/alice/demo/mcp", "", access, nil, 200)
	req("POST", "/alice/second/mcp", "", access, nil, 401)
	req("POST", "/other/demo/mcp", "", access, nil, 401)
	form = url.Values{"grant_type": {"refresh_token"}, "client_id": {oauthClientID}, "resource": {res}, "refresh_token": {refresh}}
	w = req("POST", "/oauth/token", form.Encode(), "", nil, 200)
	req("POST", "/oauth/token", form.Encode(), "", nil, 400)
	json.Unmarshal(w.Body.Bytes(), &tokens)
	rotated := tokens["access_token"].(string)
	req("POST", "/oauth/revoke", url.Values{"client_id": {oauthClientID}, "token": {rotated}}.Encode(), "", nil, 200)
	req("POST", "/alice/demo/mcp", "", rotated, nil, 401)
	hub.Revoke(reverseKey("alice-sub", "demo"))
	req("POST", "/alice/demo/mcp", "", access, nil, 503)
	f.mu.Lock()
	f.items["alice-sub"][0].Revision = revB
	f.mu.Unlock()
	req("POST", "/alice/demo/mcp", "", access, nil, 401)
	lines := usage.String()
	if strings.Count(lines, "event=mcp_usage account=alice project=demo client="+oauthClientID) != 2 || strings.Count(lines, "event=mcp_usage") != 2 || strings.Contains(lines, access) {
		t.Fatal("usage must be recorded once per authorized request only")
	}
}

func TestConsentOfflinePreservesValidGrant(t *testing.T) {
	p := Project{Name: "Demo", Slug: "demo", LocalURL: "http://127.0.0.1:8000/mcp", Revision: revA}
	f := &oauthFixture{fixtureStore: &fixtureStore{map[string][]Project{"alice-sub": {p}}}, access: map[string]OAuthGrant{}, refresh: map[string]OAuthGrant{}}
	base := "https://relay.example.invalid"
	o := NewOAuthBroker(base, f, reverse.New(), oauthIdentityFixture{})
	g, ok := o.target(context.Background(), base+"/alice/demo/mcp")
	if !ok {
		t.Fatal("fixture grant unavailable")
	}
	q := url.Values{"resource": {base + "/alice/demo/mcp"}, "response_type": {"code"}, "client_id": {oauthClientID}, "redirect_uri": {chatGPTCallback}, "state": {"private-test-state"}, "code_challenge_method": {"S256"}, "code_challenge": {hashOAuth(randomOAuth())}}
	w := httptest.NewRecorder()
	o.ServeHTTP(w, httptest.NewRequest("GET", base+"/oauth/authorize?"+q.Encode(), nil))
	body := w.Body.String()
	if w.Code != 503 || !strings.Contains(body, "Check connection again") || !strings.Contains(body, q.Get("resource")) || strings.Contains(body, q.Get("state")) || strings.Contains(body, "decision") || len(o.pending)+len(o.consent)+len(o.codes) != 0 || w.Header().Get("Set-Cookie") != "" {
		t.Fatal("offline authorization must give recovery instructions without starting a grant")
	}
	key, browser := randomOAuth(), randomOAuth()
	o.consent[key] = oauthFlow{Grant: g, Browser: browser, Until: time.Now().Add(time.Minute), State: "client-state", Challenge: hashOAuth(randomOAuth())}
	c := &http.Cookie{Name: cookieName(key), Value: browser}
	for _, method := range []string{"GET", "POST"} {
		path := "/oauth/consent"
		body := ""
		if method == "GET" {
			path += "?key=" + key
		} else {
			body = url.Values{"key": {key}, "decision": {"allow"}}.Encode()
		}
		r := httptest.NewRequest(method, base+path, strings.NewReader(body))
		r.AddCookie(c)
		if method == "POST" {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.Header.Set("Origin", base)
		}
		w := httptest.NewRecorder()
		o.ServeHTTP(w, r)
		if w.Code != 503 || !strings.Contains(w.Body.String(), "Waiting for YakRelay") {
			t.Fatalf("%s got %d", method, w.Code)
		}
		if _, ok := o.consent[key]; !ok {
			t.Fatal("offline tunnel consumed consent")
		}
	}
}
