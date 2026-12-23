// Package desktop serves the local browser UI. It has no local password database
// and never starts an unapproved tunnel. Central project reservations are not
// a claim of active MCP routing.
package desktop

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/MellowYAK/YakRelay/internal/diagnostic"
	"html/template"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/MellowYAK/YakRelay/internal/buildinfo"
	"github.com/MellowYAK/YakRelay/internal/management"
 "github.com/MellowYAK/YakRelay/internal/limits"
	"github.com/MellowYAK/YakRelay/internal/origin"
)

const Address = "127.0.0.1:18779"
const DefaultBase = "https://relay.mellowyak.com"
const Callback = "http://" + Address + "/oauth/callback"

type Session struct {
	mu                                          sync.Mutex
	key, base, access, refresh                  string
	expires                                     time.Time
	logins                                      map[string]pendingLogin
	finishedLogins                              map[string]time.Time
	user                                        management.User
	client                                      *http.Client
	transports                                  *transportSupervisor
	tests                                       map[string]string
	nativeCredentials                           map[string]string
 localBindings map[string]string
	nativeStatus                                map[string]string
	nativePlans                                 map[string]nativePlan
	nativeOAuth                                 map[string]*nativeAccess
	nativePending                               *nativeFlow
}

// The server allows 30 minutes to finish signing in, including a required
// password change. A shorter local limit rejected sign-ins the server accepted.
const loginLifetime = 30 * time.Minute
const maxPendingLogins = 8

// pendingLogin belongs to one sign-in tab. Each has its own state and PKCE verifier.
type pendingLogin struct {
	verifier, base string
	until          time.Time
}

func random() string {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		panic("secure randomness unavailable")
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
func New() *Session {
	return &Session{key: random(), base: DefaultBase, logins: map[string]pendingLogin{}, finishedLogins: map[string]time.Time{}, transports: newSupervisor(), tests: map[string]string{}, nativeCredentials: map[string]string{}, nativeStatus: map[string]string{}, nativePlans: map[string]nativePlan{}, nativeOAuth: map[string]*nativeAccess{}, client: &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{Proxy: nil}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (s *Session) Path() string { return "/local/" + s.key + "/" }
func (s *Session) URL() string  { return "http://" + Address + s.Path() }
func (s *Session) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		route := "unknown"
		if r.URL.Path == "/native/callback" {
			route = "native_callback"
		} else if r.URL.Path == "/oauth/callback" {
			route = "identity_callback"
		} else if r.URL.Path == s.Path() {
			route = "dashboard"
		} else if strings.HasPrefix(r.URL.Path, s.Path()) {
			switch action := strings.TrimPrefix(r.URL.Path, s.Path()); action {
			case "about", "status", "traffic", "limits", "login", "logout", "connect", "disconnect", "reconnect", "test", "edit", "delete", "add", "native_login", "save_key", "cancel_approval", "start", "forget":
				route = action
			}
		}
		w, finish := diagnostic.Trace(w, r, "desktop", route, diagnostic.Local, route == "status" || route == "traffic")
		defer finish()

		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		if r.Host != Address || r.URL.RawPath != "" || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+Address {
			http.Error(w, "forbidden", 403)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		switch {
		case r.Method == "GET" && r.URL.Path == "/native/callback":
			s.nativeCallback(w, r)
		case r.Method == "GET" && r.URL.Path == "/oauth/callback":
			s.callback(w, r)
		case r.Method == "GET" && r.URL.Path == s.Path()+"about":
			s.about(w)
		case r.Method == "GET" && r.URL.Path == s.Path()+"traffic":
			s.liveTraffic(w, r)
		case r.Method == "GET" && r.URL.Path == s.Path()+"status":
			s.liveStatus(w, r)
		case r.Method == "GET" && r.URL.Path == s.Path():
			s.page(w, r, "")
		case r.Method == "POST" && strings.HasPrefix(r.URL.Path, s.Path()):
			if r.Header.Get("Origin") != "http://"+Address || r.URL.RawQuery != "" {
				http.Error(w, "forbidden", 403)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 32768)
			if r.ParseForm() != nil {
				http.Error(w, "invalid form", 400)
				return
			}
			switch strings.TrimPrefix(r.URL.Path, s.Path()) {
			case "limits":
                c,e:=limits.Decode([]byte(r.PostForm.Get("limits_json")));if e==nil{e=limits.Save(c)};if e!=nil{s.page(w,r,"Settings not saved: "+e.Error());return};s.page(w,r,"Local settings saved. Reconnect affected connections to apply.")
            case "login":
				s.login(w, r)
			case "logout":
				s.transports.stopAll()
				s.tests = map[string]string{}
				s.resetNative()
				s.access = ""
				s.refresh = ""
				s.expires = time.Time{}
				s.user = management.User{}
				s.closeLogins()
				http.Redirect(w, r, s.Path(), 303)
			case "native_login":
				s.nativeLogin(w, r)
			case "connect", "disconnect", "reconnect", "test", "save_key", "cancel_approval", "start", "forget":
				s.transportAction(w, r, strings.TrimPrefix(r.URL.Path, s.Path()))
			case "edit":
				s.editProject(w, r)
			case "delete":
				s.deleteProject(w, r)
			case "add":
				s.add(w, r)
			default:
				http.NotFound(w, r)
			}
		default:
			http.NotFound(w, r)
		}
	})
}
func (s *Session) login(w http.ResponseWriter, r *http.Request) {
	base := strings.TrimSpace(r.Form.Get("server"))
	if !management.CanonicalBase(base) {
		diagnostic.Local("component=desktop event=operation_failed reason=invalid_server")
		s.page(w, r, "Enter an HTTPS server domain without a path.")
		return
	}
	s.transports.stopAll()
	s.tests = map[string]string{}
	s.resetNative()
	s.base = base
	s.access = ""
	s.refresh = ""
	s.user = management.User{}
	state, verifier := s.startLogin(base)
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{"client_id": {"yakrelay-desktop"}, "response_type": {"code"}, "scope": {"openid"}, "redirect_uri": {Callback}, "state": {state}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}}
	target := base + "/auth/realms/yakrelay/protocol/openid-connect/auth?" + q.Encode()
	// A cross-origin form redirect may be blocked by Chromium's form-action
	// policy. Use a separate, nonce-protected top-level navigation document.
	nonce := random()
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+nonce+"'; form-action 'none'; base-uri 'none'; frame-ancestors 'none'")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = loginHandoff.Execute(w, struct{ Nonce, Target string }{nonce, target})
}

