package management

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/MellowYAK/YakRelay/internal/diagnostic"
	"html/template"
	"io"
	"log"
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
	if r.Method != "GET" || !registeredClient(q.Get("client_id"), q.Get("redirect_uri")) || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || !validChallenge(q.Get("code_challenge")) || len(q.Get("state")) == 0 || len(q.Get("state")) > 2048 || (q.Get("scope") != "" && q.Get("scope") != OAuthScope) {
		oauthError(w, 400, "invalid_request")
		return
	}
	g, ok := o.target(r.Context(), q.Get("resource"))
	if !ok {
		oauthError(w, 400, "invalid_target")
		return
	}
	g.Client = q.Get("client_id")
	if !o.online(g) {
		renderConsent(w, http.StatusServiceUnavailable, consentView{
			Offline: true, Resource: o.resource(g.User, g.Project),
			Message: "An external application is requesting access through YakRelay. The local application is not connected yet.",
		})
		return
	}
	key := randomOAuth()
	f := oauthFlow{Trace: diagnostic.ID(), Grant: g, Redirect: q.Get("redirect_uri"), State: q.Get("state"), Challenge: q.Get("code_challenge"), Verifier: randomOAuth(), Browser: randomOAuth(), Until: time.Now().Add(5 * time.Minute)}
	if !o.put(o.pending, key, f) {
		oauthError(w, 503, "temporarily_unavailable")
		return
	}
	log.Printf("public_oauth flow=%s event=identity_redirect", f.Trace)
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
	log.Printf("public_oauth flow=%s event=identity_exchange_start", f.Trace)
	sub, e := o.Identity.Exchange(r.Context(), q.Get("code"), f.Verifier)
	if e != nil || sub != f.Grant.Subject || !o.current(r.Context(), f.Grant) {
		log.Printf("public_oauth flow=%s event=identity_or_project_rejected", f.Trace)
		http.Error(w, "Sign in with the YakRelay account that owns this application connection.", 403)
		return
	}
	if !o.online(f.Grant) {
		renderConsent(w, http.StatusServiceUnavailable, consentView{Failure: true, Message: "The application disconnected during sign-in. Reconnect it in YakRelay, then start a new connection in ChatGPT."})
		return
	}
	consent := randomOAuth()
	f.Browser = randomOAuth()
	f.Until = time.Now().Add(5 * time.Minute)
	if !o.put(o.consent, consent, f) {
		oauthError(w, 503, "temporarily_unavailable")
		return
	}
	log.Printf("public_oauth flow=%s event=identity_verified_consent_ready", f.Trace)
	flowCookie(w, consent, f.Browser, 300)
	// Finish the provider callback before rendering a fresh same-origin document.
	http.Redirect(w, r, "/oauth/consent?"+url.Values{"key": {consent}}.Encode(), http.StatusSeeOther)
}

func consentFailure(w http.ResponseWriter, status int, reason string) {
	log.Printf("public_oauth consent rejected: %s", reason)
	message := "Return to ChatGPT and start a new connection. Do not reuse an old authorization page."
	switch reason {
	case "browser_binding":
		message = "Browser authorization session missing or mismatched. Start a new connection in the same browser."
	case "expired_or_used":
		message = "Authorization expired, was already submitted, or the relay restarted. Start a new connection."
	case "project_changed":
		message = "The application address changed. Verify it in YakRelay and start a new connection."
	case "origin_rejected":
		message = "The browser rejected the request origin. Start a new connection."
	}
	renderConsent(w, status, consentView{Failure: true, Message: message})
}

type consentView struct {
	Resource, Key, Nonce, Message string
	Failure, Offline              bool
}

func renderConsent(w http.ResponseWriter, status int, v consentView) {
	v.Nonce = randomOAuth()
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'nonce-"+v.Nonce+"'; script-src 'nonce-"+v.Nonce+"'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = consentPage.Execute(w, v)
}

func (o *OAuthBroker) consentGrant(w http.ResponseWriter, r *http.Request, key string) (oauthFlow, bool) {
	cookie := browserCookie(r, key)
	if !validChallenge(key) || cookie == "" {
		consentFailure(w, http.StatusBadRequest, "browser_binding")
		return oauthFlow{}, false
	}
	o.mu.Lock()
	f, ok := o.consent[key]
	o.mu.Unlock()
	if !ok || !f.Until.After(time.Now()) {
		consentFailure(w, http.StatusBadRequest, "expired_or_used")
		return oauthFlow{}, false
	}
	if !equalOAuth(cookie, f.Browser) {
		consentFailure(w, http.StatusBadRequest, "browser_binding")
		return oauthFlow{}, false
	}
	if !o.current(r.Context(), f.Grant) {
		consentFailure(w, http.StatusBadRequest, "project_changed")
		return oauthFlow{}, false
	}
	return f, true
}

