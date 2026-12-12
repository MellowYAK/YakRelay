package desktop

import (
	"net/http"
	"net/http/httptest"
	"net/url"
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
	u, e := url.Parse(w.Header().Get("Location"))
	if w.Code != http.StatusSeeOther || e != nil || u.Host != "relay.example.invalid" || u.Query().Get("code_challenge_method") != "S256" || u.Query().Get("state") == "" || u.Query().Get("redirect_uri") != Callback {
		t.Fatal(w.Code, u, e)
	}
	r = httptest.NewRequest("GET", "http://"+Address+"/oauth/callback?state=wrong&code=fixture", nil)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatal("bad state accepted")
	}
}