var loginHandoff = template.Must(template.New("handoff").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><title>YakRelay · Sign in</title><p>Opening your server sign-in page...</p><p><a href="{{.Target}}" rel="noreferrer">Continue to sign in</a></p><script nonce="{{.Nonce}}">location.replace({{.Target}});</script></html>`))

// startLogin adds a sign-in attempt without cancelling one open in another tab.
func (s *Session) startLogin(base string) (state, verifier string) {
	now := time.Now()
	for k, p := range s.logins {
		if now.After(p.until) {
			s.finishLogin(k)
		}
	}
	for len(s.logins) >= maxPendingLogins {
		oldest := ""
		for k, p := range s.logins {
			if oldest == "" || p.until.Before(s.logins[oldest].until) {
				oldest = k
			}
		}
		s.finishLogin(oldest)
	}
	state, verifier = random(), random()
	s.logins[state] = pendingLogin{verifier: verifier, base: base, until: now.Add(loginLifetime)}
	return state, verifier
}

// finishLogin makes a state unusable. It is remembered only to explain a repeat.
func (s *Session) finishLogin(state string) {
	delete(s.logins, state)
	for k, at := range s.finishedLogins {
		if time.Since(at) > loginLifetime {
			delete(s.finishedLogins, k)
		}
	}
	if len(s.finishedLogins) < 64 {
		s.finishedLogins[state] = time.Now()
	}
}
func (s *Session) closeLogins() {
	for state := range s.logins {
		s.finishLogin(state)
	}
}

// loginRejected never reveals the dashboard address: the caller proved nothing.
func (s *Session) loginRejected(w http.ResponseWriter, state string, expired bool) {
	reason, message := "unknown_state", "This sign-in was not started by the YakRelay client that is running now. The client may have been restarted, or this link may belong to another computer."
	if state == "" {
		reason = "missing_state"
	} else if expired {
		reason, message = "expired_state", "This sign-in took more than 30 minutes and expired."
	} else if _, ok := s.finishedLogins[state]; ok {
		reason, message = "finished_state", "This sign-in link was already used or replaced. You may already be signed in."
	}
	diagnostic.Local("component=desktop event=operation_failed reason=login_" + reason)
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	_ = loginStopped.Execute(w, message)
}

var loginStopped = template.Must(template.New("stopped").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><title>YakRelay · Sign-in not completed</title><h1>Sign-in not completed</h1><p>{{.}}</p><p>Open YakRelay from its icon near the clock. If you are not signed in, select Sign in through server again.</p></html>`))

func (s *Session) callback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	state := q.Get("state")
	login, ok := s.logins[state]
	expired := ok && time.Now().After(login.until)
	if ok {
		s.finishLogin(state) // One use only, whatever happens next.
	}
	if !ok || expired {
		s.loginRejected(w, state, expired)
		return
	}
	verifier := login.verifier
	s.base = login.base
	issuer := s.base + "/auth/realms/yakrelay"
	if q.Get("error") != "" || q.Get("code") == "" || q.Get("iss") != "" && q.Get("iss") != issuer {
		diagnostic.Local("component=desktop event=operation_failed reason=identity_exchange_failed")
		s.page(w, r, "Login failed. Please sign in again.")
		return
	}
	data := url.Values{"client_id": {"yakrelay-desktop"}, "grant_type": {"authorization_code"}, "redirect_uri": {Callback}, "code": {q.Get("code")}, "code_verifier": {verifier}}
	req, e := http.NewRequestWithContext(r.Context(), "POST", issuer+"/protocol/openid-connect/token", strings.NewReader(data.Encode()))
	if e != nil {
		diagnostic.Local("component=desktop event=operation_failed reason=identity_response_invalid")
		s.page(w, r, "Login failed.")
		return
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var token struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Expires int    `json:"expires_in"`
		Type    string `json:"token_type"`
	}
	if e = s.do(req, &token); e != nil || token.Access == "" || token.Expires < 1 || token.Expires > 86400 || !strings.EqualFold(token.Type, "Bearer") {
		diagnostic.Local("component=desktop event=operation_failed reason=identity_rejected")
		s.page(w, r, "The server rejected login.")
		return
	}
	s.access = token.Access
	s.refresh = token.Refresh
	s.expires = time.Now().Add(time.Duration(token.Expires) * time.Second)
	if e = s.api(r.Context(), "GET", "/api/v1/me", nil, &s.user); e != nil {
		s.access = ""
		s.refresh = ""
		s.user = management.User{}
		reason, message := accountFailure(e)
		diagnostic.Local("component=desktop event=operation_failed reason=" + reason)
		s.page(w, r, message)
		return
	}
	s.closeLogins() // Another open tab must not replace this account.
	http.Redirect(w, r, s.Path(), 303)
}

// httpStatusError keeps the status so that a failure can name the step that stopped.
type httpStatusError int

func (e httpStatusError) Error() string { return fmt.Sprintf("server returned HTTP %d", int(e)) }

// accountFailure explains a failure after the server accepted the password.
// Signing in again cannot fix any of these.
func accountFailure(err error) (reason, message string) {
	const passed = "Your sign-in was accepted, but the dashboard could not open. "
	var status httpStatusError
	if !errors.As(err, &status) {
		return "account_no_answer", passed + "The YakRelay server did not answer. Check the internet connection and try again."
	}
	switch status {
	case http.StatusUnauthorized:
		return "account_token_rejected", passed + "The YakRelay server did not accept the sign-in (HTTP 401). Contact the server owner."
	case http.StatusForbidden:
		return "account_not_provisioned", passed + "This user has no YakRelay account yet (HTTP 403). Contact the server owner."
	case http.StatusServiceUnavailable:
		return "account_blocked_or_unavailable", passed + "The YakRelay server is unavailable or does not allow connections from this network (HTTP 503). Contact the server owner."
	}
	return "account_unavailable", passed + fmt.Sprintf("The YakRelay server returned an error (HTTP %d). Contact the server owner.", int(status))
}
func (s *Session) do(req *http.Request, v any) error {
	resp, e := s.client.Do(req)
	if e != nil {
		return fmt.Errorf("server unavailable")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return httpStatusError(resp.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, 1048577))
	if e != nil || len(b) > 1048576 || json.Unmarshal(b, v) != nil {
		return fmt.Errorf("invalid server response")
	}
	return nil
}
func (s *Session) api(ctx context.Context, method, path string, body io.Reader, v any) error {
	access, err := s.accessTokenLocked(ctx)
	if err != nil {
		s.transports.stopAll()
		s.access = ""
		s.refresh = ""
		s.user = management.User{}
		s.resetNative()
		return err
	}
	req, e := http.NewRequestWithContext(ctx, method, s.base+path, body)
	if e != nil {
		return e
	}
	req.Header.Set("Authorization", "Bearer "+access)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return s.do(req, v)
}