func (o *OAuthBroker) offlineConsent(w http.ResponseWriter, key string, f oauthFlow) {
	log.Print("public_oauth consent waiting: tunnel_offline")
	renderConsent(w, http.StatusServiceUnavailable, consentView{Resource: o.resource(f.Grant.User, f.Grant.Project), Key: key, Offline: true, Message: "The connection to your application was interrupted. Reconnect it before this request expires."})
}

func (o *OAuthBroker) showConsent(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	if len(r.URL.Query()) != 1 {
		consentFailure(w, http.StatusBadRequest, "invalid_request")
		return
	}
	f, ok := o.consentGrant(w, r, key)
	if !ok {
		return
	}
	if !o.online(f.Grant) {
		o.offlineConsent(w, key, f)
		return
	}
	log.Printf("public_oauth flow=%s event=consent_rendered", f.Trace)
	renderConsent(w, http.StatusOK, consentView{Resource: o.resource(f.Grant.User, f.Grant.Project), Key: key})
}

var consentPage = template.Must(template.New("consent").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="referrer" content="same-origin"><title>YakRelay | Authorization</title><style nonce="{{.Nonce}}">
:root{color-scheme:dark;font:16px/1.55 system-ui,sans-serif;background:#101827;color:#edf4ff}*{box-sizing:border-box}body{min-height:100vh;margin:0;display:grid;place-items:center;padding:24px;background:radial-gradient(ellipse at top,#26434e,#101827 70%)}main{width:min(100%,540px);padding:32px;background:#1a2639;border:1px solid #40536b;border-radius:22px;box-shadow:0 20px 70px #0005}.brand{display:flex;align-items:center;gap:12px;font-weight:700;color:#a8bacd}.mark{display:grid;place-items:center;width:42px;height:42px;border-radius:12px;background:#4ad7b0;color:#10251e;font-size:24px}h1{line-height:1.2;margin:26px 0 12px;font-size:29px}p,footer{color:#b4c5d8}.resource{padding:15px;background:#101827;border:1px solid #40536b;border-radius:10px;margin:20px 0;overflow-wrap:anywhere}.resource code{display:block;color:#72e3c2;font-size:13px;margin-top:7px}.notice{background:#29303a;border-left:3px solid #f3cf83;padding:14px;border-radius:6px;font-size:14px}.actions{display:flex;gap:10px;flex-wrap:wrap;margin-top:22px}button,a.button{flex:1;cursor:pointer;border:0;border-radius:10px;background:#4ad7b0;color:#10251e;text-decoration:none;font:inherit;font-weight:700;padding:13px 18px;text-align:center}.secondary{background:#34465e;color:white}button[aria-disabled=true]{opacity:.65;cursor:wait}.waiting{display:flex;align-items:center;gap:10px;margin-top:15px;color:#b5e8db}.waiting[hidden]{display:none}.spin{width:18px;height:18px;border:2px solid #6c8794;border-top-color:#4ad7b0;border-radius:50%;animation:spin .8s linear infinite}@keyframes spin{to{transform:rotate(360deg)}}@media(prefers-reduced-motion:reduce){.spin{animation:none}}footer{border-top:1px solid #40536b;margin-top:24px;padding-top:15px;font-size:13px}
</style></head><body><main><div class="brand"><span class="mark">Y</span>YakRelay | Secure connection</div>{{if .Failure}}<h1>Authorization could not be completed</h1><p role="alert">{{.Message}}</p><div class="actions"><a class="button" href="https://chatgpt.com/">Return to ChatGPT</a></div>{{else if .Offline}}<h1>Waiting for YakRelay</h1><p role="status">{{.Message}}</p><div class="resource">Application address requested by ChatGPT<code>{{.Resource}}</code></div>
<ol><li>Open YakRelay on your computer. Find the application with this address.</li>
<li>Select <strong>Connect</strong>. If asked, sign in to that application or add its connection key in YakRelay.</li>
<li>Once the application is connected, return here and check again.</li></ol>
<div class="actions">{{if .Key}}<a class="button" href="/oauth/consent?key={{.Key}}">Check connection again</a>{{else}}<button type="button" id="retry">Check connection again</button><script nonce="{{.Nonce}}">document.getElementById("retry").addEventListener("click",function(){window.location.reload();});</script><noscript>Refresh this page to check again.</noscript>{{end}}</div>{{else}}<h1>Authorize ChatGPT</h1><p>Connect ChatGPT to your local application through YakRelay.</p><div class="resource">Application address<code>{{.Resource}}</code></div><div class="notice">This grants access to the MCP capabilities exposed by your application, including any write or destructive tools it permits. The application's own permissions still apply.</div><form method="post" action="/oauth/consent"><input type="hidden" name="key" value="{{.Key}}"><div class="actions"><button name="decision" value="allow">Allow application access</button><button class="secondary" name="decision" value="deny">Deny</button></div><div class="waiting" role="status" aria-live="polite" hidden><span class="spin" aria-hidden="true"></span><span data-message></span></div></form><script nonce="{{.Nonce}}">const f=document.querySelector("form");f.addEventListener("submit",function(e){if(f.dataset.busy==="1"){e.preventDefault();return;}f.dataset.busy="1";const choice=e.submitter?e.submitter.value:"";f.querySelectorAll("button").forEach(b=>b.setAttribute("aria-disabled","true"));f.querySelector(".waiting").hidden=false;f.querySelector("[data-message]").textContent=choice==="deny"?"Declining access. Returning to ChatGPT...":"Authorizing application access. Returning to ChatGPT...";});window.addEventListener("pageshow",e=>{if(e.persisted)location.reload();});</script>{{end}}<footer>Your application credentials stay on your computer. Never enter a connection key on this page.</footer></main></body></html>`))

func (o *OAuthBroker) approve(w http.ResponseWriter, r *http.Request) {
	if !oauthForm(w, r) {
		return
	}
	if r.Header.Get("Origin") != o.Base {
		consentFailure(w, http.StatusForbidden, "origin_rejected")
		return
	}
	key := r.PostForm.Get("key")
	decision := r.PostForm.Get("decision")
	if decision != "allow" && decision != "deny" {
		consentFailure(w, http.StatusBadRequest, "invalid_request")
		return
	}
	pending, ok := o.consentGrant(w, r, key)
	if !ok {
		return
	}
	if decision == "allow" && !o.online(pending.Grant) {
		o.offlineConsent(w, key, pending)
		return
	}
	f, ok := o.take(o.consent, key, browserCookie(r, key), func(x oauthFlow) bool { return x.Grant == pending.Grant })
	if !ok {
		consentFailure(w, http.StatusBadRequest, "expired_or_used")
		return
	}
	log.Printf("public_oauth flow=%s event=consent_decision decision=%s", f.Trace, decision)
	flowCookie(w, key, "", -1)
	q := url.Values{"state": {f.State}, "iss": {o.Base + "/oauth"}}
	if decision != "allow" || !o.current(r.Context(), f.Grant) || !o.online(f.Grant) {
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
	if q.Has("code") {
		log.Printf("public_oauth flow=%s event=callback_handoff approved=true", f.Trace)
	} else {
		log.Printf("public_oauth flow=%s event=callback_handoff approved=false", f.Trace)
	}
	// Chromium applies the originating document's form-action policy to POST
	// redirects. Finish the same-origin form submission before navigating.
	renderOAuthHandoff(w, f.Redirect+"?"+q.Encode(), q.Has("code"))
}

// The destination is constructed exclusively from the registered callback and
// validated server-side flow. The page contains no external assets or referrer.
func renderOAuthHandoff(w http.ResponseWriter, callback string, approved bool) {
	nonce := randomOAuth()
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'nonce-"+nonce+"'; script-src 'nonce-"+nonce+"'; form-action 'none'; base-uri 'none'; frame-ancestors 'none'")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = oauthHandoffPage.Execute(w, struct {
		Nonce, Callback string
		Approved        bool
	}{nonce, callback, approved})
}

var oauthHandoffPage = template.Must(template.New("oauthHandoff").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="referrer" content="no-referrer"><title>YakRelay | Returning to ChatGPT</title><style nonce="{{.Nonce}}">
:root{color-scheme:dark;font:16px/1.55 system-ui,sans-serif;background:#101827;color:#edf4ff}*{box-sizing:border-box}body{margin:0;min-height:100vh;display:grid;place-items:center;padding:24px;background:radial-gradient(ellipse at top,#26434e,#101827 70%)}main{width:min(100%,540px);padding:32px;background:#1a2639;border:1px solid #40536b;border-radius:22px;box-shadow:0 20px 70px #0005}.brand{color:#72e3c2;font-weight:700}h1{font-size:28px;line-height:1.2}p{color:#b4c5d8}a{display:block;background:#4ad7b0;color:#10251e;text-align:center;padding:14px;border-radius:10px;text-decoration:none;font-weight:700;margin-top:24px}a:focus-visible{outline:3px solid white;outline-offset:3px}
</style></head><body><main><div class="brand">YakRelay | Secure connection</div>{{if .Approved}}<h1>Project access approved</h1><p>Your authorization was accepted by YakRelay. ChatGPT must still finish the connection.</p>{{else}}<h1>Project access not granted</h1><p>Returning the authorization result to ChatGPT.</p>{{end}}<p role="status">Returning to ChatGPT. If the browser does not continue, use the button below.</p><a id="continue" rel="noreferrer" href="{{.Callback}}">Continue to ChatGPT</a><p>Do not submit the previous approval form again.</p></main><script nonce="{{.Nonce}}">window.location.replace(document.getElementById("continue").href);</script></body></html>`))
