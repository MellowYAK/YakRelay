package management

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type BrokerIdentity struct {
	Issuer, Base, Secret string
	Client               *http.Client
}

func (b BrokerIdentity) Login(state, challenge string) string {
	q := url.Values{"response_type": {"code"}, "client_id": {brokerClientID}, "redirect_uri": {b.Base + "/oauth/callback"}, "scope": {"openid"}, "state": {state}, "code_challenge": {challenge}, "code_challenge_method": {"S256"}}
	return b.Issuer + "/protocol/openid-connect/auth?" + q.Encode()
}
func (b BrokerIdentity) Exchange(ctx context.Context, code, verifier string) (string, error) {
	v := url.Values{"grant_type": {"authorization_code"}, "client_id": {brokerClientID}, "code": {code}, "code_verifier": {verifier}, "redirect_uri": {b.Base + "/oauth/callback"}}
	q, e := http.NewRequestWithContext(ctx, "POST", b.Issuer+"/protocol/openid-connect/token", strings.NewReader(v.Encode()))
	if e != nil {
		return "", e
	}
	q.SetBasicAuth(brokerClientID, b.Secret)
	q.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c := b.Client
	if c == nil {
		c = &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{Proxy: nil}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	r, e := c.Do(q)
	if e != nil {
		return "", errors.New("identity provider unavailable")
	}
	defer r.Body.Close()
	var t struct {
		Access string `json:"access_token"`
	}
	raw, e := io.ReadAll(io.LimitReader(r.Body, 65537))
	if e != nil || len(raw) > 65536 || r.StatusCode != 200 || json.Unmarshal(raw, &t) != nil || len(t.Access) < 8 || len(t.Access) > 16384 {
		return "", errors.New("identity exchange rejected")
	}
	return (OIDC{Issuer: b.Issuer, ClientID: brokerClientID, Secret: b.Secret, Audience: brokerClientID, AuthorizedParty: brokerClientID, Client: c}).Subject(ctx, t.Access)
}
func cookieName(k string) string {
	if len(k) < 16 {
		return "yr_invalid"
	}
	return "yr_oauth_" + k[:16]
}
func flowCookie(w http.ResponseWriter, k, v string, age int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName(k), Value: v, Path: "/oauth", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: age})
}
func browserCookie(r *http.Request, k string) string {
	c, e := r.Cookie(cookieName(k))
	if e != nil {
		return ""
	}
	return c.Value
}
func (o *OAuthBroker) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if r.Method != "GET" || q.Get("client_id") != oauthClientID || q.Get("redirect_uri") != chatGPTCallback || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || !validChallenge(q.Get("code_challenge")) || len(q.Get("state")) == 0 || len(q.Get("state")) > 2048 || (q.Get("scope") != "" && q.Get("scope") != OAuthScope) {
		oauthError(w, 400, "invalid_request")
		return
	}
	g, ok := o.target(r.Context(), q.Get("resource"))
	if !ok {
		oauthError(w, 400, "invalid_target")
		return
	}
	if !o.online(g) {
		http.Error(w, "Connect the project in YakRelay before authorizing it.", 503)
		return
	}
	key := randomOAuth()
	f := oauthFlow{Grant: g, State: q.Get("state"), Challenge: q.Get("code_challenge"), Verifier: randomOAuth(), Browser: randomOAuth(), Until: time.Now().Add(5 * time.Minute)}
	if !o.put(o.pending, key, f) {
		oauthError(w, 503, "temporarily_unavailable")
		return
	}
	flowCookie(w, key, f.Browser, 300)
	http.Redirect(w, r, o.Identity.Login(key, hashOAuth(f.Verifier)), 303)
}
func (o *OAuthBroker) callback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	key := q.Get("state")
	if !validChallenge(key) {
		oauthError(w, 400, "invalid_request")
		return
	}
	cookie := browserCookie(r, key)
	if r.Method != "GET" || cookie == "" || q.Get("code") == "" || len(q.Get("code")) > 8192 {
		oauthError(w, 400, "invalid_request")
		return
	}
	f, ok := o.take(o.pending, key, cookie, func(oauthFlow) bool { return true })
	if !ok {
		oauthError(w, 400, "invalid_request")
		return
	}
	flowCookie(w, key, "", -1)
	sub, e := o.Identity.Exchange(r.Context(), q.Get("code"), f.Verifier)
	if e != nil || sub != f.Grant.Subject || !o.current(r.Context(), f.Grant) || !o.online(f.Grant) {
		http.Error(w, "Project owner authorization required.", 403)
		return
	}
	consent := randomOAuth()
	f.Browser = randomOAuth()
	f.Until = time.Now().Add(5 * time.Minute)
	if !o.put(o.consent, consent, f) {
		oauthError(w, 503, "temporarily_unavailable")
		return
	}
	flowCookie(w, consent, f.Browser, 300)
	// Finish the provider callback before rendering a fresh same-origin document.
	http.Redirect(w, r, "/oauth/consent?"+url.Values{"key": {consent}}.Encode(), http.StatusSeeOther)
}

