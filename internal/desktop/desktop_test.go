package desktop

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

func TestLocalUI(t *testing.T) {
	s := New()
	h := s.Handler()
	r := httptest.NewRequest("GET", "http://"+Address+s.Path(), nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Connect to your server") {
		t.Fatal(w.Code)
	}
	r = httptest.NewRequest("GET", "http://"+Address+"/", nil)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 404 {
		t.Fatal("capability path required")
	}
	form := url.Values{"server": {"https://relay.example.invalid"}}
	r = httptest.NewRequest("POST", "http://"+Address+s.Path()+"login", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("missing origin", w.Code)
	}
	r = httptest.NewRequest("POST", "http://"+Address+s.Path()+"login", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", "http://"+Address)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	matches := regexp.MustCompile("href=" + `"([^"]+)"`).FindStringSubmatch(w.Body.String())
	if len(matches) != 2 {
		t.Fatal("missing sign-in navigation")
	}
	u, e := url.Parse(html.UnescapeString(matches[1]))
	if w.Header().Get("Referrer-Policy") != "no-referrer" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "script-src 'nonce-") {
		t.Fatal("unsafe handoff")
	}
	if w.Code != http.StatusOK || e != nil || u.Host != "relay.example.invalid" || u.Query().Get("code_challenge_method") != "S256" || u.Query().Get("state") == "" || u.Query().Get("redirect_uri") != Callback {
		t.Fatal(w.Code, u, e)
	}
	r = httptest.NewRequest("GET", "http://"+Address+"/oauth/callback?state=wrong&code=fixture", nil)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatal("bad state accepted")
	}
}

func TestBrowserFormPolicy(t *testing.T) {
	s := New()
	h := s.Handler()
	req := httptest.NewRequest("GET", "http://"+Address+s.Path(), nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Header().Get("Referrer-Policy") != "same-origin" {
		t.Fatal("browser forms require same-origin policy; external referrers must be suppressed")
	}
	for _, origin := range []string{"null", "https://foreign.invalid", ""} {
		r := httptest.NewRequest("POST", "http://"+Address+s.Path()+"login", strings.NewReader("server=https%3A%2F%2Frelay.example.invalid"))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w = httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatalf("unsafe origin %q accepted", origin)
		}
	}
}
