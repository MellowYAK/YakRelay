package desktop

import (
	"crypto/sha256"
	"encoding/base64"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

func beginLogin(t *testing.T, s *Session, base string) url.Values {
	t.Helper()
	r := httptest.NewRequest("POST", "http://"+Address+s.Path()+"login", strings.NewReader(url.Values{"server": {base}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", "http://"+Address)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	m := regexp.MustCompile(`href="([^"]+)"`).FindStringSubmatch(w.Body.String())
	if len(m) != 2 {
		t.Fatal("no sign-in link", w.Code)
	}
	u, err := url.Parse(html.UnescapeString(m[1]))
	if err != nil {
		t.Fatal(err)
	}
	return u.Query()
}
func finish(s *Session, state string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "http://"+Address+"/oauth/callback?code=fixture&state="+url.QueryEscape(state), nil))
	return w
}

// loginServer accepts a code only with the verifier of the expected attempt.
func loginServer(t *testing.T, s *Session, challenge *string) string {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/token") {
			_ = r.ParseForm()
			if challengeOf(r.PostForm.Get("code_verifier")) != *challenge {
				w.WriteHeader(400)
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"a","refresh_token":"r","expires_in":300,"token_type":"Bearer"}`))
			return
		}
		_, _ = w.Write([]byte(`{"name":"ALICE","slug":"alice"}`))
	}))
	t.Cleanup(srv.Close)
	s.client = srv.Client()
	return srv.URL
}

func TestEarlierSignInTabStillWorks(t *testing.T) {
	s := New()
	var challenge string
	base := loginServer(t, s, &challenge)
	first := beginLoginDirect(s, base)
	second := beginLoginDirect(s, base)
	if first.state == second.state || first.challenge == second.challenge {
		t.Fatal("attempts share secrets")
	}
	challenge = first.challenge
	if w := finish(s, first.state); w.Code != 303 || s.user.Slug != "alice" {
		t.Fatal("first tab rejected", w.Code, w.Body.String())
	}
	for _, state := range []string{first.state, second.state} { // Replay, and a tab left open.
		w := finish(s, state)
		if w.Code != 400 || !strings.Contains(w.Body.String(), "already used or replaced") || strings.Contains(w.Body.String(), s.key) || s.access != "a" {
			t.Fatal("finished sign-in accepted, unexplained or leaked the dashboard key", w.Code)
		}
	}
}

func TestSignInLifetimeAndRejection(t *testing.T) {
	s := New()
	q := beginLogin(t, s, "https://relay.example.invalid")
	p, ok := s.logins[q.Get("state")]
	if !ok || time.Until(p.until) < 29*time.Minute || time.Until(p.until) > 30*time.Minute {
		t.Fatal("unexpected lifetime")
	}
	p.until = time.Now().Add(-time.Second)
	s.logins[q.Get("state")] = p
	if w := finish(s, q.Get("state")); w.Code != 400 || !strings.Contains(w.Body.String(), "expired") || len(s.logins) != 0 {
		t.Fatal("expired sign-in accepted", w.Code)
	}
	for _, state := range []string{"", "foreign"} {
		if w := finish(s, state); w.Code != 400 || strings.Contains(w.Body.String(), s.key) || w.Header().Get("Location") != "" {
			t.Fatal("unknown state accepted or dashboard key disclosed", w.Code)
		}
	}
	for i := 0; i < 3*maxPendingLogins; i++ {
		beginLogin(t, s, "https://relay.example.invalid")
	}
	if len(s.logins) != maxPendingLogins {
		t.Fatal("pending sign-ins are not bounded", len(s.logins))
	}
}

type attempt struct{ state, challenge string }

func challengeOf(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// beginLoginDirect allows a fixture address with a port, which the form rejects.
func beginLoginDirect(s *Session, base string) attempt {
	state, verifier := s.startLogin(base)
	return attempt{state, challengeOf(verifier)}
}

// A correct password followed by a refused account request must not look like a
// silent return to the sign-in page.
func TestAcceptedSignInExplainsAccountFailure(t *testing.T) {
	for status, want := range map[int]string{401: "HTTP 401", 403: "no YakRelay account", 503: "does not allow connections from this network", 500: "HTTP 500"} {
		s := New()
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/token") {
				_, _ = w.Write([]byte(`{"access_token":"a","refresh_token":"r","expires_in":300,"token_type":"Bearer"}`))
				return
			}
			w.WriteHeader(status)
		}))
		s.client = srv.Client()
		body := finish(s, beginLoginDirect(s, srv.URL).state).Body.String()
		srv.Close()
		if !strings.Contains(body, "Your sign-in was accepted") || !strings.Contains(body, want) || s.access != "" || s.user.Slug != "" {
			t.Fatal("failure not explained or session kept", status)
		}
	}
}
