package management

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

func oauthTokenError(w http.ResponseWriter, status int, reason string) {
	log.Printf("public_oauth token rejected: %s", reason)
	oauthError(w, status, reason)
}

func (o *OAuthBroker) token(w http.ResponseWriter, r *http.Request) {
	if !oauthForm(w, r) {
		return
	}
	f := r.PostForm
	if !knownClient(f.Get("client_id")) || f.Get("client_secret") != "" || r.Header.Get("Authorization") != "" {
		oauthTokenError(w, 400, "invalid_client")
		return
	}
	g, ok := o.target(r.Context(), f.Get("resource"))
	if !ok {
		oauthTokenError(w, 400, "invalid_target")
		return
	}
	g.Client = f.Get("client_id")
	access, refresh := randomOAuth(), randomOAuth()
	switch f.Get("grant_type") {
	case "authorization_code":
		code, verifier := f.Get("code"), f.Get("code_verifier")
		if !validChallenge(code) || !validVerifier(verifier) || !registeredClient(g.Client, f.Get("redirect_uri")) {
			oauthTokenError(w, 400, "invalid_grant")
			return
		}
		flow, ok := o.take(o.codes, hashOAuth(code), "", func(x oauthFlow) bool { return x.Grant == g && equalOAuth(x.Challenge, hashOAuth(verifier)) })
		if !ok || flow.Grant != g {
			oauthTokenError(w, 400, "invalid_grant")
			return
		}
		log.Printf("public_oauth flow=%s event=code_pkce_verified", flow.Trace)
		if e := o.Store.IssueOAuth(r.Context(), g, hashOAuth(access), hashOAuth(refresh)); e != nil {
			log.Printf("public_oauth flow=%s event=token_storage_failed", flow.Trace)
			oauthTokenError(w, 503, "temporarily_unavailable")
			return
		}
		log.Printf("public_oauth flow=%s event=token_issued", flow.Trace)
	case "refresh_token":
		if !validChallenge(f.Get("refresh_token")) || f.Get("scope") != "" && f.Get("scope") != OAuthScope {
			oauthTokenError(w, 400, "invalid_grant")
			return
		}
		if e := o.Store.RotateOAuth(r.Context(), hashOAuth(f.Get("refresh_token")), g, hashOAuth(access), hashOAuth(refresh)); e != nil {
			oauthTokenError(w, 400, "invalid_grant")
			return
		}
	default:
		oauthTokenError(w, 400, "unsupported_grant_type")
		return
	}
	log.Print("public_oauth token issued")
	send(w, 200, map[string]any{"access_token": access, "token_type": "Bearer", "expires_in": 600, "refresh_token": refresh, "scope": OAuthScope})
}
func (o *OAuthBroker) revoke(w http.ResponseWriter, r *http.Request) {
	if !oauthForm(w, r) {
		return
	}
	if !knownClient(r.PostForm.Get("client_id")) {
		oauthError(w, 400, "invalid_client")
		return
	}
	if t := r.PostForm.Get("token"); validChallenge(t) {
		if e := o.Store.RevokeOAuth(r.Context(), hashOAuth(t), r.PostForm.Get("client_id")); e != nil {
			oauthError(w, 503, "temporarily_unavailable")
			return
		}
	}
	w.WriteHeader(200)
}
func (o *OAuthBroker) forward(w http.ResponseWriter, r *http.Request) {
	u, p, ok := o.route(r.URL.Path)
	if !ok || r.URL.RawQuery != "" || r.Header.Get("Origin") != "" || r.Header.Get("Cookie") != "" {
		http.NotFound(w, r)
		return
	}
	if r.Method != "GET" && r.Method != "POST" && r.Method != "DELETE" {
		w.Header().Set("Allow", "GET, POST, DELETE")
		http.Error(w, "method not allowed", 405)
		return
	}
	g, ok := o.target(r.Context(), o.resource(u, p))
	if !ok {
		http.NotFound(w, r)
		return
	}
	reject := func() {
		w.Header().Set("WWW-Authenticate", fmt.Sprintf("Bearer resource_metadata=%q, scope=%q", o.Base+"/.well-known/oauth-protected-resource"+r.URL.Path, OAuthScope))
		http.Error(w, "MCP authorization required", 401)
	}
	a := r.Header.Values("Authorization")
	if len(a) != 1 || !strings.HasPrefix(a[0], "Bearer ") || !validChallenge(strings.TrimPrefix(a[0], "Bearer ")) {
		reject()
		return
	}
	granted, e := o.Store.AccessOAuth(r.Context(), hashOAuth(strings.TrimPrefix(a[0], "Bearer ")))
	g.Client = granted.Client
	if e != nil || !knownClient(granted.Client) || granted != g {
		reject()
		return
	}
	w, r, done := recordUsage(w, r, g)
	defer done()
	if !o.online(g) {
		log.Print("public_oauth event=mcp_tunnel_offline")
		http.Error(w, "Project device disconnected", 503)
		return
	}
	log.Printf("public_oauth event=mcp_access_verified project=%s", g.Project)
	upstream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o.Hub.Forward(w, r, reverseKey(g.Subject, g.Project), g.Revision)
	})
	if r.Header.Get("Mcp-Protocol-Version") == "2026-07-28" && o.Modern != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 22*time.Second)
		defer cancel()
		o.Modern(w, r.WithContext(ctx), upstream, r.URL.Path, "")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 22*time.Second)
	defer cancel()
	upstream.ServeHTTP(w, r.WithContext(ctx))
}
