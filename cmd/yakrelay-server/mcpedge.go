package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/MellowYAK/YakRelay/internal/management"
	"github.com/MellowYAK/YakRelay/internal/mcpedge"
	"github.com/MellowYAK/YakRelay/internal/pilot"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

type mcpConfig struct {
	ResourceSecretFile string `json:"resource_secret_file,omitempty"`
	RequiredScope      string `json:"required_scope,omitempty"`
	ManagementConfig   string `json:"management_config"`
	Registry           string `json:"registry"`
	BridgeTokenFile    string `json:"bridge_token_file"`
	Listen             string `json:"listen"`
	ApprovedRevision   string `json:"approved_revision"`
	OAuthClient        string `json:"oauth_client"`
}

func mcpCommand(args []string, out, errOut io.Writer) int {
	fail := func(s string) int { fmt.Fprintln(errOut, s); return 2 }
	if len(args) != 1 {
		return fail("usage: mcp-serve <private-config>")
	}
	f, e := os.Open(args[0])
	if e != nil {
		return fail("MCP config unavailable")
	}
	defer f.Close()
	var cfg mcpConfig
	d := json.NewDecoder(io.LimitReader(f, 16385))
	d.DisallowUnknownFields()
	if d.Decode(&cfg) != nil {
		return fail("invalid MCP config")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return fail("trailing config")
	}
	addr, e := localListen(cfg.Listen)
	if e != nil || !management.ValidSlug(cfg.OAuthClient) || cfg.OAuthClient == "yakrelay-desktop" || cfg.OAuthClient == "yakrelay-management" {
		return fail("private loopback and dedicated MCP OAuth client required")
	}
	c, e := loadManagement(cfg.ManagementConfig)
	if e != nil {
		return fail("management config invalid")
	}
	reg, e := pilot.Load(cfg.Registry)
	if e != nil || len(reg.Routes) != 1 {
		return fail("exactly one approved MCP pilot route required")
	}
	token, e := readPrivate(cfg.BridgeTokenFile)
	if e != nil {
		return fail("bridge credential unavailable")
	}
	dsn, e := readPrivate(c.DSNFile)
	if e != nil {
		return fail("database configuration unavailable")
	}
	secretPath := c.SecretFile
	introspectionClient := "yakrelay-management"
	if cfg.ResourceSecretFile != "" {
		secretPath = cfg.ResourceSecretFile
		introspectionClient = c.PublicBase + reg.Routes[0].Path()
	}
	secret, e := readPrivate(secretPath)
	if e != nil {
		return fail("OIDC introspection configuration unavailable")
	}
	db, e := management.Open(dsn)
	if e != nil {
		return fail("database configuration invalid")
	}
	defer db.Close()
	a := management.OIDC{Issuer: c.Issuer, ClientID: introspectionClient, Secret: secret, Audience: c.PublicBase + reg.Routes[0].Path(), AuthorizedParty: cfg.OAuthClient, RequiredScope: cfg.RequiredScope}
	h, e := mcpedge.New(mcpedge.Config{Base: c.PublicBase, Issuer: c.Issuer, BridgeToken: token, ApprovedRevision: cfg.ApprovedRevision, RequiredScope: cfg.RequiredScope, Registry: reg, Store: db, Auth: a})
	if e != nil {
		return fail("MCP gateway configuration invalid")
	}
	ln, e := net.Listen("tcp", addr)
	if e != nil {
		return fail("MCP gateway listener unavailable")
	}
	defer ln.Close()
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 32768}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	fmt.Fprintln(out, "Private MCP OAuth gateway on", ln.Addr())
	select {
	case e = <-done:
		if e != http.ErrServerClosed {
			return fail("gateway stopped unexpectedly")
		}
	case <-ctx.Done():
		shut, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if srv.Shutdown(shut) != nil {
			srv.Close()
			return fail("shutdown timed out")
		}
	}
	return 0
}