// accessTokenLocked is called with Session.mu held. The refresh token is kept
// only in this process and is never sent to the MCP origin or SSH transport.
func (s *Session) accessTokenLocked(ctx context.Context) (string, error) {
	if s.access == "" {
		return "", fmt.Errorf("sign in again")
	}
	if time.Until(s.expires) > 30*time.Second {
		return s.access, nil
	}
	if s.refresh == "" {
		return "", fmt.Errorf("sign in again")
	}
	data := url.Values{"client_id": {"yakrelay-desktop"}, "grant_type": {"refresh_token"}, "refresh_token": {s.refresh}}
	req, err := http.NewRequestWithContext(ctx, "POST", s.base+"/auth/realms/yakrelay/protocol/openid-connect/token", strings.NewReader(data.Encode()))
	if err != nil {
		return "", fmt.Errorf("sign in again")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var token struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Expires int    `json:"expires_in"`
		Type    string `json:"token_type"`
	}
	if err = s.do(req, &token); err != nil || token.Access == "" || token.Expires < 1 || token.Expires > 86400 || !strings.EqualFold(token.Type, "Bearer") {
		return "", fmt.Errorf("sign in again")
	}
	s.access = token.Access
	if token.Refresh != "" {
		s.refresh = token.Refresh
	}
	s.expires = time.Now().Add(time.Duration(token.Expires) * time.Second)
	return s.access, nil
}
func (s *Session) add(w http.ResponseWriter, r *http.Request) {
	name := strings.ToLower(strings.TrimSpace(r.PostForm.Get("name")))
	o, bearer, err := applicationLink(strings.TrimSpace(r.PostForm.Get("local_url")))
	if err != nil || (name != "" && !management.ValidSlug(name)) {
		s.page(w, r, "Paste a local HTTP MCP address with a port. Optional names can use letters, digits and hyphens. Only token or access_token bearer parameters are supported.")
		return
	}
	var projects []management.Project
	if err = s.api(r.Context(), "GET", "/api/v1/projects", nil, &projects); err != nil {
		s.page(w, r, "Could not check existing connections. Sign in to YakRelay and try again.")
		return
	}
	var p management.Project
	for _, item := range projects {
		if name != "" && item.Slug == name && item.LocalURL != o.URL {
			s.page(w, r, "That name belongs to a different address. Select a different name.")
			return
		}
		if item.LocalURL == o.URL && (name == "" || name == item.Slug) {
			if p.Slug != "" {
				s.page(w, r, "More than one connection uses this address. Enter its URL name under Optional name to select one.")
				return
			}
			p = item
		}
	}
	if p.Slug == "" {
		if name == "" {
			hash := sha256.Sum256([]byte(s.base + "|" + s.user.Slug + "|" + o.URL))
			name = fmt.Sprintf("app-%x", hash[:6])
		}
		b, _ := json.Marshal(map[string]string{"name": name, "local_url": o.URL})
		if err = s.api(r.Context(), "POST", "/api/v1/projects", strings.NewReader(string(b)), &p); err != nil {
			s.page(w, r, "Could not reserve the application address. "+err.Error())
			return
		}
	}
	if p.LocalURL != o.URL || !management.ValidRevision(p.Revision) || !management.ValidSlug(p.Slug) || (name != "" && name != p.Slug) {
		s.page(w, r, "The saved address changed. Review it before connecting.")
		return
	}
	r.PostForm = url.Values{"slug": {p.Slug}, "revision": {p.Revision}, "auto": {"yes"}, "native_token": {bearer}}
	r.Form = r.PostForm
	s.connectApplication(w, r, "connect", o.URL)
}

// Strip explicit bearer parameters before reservation, display or logging.
// Never send an opaque query to the relay or infer credentials from a path.
func applicationLink(raw string) (origin.Origin, string, error) {
	endpoint, query, hasQuery := strings.Cut(raw, "?")
	o, err := origin.Parse(endpoint)
	if err != nil || !allowedLocalApplication(o.URL) || strings.Contains(raw, "#") {
		return origin.Origin{}, "", errNative
	}
	if !hasQuery {
		return o, "", nil
	}
	if strings.Contains(query, "&") {
		return origin.Origin{}, "", errNative
	}
	q, err := url.ParseQuery(query)
	if err != nil || len(q) != 1 {
		return origin.Origin{}, "", errNative
	}
	values := q["access_token"]
	if len(values) == 0 {
		values = q["token"]
	}
	if len(values) != 1 || len(values[0]) == 0 || len(values[0]) > 8192 || strings.IndexFunc(values[0], func(r rune) bool { return r <= 32 || r >= 127 }) >= 0 {
		return origin.Origin{}, "", errNative
	}
	return o, values[0], nil
}

type view struct {
 LimitsJSON string
 LimitsError string
	Path, Base, Message, Version, Nonce, ActionSlug string
	User                                            management.User
	Projects                                        []projectView
	Logged                                          bool
}