func consentFailure(w http.ResponseWriter, status int) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, `<!doctype html><html lang="en"><meta charset="utf-8"><title>YakRelay authorization expired or rejected</title><h1>Authorization could not be completed</h1><p>Return to ChatGPT and start a new connection. Make sure the project is connected in YakRelay. Do not reuse an old authorization page.</p></html>`)
}

func (o *OAuthBroker) showConsent(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	cookie := browserCookie(r, key)
	if !validChallenge(key) || len(r.URL.Query()) != 1 || cookie == "" {
		consentFailure(w, http.StatusBadRequest)
		return
	}
	o.mu.Lock()
	f, ok := o.consent[key]
	o.mu.Unlock()
	if !ok || !f.Until.After(time.Now()) || !equalOAuth(cookie, f.Browser) || !o.current(r.Context(), f.Grant) || !o.online(f.Grant) {
		consentFailure(w, http.StatusBadRequest)
		return
	}
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = consentPage.Execute(w, map[string]string{"Resource": o.resource(f.Grant.User, f.Grant.Project), "Key": key})
}

var consentPage = template.Must(template.New("consent").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="referrer" content="same-origin"><title>YakRelay project authorization</title><h1>Authorize ChatGPT</h1><p>Project: {{.Resource}}</p><p>This grants access to the MCP capabilities exposed by your application, including any write or destructive tools it permits. The application's own permissions still apply.</p><form method="post" action="/oauth/consent"><input type="hidden" name="key" value="{{.Key}}"><button name="decision" value="allow">Allow project access</button> <button name="decision" value="deny">Deny</button></form></html>`))

func (o *OAuthBroker) approve(w http.ResponseWriter, r *http.Request) {
	if !oauthForm(w, r) {
		return
	}
	if r.Header.Get("Origin") != o.Base {
		consentFailure(w, http.StatusForbidden)
		return
	}
	key := r.PostForm.Get("key")
	if !validChallenge(key) {
		consentFailure(w, http.StatusBadRequest)
		return
	}
	cookie := browserCookie(r, key)
	if cookie == "" {
		consentFailure(w, http.StatusBadRequest)
		return
	}
	f, ok := o.take(o.consent, key, cookie, func(oauthFlow) bool { return true })
	if !ok {
		consentFailure(w, http.StatusBadRequest)
		return
	}
	flowCookie(w, key, "", -1)
	q := url.Values{"state": {f.State}, "iss": {o.Base + "/oauth"}}
	if r.PostForm.Get("decision") != "allow" || !o.current(r.Context(), f.Grant) || !o.online(f.Grant) {
		q.Set("error", "access_denied")
	} else {
		code := randomOAuth()
		f.Until = time.Now().Add(90 * time.Second)
		f.Browser = ""
		f.Verifier = ""
		if !o.put(o.codes, hashOAuth(code), f) {
			q.Set("error", "temporarily_unavailable")
		} else {
			q.Set("code", code)
		}
	}
	http.Redirect(w, r, chatGPTCallback+"?"+q.Encode(), 303)
}
