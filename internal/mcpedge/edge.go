// Package mcpedge is an opt-in private MCP authorization gateway.
// It never accepts the desktop management token or forwards a cloud OAuth
// token to a native MCP origin.
package mcpedge

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/MellowYAK/YakRelay/internal/management"
	"github.com/MellowYAK/YakRelay/internal/pilot"
)

const Scope = "yakrelay.mcp.read"
const WriteScope = "yakrelay.mcp.write"

type Config struct {
	Base, Issuer, BridgeToken, ApprovedRevision, RequiredScope string
	Registry                                                   pilot.Registry
	Store                                                      management.Store
	Auth                                                       management.Authenticator
}

// The first isolated pilot has exactly one operator-approved route.
// Central reservations alone never authorize publication.
func New(c Config) (http.Handler, error) {
	if !management.CanonicalBase(c.Base) || c.Issuer != c.Base+"/auth/realms/yakrelay" || c.Store == nil || c.Auth == nil || len(c.Registry.Routes) != 1 || !management.ValidRevision(c.ApprovedRevision) {
		return nil, fmt.Errorf("invalid private MCP gateway configuration")
	}
	if err := c.Registry.Validate(); err != nil {
		return nil, err
	}
	scope := c.RequiredScope
	if scope == "" {
		scope = Scope
	}
	if scope != Scope && scope != WriteScope {
		return nil, fmt.Errorf("unsupported MCP scope")
	}
	route := c.Registry.Routes[0]
	if len(c.BridgeToken) < 32 || len(c.BridgeToken) > 1024 || strings.ContainsAny(c.BridgeToken, " \r\n\t") || fmt.Sprintf("%x", sha256.Sum256([]byte(c.BridgeToken))) != route.TokenSHA256 {
		return nil, fmt.Errorf("invalid bridge credential")
	}
	upstream, err := pilot.Handler(c.Registry)
	if err != nil {
		return nil, err
	}
	resource := c.Base + route.Path()
	metadataPath := "/.well-known/oauth-protected-resource" + route.Path()
	challenge := "Bearer resource_metadata=\"" + c.Base + metadataPath + "\", scope=\"" + scope + "\""
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.RawPath != "" || r.URL.RawQuery != "" || r.URL.ForceQuery || r.Header.Get("Origin") != "" || r.Header.Get("Upgrade") != "" {
			log.Print("MCP gateway rejected request shape")
			http.Error(w, "unsupported request", 400)
			return
		}
		if (r.URL.Path == metadataPath || r.URL.Path == "/.well-known/oauth-protected-resource") && r.Method == "GET" {
			log.Print("MCP gateway served resource metadata")
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"resource": resource, "authorization_servers": []string{c.Issuer}, "scopes_supported": []string{scope}, "bearer_methods_supported": []string{"header"}})
			return
		}
		if r.URL.Path != route.Path() {
			log.Print("MCP gateway rejected unknown route")
			http.NotFound(w, r)
			return
		}
		if r.Method != "GET" && r.Method != "POST" && r.Method != "DELETE" {
			log.Print("MCP gateway rejected method")
			w.Header().Set("Allow", "GET, POST, DELETE")
			http.Error(w, "method not allowed", 405)
			return
		}
		reject := func() {
			w.Header().Set("WWW-Authenticate", challenge)
			http.Error(w, "MCP authorization required", 401)
		}
		values := r.Header.Values("Authorization")
		if len(values) != 1 || !strings.HasPrefix(values[0], "Bearer ") || len(values[0]) < 8 || len(values[0]) > 16384 {
			log.Print("MCP gateway challenged missing bearer")
			reject()
			return
		}
		sub, e := c.Auth.Subject(r.Context(), strings.TrimPrefix(values[0], "Bearer "))
		if e != nil || sub == "" {
			log.Print("MCP gateway rejected bearer introspection")
			reject()
			return
		}
		user, e := c.Store.User(r.Context(), sub)
		if e != nil || user.Slug != route.User {
			log.Print("MCP gateway rejected project ownership")
			http.Error(w, "project access denied", 403)
			return
		}
		if !reserved(r.Context(), c.Store, sub, route, c.ApprovedRevision) {
			log.Print("MCP gateway rejected reservation binding")
			http.Error(w, "route not approved for this reservation", 403)
			return
		}
		if r.Header.Get("Mcp-Protocol-Version") == modernVersion {
			log.Print("MCP gateway translating approved modern tools request")
			modernTools(w, r, upstream, route.Path(), c.BridgeToken)
			return
		}
		// No caller-controlled authentication, cookies, forwarded headers or
		// arbitrary origin headers cross the trust boundary.
		q := r.Clone(r.Context())
		q.Header = make(http.Header)
		for _, name := range []string{"Accept", "Content-Type", "Mcp-Protocol-Version", "Mcp-Session-Id", "Last-Event-Id"} {
			for _, v := range r.Header.Values(name) {
				q.Header.Add(name, v)
			}
		}
		q.Header.Set("Authorization", "Bearer "+c.BridgeToken)
		log.Printf("MCP gateway forwarded authorized request method=%s event_stream=%t json=%t session=%t protocol=%t", r.Method, strings.Contains(r.Header.Get("Accept"), "text/event-stream"), strings.HasPrefix(r.Header.Get("Content-Type"), "application/json"), r.Header.Get("Mcp-Session-Id") != "", r.Header.Get("Mcp-Protocol-Version") != "")
		upstream.ServeHTTP(w, q)
	}), nil
}
func reserved(ctx context.Context, s management.Store, sub string, r pilot.Route, revision string) bool {
	list, e := s.List(ctx, sub)
	if e != nil {
		return false
	}
	for _, p := range list {
		if p.Slug == r.Project && p.LocalURL == r.Origin && p.Revision == revision {
			return true
		}
	}
	return false
}