// liveTraffic does not contact the relay, refresh credentials or inspect payloads.
func (s *Session) liveTraffic(w http.ResponseWriter, r *http.Request) {
	if site:=r.Header.Get("Sec-Fetch-Site");site!=""&&site!="same-origin"&&site!="none"{http.Error(w,"forbidden",http.StatusForbidden);return}
 w.Header().Set("Cross-Origin-Resource-Policy","same-origin")
 if s.user.Slug == "" || s.access == "" || !time.Now().Before(s.expires) || r.URL.RawQuery != "" || r.URL.ForceQuery {
		http.Error(w, "local session required", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.transports.localTraffic(s.base + "|" + s.user.Slug + "|"))
}

// liveStatus returns only read-only connection state, never credentials.
func (s *Session) liveStatus(w http.ResponseWriter, r *http.Request) {
	if _, err := s.accessTokenLocked(r.Context()); err != nil {
		http.Error(w, "sign in required", http.StatusUnauthorized)
		return
	}
	var projects []management.Project
	if err := s.api(r.Context(), "GET", "/api/v1/projects", nil, &projects); err != nil {
		http.Error(w, "status unavailable", http.StatusServiceUnavailable)
		return
	}
	type state struct {
		Slug   string `json:"slug"`
		Local  string `json:"local"`
		Remote string `json:"remote"`
		Active bool   `json:"active"`
		Native string `json:"native"`
	}
	out := make([]state, 0, len(projects))
	for _, p := range projects {
		t := s.transports.view(s.transportKey(p.Slug))
		remote := "unknown"
		if p.Connection != nil {
			remote = p.Connection.State
		}
		out = append(out, state{Slug: p.Slug, Local: t.State, Remote: remote, Active: t.Active, Native: s.nativeState(s.transportKey(p.Slug) + "|" + p.Revision)})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func (s *Session) page(w http.ResponseWriter, r *http.Request, msg string) {
	_, authErr := s.accessTokenLocked(r.Context())
	v := view{Version: buildinfo.Version, Path: s.Path(), Base: s.base, Message: msg, ActionSlug: r.PostForm.Get("slug"), User: s.user, Nonce: random(), Logged: authErr == nil}
	if c,e:=s.transports.currentLimits();e==nil{v.LimitsJSON=limits.JSON(c)}else{v.LimitsJSON=limits.JSON(limits.Default());v.LimitsError=e.Error()}
 if v.Logged {
		var projects []management.Project
		if e := s.api(r.Context(), "GET", "/api/v1/projects", nil, &projects); e != nil {
			if v.Message == "" {
				v.Message = e.Error()
			}
		} else {
			for _, p := range projects {
				key := s.transportKey(p.Slug)
				s.restoreAccess(p)
				v.Projects = append(v.Projects, projectView{Project: p, Transport: s.transports.view(key), LastTest: s.tests[key+"|"+p.Revision], NativeState: s.nativeState(key + "|" + p.Revision), NativeIssuer: s.nativePlans[key+"|"+p.Revision].Issuer, NativeOAuthReady: s.nativePlans[key+"|"+p.Revision].Register != ""})
			}
		}
	} else {
		s.transports.stopAll()
		s.access = ""
		s.refresh = ""
		s.user = management.User{}
		s.resetNative()
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'nonce-"+v.Nonce+"'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = page.Execute(w, v)
}

var page = template.Must(template.New("desktop").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>YakRelay Client</title><style>
:root{font-family:Segoe UI,system-ui,sans-serif;color:#e7edf5;background:#101827;color-scheme:dark}body{max-width:960px;margin:48px auto;padding:0 24px}header{display:flex;align-items:center;gap:14px}h1{font-size:32px;margin:0}.mark{width:46px;height:46px;background:#4ad7b0;color:#10251e;border-radius:13px;display:grid;place-items:center;font-weight:900;font-size:24px}p{color:#9eafc4;line-height:1.6}section{background:#1a2639;border:1px solid #324259;border-radius:14px;padding:24px;margin:22px 0}label{display:block;margin:14px 0 6px;font-weight:600}input{box-sizing:border-box;width:100%;padding:12px;border-radius:8px;border:1px solid #4a5d75;background:#0f1726;color:#fff;font:inherit}button{margin:16px 0 0;border:0;border-radius:8px;background:#4ad7b0;color:#10251e;padding:12px 20px;font:inherit;font-weight:700;cursor:pointer}.muted{color:#99a9bb}.warning{color:#f3cf83}code{overflow-wrap:anywhere;color:#72e3c2;font-size:14px}article{border-top:1px solid #354358;padding:16px 0}.small{font-size:13px}h2{margin-top:0;font-size:20px}details{margin-top:14px;padding:12px;border:1px solid #40536b;border-radius:8px}summary{cursor:pointer;font-weight:600}button[aria-disabled="true"]{opacity:.55;cursor:wait}.actionfeedback{padding:12px;background:#132035;border-left:4px solid #4ad7b0;border-radius:6px;line-height:1.6;white-space:pre-line}.testresult{padding:14px;background:#101827;border:1px solid #4a5d75;border-radius:8px;line-height:1.7;overflow-wrap:anywhere}.testresult strong{display:block;color:#e7edf5}.testresult p{margin:6px 0}button.secondary{background:#34465e;color:#edf4ff}button.danger{background:#8f3543;color:#fff}.projecthead{display:flex;align-items:center;justify-content:space-between;gap:12px}.status{color:#f3cf83;font-size:13px}.url{width:100%;font-family:monospace;color:#72e3c2}.live-state{display:flex;align-items:center;gap:10px;padding:12px 14px;background:#101d2d;border:1px solid #40536b;border-radius:9px;margin:12px 0}.live-dot{width:12px;height:12px;flex:none;border-radius:50%;background:#a5b3c4}.live-state[data-mode="online"] .live-dot{background:#4ad7b0}.live-state[data-mode="error"] .live-dot{background:#f3a1a1}.live-state[data-mode="busy"] .live-dot,.actionfeedback[data-feedback]:not([hidden])::before{width:15px;height:15px;border:2px solid #58748a;border-top-color:#4ad7b0;border-radius:50%;background:transparent;animation:relay-spin .8s linear infinite}.actionfeedback[data-feedback]:not([hidden])::before{content:"";display:inline-block;vertical-align:middle;margin-right:9px}@keyframes relay-spin{to{transform:rotate(360deg)}}@media(prefers-reduced-motion:reduce){.live-dot,.actionfeedback::before{animation:none!important}}[hidden]{display:none!important}*{box-sizing:border-box}body{margin:32px auto;max-width:860px;background:radial-gradient(ellipse at 12% 0,#182f41,transparent 60%),#0b1220;min-height:100vh;font:15px/1.5 "Segoe UI",system-ui,sans-serif}header{margin-bottom:22px}section,article,details{margin:0;padding:0;background:none;border:none}section{margin:12px 0;padding:17px 22px;border:1px solid #2a4056;background:#142235;border-radius:18px}h2{font-size:19px;margin:4px 0 14px}summary{padding:5px;color:#cfe0f0}summary:hover{color:#63ead0}.app{border:1px solid #30445a;background:#101c2d;border-radius:14px;margin:10px 0;overflow:hidden}.app[open]{border-color:#3a807f}.row{display:flex;gap:16px;align-items:center;list-style:none;padding:17px 20px}.row::-webkit-details-marker{display:none}.chev{font-size:22px;color:#88aec5}.app[open] .chev{transform:rotate(180deg)}.appname{min-width:0;flex:1;font-size:17px}.appname small,small{display:block;font-size:13px;color:#a0b7ca;font-weight:400;overflow-wrap:anywhere}.live-state{font-size:13px;margin:0;padding:6px 12px;border:none;background:#233449;border-radius:16px}.live-dot{width:8px;height:8px}.live-state[data-mode=online],.success{color:#8df6d4;background:#123633}.live-state[data-mode=busy]{color:#ffda99}.panel{padding:18px 20px;border-top:1px solid #283b51}.panel details{border-top:1px solid #283b51;padding:8px 0}.keybox,.notice{margin:12px 0 18px;background:#192a40;padding:16px;border-radius:12px}.keybox label{margin:0}.keybox details{margin-top:10px;padding-bottom:0}.notice{border-left:3px solid #ffcb82}.notice.success{border-color:#58eac4;background:#103531}.pair{display:flex;gap:10px;align-items:center;flex-wrap:wrap;margin:10px 0}.pair input{flex:1;min-width:190px;margin:0}.pair button{margin:0}.pair span{flex-basis:100%}input,button{border-radius:10px;padding:12px}button{cursor:pointer}button:hover{filter:brightness(1.1)}p{margin:6px 0 10px;color:#b3c6d9}.panel .small{font-size:13px}button:focus-visible,summary:focus-visible,input:focus-visible{outline:2px solid #66eacd;outline-offset:3px}@media(max-width:580px){body{padding:0 10px}section,.row,.panel{padding:12px}.row{flex-wrap:wrap;gap:8px}.appname{flex-basis:80%}.live-state{order:3}.pair button{width:100%}}</style>
<header><div class="mark">Y</div><div><h1>YakRelay</h1><span class="muted">Local client · {{.Version}} · Development preview</span> <a style="color:#72e3c2" href="{{.Path}}about">About / release history</a></div></header>
<p>Paste your local MCP link, approve access if prompted, then copy the public URL into ChatGPT.</p>
{{if and .Message (not .ActionSlug)}}<section class="warning" role="status" aria-live="polite">{{.Message}}</section>{{end}}
{{if .Logged}}<section><details><summary>Account · {{.User.Name}}</summary><p>{{.Base}} · Signed in for this session</p><form method="post" action="{{.Path}}logout"><button>Sign out locally</button></form></details></section>
<section><details><summary>＋ Add an application</summary><form method="post" action="{{.Path}}add" data-link-form target="_blank" rel="noopener" autocomplete="off"><label for="app-link">Paste the application's local MCP link</label><input id="app-link" name="local_url" required type="url" autocomplete="off" spellcheck="false" placeholder="http://127.0.0.1:8000/mcp"><details><summary>Optional name</summary><input name="name" aria-label="Optional name" maxlength="48" pattern="[A-Za-z0-9][A-Za-z0-9-]{0,47}" placeholder="my-app"></details><button>Connect application</button><p role="status" hidden>Checking access and looking for application sign-in…</p></form><p class="small">YakRelay reuses matching connections and opens supported sign-in pages automatically. Check the site before approving. A token or access_token parameter is used locally as a bearer key. Share only the public URL with ChatGPT.</p></details></section>
<section><div class="projecthead"><h2>Your applications</h2><a style="color:#72e3c2" href="{{.Path}}">Refresh</a></div>{{range .Projects}}<article {{if eq $.ActionSlug .Slug}}id="connection-result"{{end}} data-state="{{.NativeState}}" data-project="{{.Slug}}" data-origin="{{.LocalURL}}" data-transport="{{if .Connection}}{{.Connection.Transport}}{{end}}"><details class="app" {{if eq $.ActionSlug .Slug}}open{{end}}><summary class="row"><span class="appname"><b>{{.Name}}</b><small>{{.LocalURL}}</small><small data-traffic-top>Local traffic: checking…</small></span><div class="live-state" data-live data-mode="idle" role="status" aria-live="polite"><span class="live-dot" aria-hidden="true"></span><span data-live-label>Checking connection status...</span></div><span class="chev" aria-hidden="true">⌄</span></summary>
<div class="panel"><details open><summary>Live traffic · this device only</summary><p class="small" data-traffic>Waiting for local traffic statistics…</p><p class="small" data-traffic-active></p><p class="small">Body bytes only, not encrypted wire size. No contents, credentials, headers, tool names or arguments collected. Totals reset on manual connection restart or client exit.</p><div data-traffic-events class="small"></div></details>{{if .Revision}}<form method="post" rel="noopener" data-progress><input type="hidden" name="slug" value="{{.Slug}}"><input type="hidden" name="revision" value="{{.Revision}}"><input type="hidden" name="expected_url" value="{{.LocalURL}}">
<div data-wait {{if ne .NativeState "approval_pending"}}hidden{{end}} class="notice"><strong>Approve in the application</strong><p>Keep the tab open. Enter its code in the application that issued it. For YakIndex, open the tray icon near the clock → Approve MCP connection → enter the code → Approve → Yes. If the dialog was already open, reopen it. Leave the key field below empty. YakRelay will receive the token automatically.</p><button class="secondary" formaction="{{$.Path}}cancel_approval">Cancel approval</button></div>
<div data-actions {{if eq .NativeState "approval_pending"}}hidden{{end}}><button formtarget="_blank" formaction="{{$.Path}}connect" data-connect {{if or .Transport.Active (eq .NativeState "stopped")}}hidden{{end}}>Connect</button><button data-start formaction="{{$.Path}}start" {{if ne .NativeState "stopped"}}hidden{{end}}>Start</button> <button data-stop class="secondary" formaction="{{$.Path}}disconnect" {{if not .Transport.Active}}hidden{{end}}>Stop</button><small>Connect once to save verified access on this Windows account. Stop keeps it for next time.</small></div>
{{if .Connection}}{{if eq .Connection.Transport "https"}}<div class="keybox"><label for="key-{{.Slug}}">Connection key or access token</label><p class="small">Only for a permanent key or bearer token. The browser approval code belongs in the app's tray dialog.</p><div class="pair"><input id="key-{{.Slug}}" type="password" name="native_token" autocomplete="off" placeholder="Paste a key or token"><button data-save-key formaction="{{$.Path}}save_key">Save key and connect</button></div><small>Verified keys are encrypted on this PC. Use Forget saved access to remove them.</small><details><summary>Import a connection file</summary><label>Or import a connection configuration</label><input type="file" accept=".json,application/json" data-config-file><p class="small">Choose the application-provided JSON connection file. Only a key matching this endpoint is imported locally. The file is not uploaded.</p><p class="small" role="status" data-import-result></p></details></div>{{end}}{{end}}
<details><summary>Connection options</summary><button class="secondary" formaction="{{$.Path}}forget">Forget saved access</button> <label><input style="width:auto" type="checkbox" name="auto" value="yes" checked> Automatic reconnect</label><button class="secondary" formtarget="_blank" formaction="{{$.Path}}reconnect" data-retry>Reconnect</button> <button class="secondary" formaction="{{$.Path}}test">Test connection</button></details>
<p class="actionfeedback" data-feedback role="status" aria-live="polite" hidden></p></form>{{if and $.Message (eq $.ActionSlug .Slug)}}<p class="actionfeedback" role="status">{{$.Message}}</p>{{end}}
<div data-share hidden class="notice success"><strong>Connection successful</strong><p>Copy this URL to ChatGPT and approve access there.</p><div class="pair"><input class="url" readonly value="{{.PublicURL}}" aria-label="Reserved public MCP URL"><button type="button" class="secondary" data-copy {{if .Connection}}{{if eq .Connection.Transport "https"}}{{if or (ne .NativeState "ready") (ne .Connection.State "dynamic_connected") (not .Transport.Active)}}disabled{{end}}{{end}}{{end}}>Copy URL</button><span class="small" aria-live="polite" data-copy-result></span></div></div>
<details><summary>Diagnostics</summary><span class="status" data-server-label>{{if .Connection}}{{if eq .Connection.State "dynamic_ready"}}Relay address reserved{{else if eq .Connection.State "dynamic_connected"}}Relay connected{{else if eq .Connection.State "binding_mismatch"}}Binding mismatch · not published{{else if eq .Connection.State "approval_required"}}Approval required · not published{{else if eq .Connection.State "private_tls_verified"}}Private TLS verified · public OAuth unverified{{else}}Approved · private tunnel offline{{end}}{{else}}Pending transport · server update required{{end}}</span><p data-lifecycle>{{.Transport.State}}</p>{{if .LastTest}}<div class="testresult" role="status"><strong>Last connection check</strong><p>{{.LastTest}}</p></div>{{end}}</details><details><summary>View logs</summary>{{range .Transport.Logs}}<p class="small">{{.}}</p>{{else}}<p class="small">No owned connection events in this session.</p>{{end}}</details><details><summary>Edit application connection</summary><form method="post" action="{{$.Path}}edit"><input type="hidden" name="old_slug" value="{{.Slug}}"><input type="hidden" name="revision" value="{{.Revision}}"><label>Display name</label><input name="name" required maxlength="80" value="{{.Name}}"><label>Public URL name (slug)</label><input name="slug" required maxlength="48" pattern="[a-z0-9][a-z0-9-]{0,47}" value="{{.Slug}}"><label>Local MCP URL</label><input name="local_url" required value="{{.LocalURL}}"><p class="small">Changing the URL name changes your public address. Changing either address invalidates the previous route approval. A display name change keeps the address.</p><button>Save changes</button></form></details><details><summary>Remove application connection</summary><form method="post" action="{{$.Path}}delete"><input type="hidden" name="slug" value="{{.Slug}}"><input type="hidden" name="revision" value="{{.Revision}}"><p class="warning">Remove the server reservation, not the local application or its files. Owned local connection is stopped before deletion; external streams are not adopted. Type {{.Slug}} to confirm.</p><input name="confirm" required autocomplete="off" placeholder="{{.Slug}}" aria-label="Type project URL name to confirm"><button class="danger">Delete reservation</button></form></details>{{else}}<p class="warning">Update the server and migrate the project database to enable editing.</p>{{end}}</div></details></article>{{else}}<p>No applications added yet.</p>{{end}}</section>
{{else}}<section><h2>Connect to your server</h2><form method="post" action="{{.Path}}login"><label>YakRelay server</label><input name="server" type="url" required value="{{.Base}}"><button>Sign in through server</button></form><p>Sign in using the server's account page. No password is stored here. Sign-in requires an enabled central API and identity provider.</p></section>{{end}}
<section><details><summary>Local limits and performance</summary><p>All values are device-owned. Zero disables optional limits; request size and concurrency remain subject to the current relay wire protocol. Reconnect to apply. Authentication and destination checks are never disabled here.</p>{{if .LimitsError}}<p class="warning">{{.LimitsError}}</p>{{end}}<form method="post" action="{{.Path}}limits"><label for="limits-json">Local settings (JSON)</label><textarea id="limits-json" name="limits_json" rows="17" style="box-sizing:border-box;width:100%;font:14px monospace;background:#0f1726;color:#fff;border:1px solid #4a5d75;padding:12px" required>{{.LimitsJSON}}</textarea><button>Save local settings</button></form></details></section><section><details><summary>Service status</summary><p class="small">Persistent diagnostics: YakRelayClient/logs/operations.log in your local application data. Logs rotate automatically and exclude credentials.</p><p>Local management UI: running</p><p class="warning">HTTPS tunneling uses your signed-in account and saved endpoint; no SSH setup is needed. Older SSH pilot bindings are supported. Public MCP requires separate OAuth acceptance. External MCP services and FRP processes are not adopted or stopped.</p><p class="small">Windows transport security: if FRProxy is blocked, keep antivirus enabled. The installed release includes check-windows-transport-security.ps1 and WINDOWS_TRANSPORT_SECURITY.md for read-only diagnosis and vendor review. A reserved address is not an active tunnel.</p><p class="small">Use the YakRelay tray menu to open this page or stop the client.</p></details></section><script nonce="{{.Nonce}}">const linkForm=document.querySelector("[data-link-form]");if(linkForm){linkForm.addEventListener("submit",function(e){setTimeout(()=>{delete this.dataset.running;this.querySelector("button").disabled=false;this.querySelector("[role=status]").hidden=true;},2500);if(this.dataset.running){e.preventDefault();return;}this.dataset.running="1";this.querySelector("button").disabled=true;this.querySelector("[role=status]").hidden=false;});}document.querySelectorAll("form[data-progress]").forEach(function(f){const field=f.querySelector("[name=native_token]"),save=f.querySelector("[data-save-key]");if(field&&save)field.addEventListener("keydown",function(e){if(e.key==="Enter"&&!e.isComposing){e.preventDefault();f.requestSubmit(save);}});f.addEventListener("submit",function(e){if(e.submitter&&e.submitter.formTarget==="_blank"){const feedback=f.querySelector("[data-feedback]");feedback.hidden=false;feedback.textContent="Check the new tab for the result. This dashboard updates automatically.";return;}if(f.dataset.running==="1"){e.preventDefault();return;}f.dataset.running="1";const b=e.submitter;const out=f.querySelector("[data-feedback]");out.hidden=false;out.textContent=(b?b.textContent.trim():"Request")+" in progress. Waiting for the actual result...";const live=f.closest("[data-project]").querySelector("[data-live]");live.dataset.mode="busy";live.querySelector("[data-live-label]").textContent="Working...";f.querySelectorAll("button").forEach(function(x){x.setAttribute("aria-disabled","true");});});});document.querySelectorAll("[data-config-file]").forEach(function(input){input.addEventListener("change",async function(){const card=input.closest("[data-project]"),out=card.querySelector("[data-import-result]"),field=card.querySelector("[name=native_token]");try{const file=input.files[0];if(!file||file.size>262144)throw Error("invalid");const config=JSON.parse(await file.text());const endpoint=new URL(card.dataset.origin);const entries=[];if(config&&typeof config==="object"){entries.push(config);if(config.mcpServers&&typeof config.mcpServers==="object")entries.push(...Object.values(config.mcpServers));if(config.servers&&typeof config.servers==="object")entries.push(...Object.values(config.servers));}const matches=new Set();for(const item of entries){if(!item||typeof item!=="object")continue;let same=false;try{const u=new URL(item.url||item.endpoint||"");if(u.hostname==="localhost")u.hostname="127.0.0.1";same=u.href===endpoint.href;}catch(e){}const h=item.headers;if(same&&h&&typeof h==="object"){for(const [name,value] of Object.entries(h)){if(name.toLowerCase()==="authorization"&&typeof value==="string"&&/^Bearer +/i.test(value))matches.add(value.replace(/^Bearer +/i,"").trim());}}if(same&&typeof item.token==="string")matches.add(item.token.trim());if(item===config&&!item.url&&!item.endpoint&&String(item.port)===endpoint.port&&typeof item.token==="string")matches.add(item.token.trim());}if(matches.size!==1)throw Error("ambiguous");const key=Array.from(matches)[0];if(!key||key.length>8192||/[\r\n]/.test(key)||key.includes("${")||key.includes("$(")||key.includes(String.fromCharCode(123,123)))throw Error("invalid key");field.value=key;out.textContent="Connection key imported. Select Save key and connect.";}catch(e){field.value="";out.textContent="No single matching connection key found. Choose the application connection file or paste its key.";}finally{input.value="";}});});document.querySelectorAll("[data-copy]").forEach(function(b){b.addEventListener("click",async function(){const input=b.previousElementSibling,out=b.nextElementSibling;try{await navigator.clipboard.writeText(input.value);out.textContent=" Copied";}catch(e){input.focus();input.select();out.textContent=document.execCommand("copy")?" Copied":" Select and copy the URL manually";}});});const selected=document.getElementById("connection-result");document.querySelectorAll('[data-state="approval_pending"] .app').forEach(x=>x.open=true);if(selected){selected.scrollIntoView({block:"start"});const key=selected.querySelector("details[open] input[name=native_token]");if(key)key.focus({preventScroll:true});}const cards=Array.from(document.querySelectorAll("[data-project]"));let polling=false;function updateCard(card,mode,label){const el=card.querySelector("[data-live]");el.dataset.mode=mode;const t=el.querySelector("[data-live-label]");if(t.textContent!==label)t.textContent=label;}async function poll(){if(polling||(!cards.length&&!linkForm)||document.hidden)return;polling=true;try{const res=await fetch({{$.Path}}+"status",{cache:"no-store",credentials:"same-origin"});if(!res.ok)throw Error("status unavailable");const rows=await res.json();if(rows.length!==cards.length&&!document.querySelector("form[data-progress][data-running]")){location.replace({{$.Path}});return;}for(const card of cards){if(card.querySelector("form[data-progress][data-running='1']"))continue;const s=rows.find(x=>x.slug===card.dataset.project);if(!s){const copy=card.querySelector("[data-copy]");if(copy&&card.dataset.transport==="https")copy.disabled=true;const panel=card.querySelector("[data-share]");if(panel)panel.hidden=true;updateCard(card,"error","Application status unavailable");continue;}const copy=card.querySelector("[data-copy]");if(copy&&card.dataset.transport==="https")copy.disabled=!(s.native==="ready"&&s.active&&s.remote==="dynamic_connected");const remoteLabels={dynamic_ready:"Relay address reserved",dynamic_connected:"Relay connected",private_tls_verified:"Private TLS verified - public OAuth unverified",binding_mismatch:"Binding mismatch - not published",approval_required:"Approval required - not published"};card.querySelector("[data-server-label]").textContent=remoteLabels[s.remote]||"Private tunnel not verified";const lc=card.querySelector("[data-lifecycle]");if(lc)lc.textContent="Local lifecycle: "+s.local+(s.active?" (owned process)":"");const pending=s.native==="approval_pending",ready=s.native==="ready"&&s.active&&s.remote==="dynamic_connected"&&!["starting","checking","reconnecting","offline"].includes(s.local);const toggle=(selector,show)=>{const el=card.querySelector(selector);if(el)el.hidden=!show;};toggle("[data-wait]",pending);toggle("[data-actions]",!pending);toggle("[data-retry]",!pending);toggle("[data-share]",ready||s.remote==="private_tls_verified");const canStart=!s.active&&(s.native==="stopped"||s.native==="ready");toggle("[data-connect]",!s.active&&!canStart);toggle("[data-start]",canStart);toggle("[data-stop]",s.active);if(s.native!==card.dataset.state){if(card.dataset.state==="approval_pending"){card.querySelectorAll(".actionfeedback").forEach(el=>el.hidden=true);const field=card.querySelector("[name=native_token]");if(field)field.value="";}card.dataset.state=s.native;if(pending||ready||s.native==="key_required")card.querySelector(".app").open=true;const note=card.querySelector("[data-feedback]");if(note)note.hidden=true;}if(s.native==="approval_expired"){updateCard(card,"error","Approval timed out · select Connect again");}else if(canStart){updateCard(card,"idle","Stopped · ready to start");}else if(pending){updateCard(card,"busy","Awaiting approval");}else if(s.native==="reauth_required"){updateCard(card,"error","Application sign-in needs renewal - select Connect");}else if(s.native==="key_required"){updateCard(card,"error","Key required");}else if(s.native==="access_denied"){updateCard(card,"error","Access denied · check the key and permissions in the application");}else if(s.native==="oauth_ready"){updateCard(card,"idle","Select Connect to sign in");}else if(s.native==="unavailable"){updateCard(card,"error","Local MCP not verified - check application");}else if(s.active&&["starting","checking","reconnecting","offline"].includes(s.local)){updateCard(card,"busy",s.local==="reconnecting"?"Reconnecting to relay...":"Connecting - waiting for relay...");}else if(s.active&&["dynamic_connected","private_tls_verified"].includes(s.remote)){updateCard(card,s.native==="ready"?"online":"busy",s.native==="ready"?"Connected to relay":"Tunnel connected - local application not verified");}else if(s.active){updateCard(card,"busy","Waiting for server confirmation...");}else if(s.local==="offline"||s.local==="approval_required"){updateCard(card,"error","Connection stopped - check logs");}else{updateCard(card,"idle","Disconnected");}}}catch(e){for(const card of cards){const copy=card.querySelector("[data-copy]");if(copy&&card.dataset.transport==="https")copy.disabled=true;const share=card.querySelector("[data-share]");if(share)share.hidden=true;if(!card.querySelector("form[data-progress][data-running='1']"))updateCard(card,"error","Live status unavailable - refresh or sign in again");}}finally{polling=false;}}poll();setInterval(poll,3000);let trafficPolling=false;const trafficPrevious=new Map();async function pollTraffic(){if(trafficPolling||document.hidden||!cards.length)return;trafficPolling=true;try{const response=await fetch({{$.Path}}+"traffic",{cache:"no-store",credentials:"same-origin"});if(!response.ok)throw Error("unavailable");const rows=await response.json(),now=performance.now();for(const card of cards){const slug=card.dataset.project,t=Object.hasOwn(rows,slug)?rows[slug]:null,summary=card.querySelector("[data-traffic]"),top=card.querySelector("[data-traffic-top]"),active=card.querySelector("[data-traffic-active]"),events=card.querySelector("[data-traffic-events]");if(!summary||!events)continue;events.replaceChildren();active.textContent="";if(!t){trafficPrevious.delete(slug);summary.textContent="No owned connection in this client session.";top.textContent="Local traffic: no owned connection";continue;}const prior=trafficPrevious.get(slug),elapsed=prior?(now-prior.now)/1000:0,valid=elapsed>0&&t.received>=prior.received&&t.sent>=prior.sent&&t.requests>=prior.requests,rx=valid?Math.round((t.received-prior.received)/elapsed):null,tx=valid?Math.round((t.sent-prior.sent)/elapsed):null;trafficPrevious.set(slug,{now,received:t.received,sent:t.sent,requests:t.requests});const rate=rx===null?"":" · In "+rx.toLocaleString()+" / out "+tx.toLocaleString()+" B/s";top.textContent="Local traffic: "+t.active+" active"+rate;summary.textContent="Active requests: "+t.active+" · Total: "+t.requests+" · Received: "+t.received.toLocaleString()+" B · Sent: "+t.sent.toLocaleString()+" B"+rate;active.textContent="In progress: "+(Object.entries(t.operations||{}).map(([op,count])=>op+" ("+count+")").join(", ")||"none");for(const e of (t.recent||[]).slice().reverse()){const p=document.createElement("p");p.textContent=e.at+" · "+e.method+" "+e.operation+" · "+(e.status||"No response status")+" · "+e.received+" B in / "+e.sent+" B out · "+e.duration_ms+" ms";events.append(p);}}}catch(e){trafficPrevious.clear();for(const card of cards){const summary=card.querySelector("[data-traffic]"),top=card.querySelector("[data-traffic-top]"),active=card.querySelector("[data-traffic-active]"),events=card.querySelector("[data-traffic-events]");if(summary)summary.textContent="Local traffic status unavailable.";if(top)top.textContent="Local traffic: unavailable";if(active)active.textContent="";if(events)events.replaceChildren();}}finally{trafficPolling=false;}}pollTraffic();setInterval(pollTraffic,1000);document.addEventListener("visibilitychange",poll);window.addEventListener("pageshow",function(e){if(e.persisted)location.reload();});</script></html>`))

func Serve(in io.Reader, out io.Writer) error {
	diagnostic.Local("component=desktop event=client_start")
	defer diagnostic.Local("component=desktop event=client_stop")
	// The tray must first attach the dashboard to its lifetime job. If it
	// exits before assignment, EOF prevents an uncontained listener.
	if os.Getenv("YAKRELAY_TRAY_HANDSHAKE") == "1" {
		var ready [1]byte
		if _, e := io.ReadFull(in, ready[:]); e != nil || ready[0] != 'Y' {
			return fmt.Errorf("tray lifetime handshake failed")
		}
	}
	s := New()
 s.transports.loadLimits=limits.Load
	defer s.transports.shutdown()
	ln, e := net.Listen("tcp", Address)
	if e != nil {
		return fmt.Errorf("local management port unavailable")
	}
	defer ln.Close()
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 45 * time.Second, IdleTimeout: 20 * time.Second, MaxHeaderBytes: 8192}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	fmt.Fprintln(out, s.URL())
	// The tray owns the child and closes its input to request orderly shutdown.
	stop := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, in); close(stop) }()
	select {
	case e = <-done:
		if e != http.ErrServerClosed {
			return e
		}
	case <-stop:
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if e = srv.Shutdown(ctx); e != nil {
			srv.Close()
			return e
		}
	}
	return nil
}
