package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/MellowYAK/YakRelay/internal/management"
	"github.com/MellowYAK/YakRelay/internal/mcpedge"
	"github.com/MellowYAK/YakRelay/internal/pilot"
	"github.com/MellowYAK/YakRelay/internal/reverse"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

type managementConfig struct {
	OAuthBrokerSecretFile string `json:"oauth_broker_secret_file,omitempty"`
	DynamicTransport      bool   `json:"dynamic_transport,omitempty"`
	PublicBase            string `json:"public_base"`
	Issuer                string `json:"issuer"`
	DSNFile               string `json:"dsn_file"`
	SecretFile            string `json:"secret_file"`
	ConnectionRegistry    string `json:"connection_registry,omitempty"`
	ConnectionRevision    string `json:"connection_revision,omitempty"`
	ConnectionSSHAccount  string `json:"connection_ssh_account,omitempty"`
	ConnectionBridgeFile  string `json:"connection_bridge_file,omitempty"`
	Listen                string `json:"listen"`
}

func loadManagement(path string) (managementConfig, error) {
	var c managementConfig
	f, e := os.Open(path)
	if e != nil {
		return c, e
	}
	defer f.Close()
	d := json.NewDecoder(io.LimitReader(f, 16385))
	d.DisallowUnknownFields()
	if e = d.Decode(&c); e != nil {
		return c, e
	}
	var x any
	if d.Decode(&x) != io.EOF {
		return c, fmt.Errorf("trailing config")
	}
	if !management.CanonicalBase(c.PublicBase) || c.Issuer != c.PublicBase+"/auth/realms/yakrelay" {
		return c, fmt.Errorf("invalid public base or issuer")
	}
	if _, e = localListen(c.Listen); e != nil {
		return c, e
	}
	return c, nil
}
func readPrivate(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 8193))
	if e != nil || len(b) > 8192 || strings.TrimSpace(string(b)) == "" {
		return "", fmt.Errorf("invalid private configuration file")
	}
	return strings.TrimSpace(string(b)), nil
}
func managementCommand(args []string, out, errOut io.Writer) int {
	fail := func(s string) int { fmt.Fprintln(errOut, s); return 2 }
	if len(args) < 2 {
		return fail("usage: manage migrate|serve <config> | provision <config> <OIDC-subject> <name>")
	}
	c, e := loadManagement(args[1])
	if e != nil {
		return fail("invalid management config")
	}
	dsn, e := readPrivate(c.DSNFile)
	if e != nil {
		return fail("database configuration unavailable")
	}
	db, e := management.Open(dsn)
	if e != nil {
		return fail("database configuration invalid")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	switch args[0] {
	case "migrate":
		if len(args) != 2 {
			return fail("invalid migrate arguments")
		}
		if db.Migrate(ctx) != nil {
			return fail("migration failed")
		}
		fmt.Fprintln(out, "management schema ready")
	case "provision":
		if len(args) != 4 {
			return fail("invalid provision arguments")
		}
		if db.Provision(ctx, args[2], args[3]) != nil {
			return fail("provision failed or conflicting identity")
		}
		fmt.Fprintln(out, "central account provisioned")
	case "rebind":
		if len(args) != 6 {
			return fail("usage: manage rebind <config> <subject> <project> <expected-local-url> <replacement-local-url>")
		}
		if db.Rebind(ctx, args[2], args[3], args[4], args[5]) != nil {
			return fail("reservation rebind failed or expected origin changed")
		}
		fmt.Fprintln(out, "central reservation origin updated; no endpoint published")
	case "serve":
		if len(args) != 2 {
			return fail("invalid serve arguments")
		}
		secret, e := readPrivate(c.SecretFile)
		if e != nil {
			return fail("OIDC secret unavailable")
		}
		a := management.API{Store: db, Auth: management.OIDC{Issuer: c.Issuer, ClientID: "yakrelay-management", Secret: secret, Audience: "yakrelay-management", AuthorizedParty: "yakrelay-desktop"}, Base: c.PublicBase}
		if c.ConnectionRegistry != "" || c.ConnectionRevision != "" || c.ConnectionSSHAccount != "" || c.ConnectionBridgeFile != "" {
			reg, e := pilot.Load(c.ConnectionRegistry)
			if e != nil || len(reg.Routes) != 1 {
				return fail("invalid connection approval registry")
			}
			token, e := readPrivate(c.ConnectionBridgeFile)
			if e != nil {
				return fail("connection credential unavailable")
			}
			a.Connection = &management.ConnectionApproval{Route: reg.Routes[0], Revision: c.ConnectionRevision, SSHAccount: c.ConnectionSSHAccount, BridgeToken: token}
			if a.Connection.Validate() != nil {
				return fail("invalid connection approval")
			}
		}
		if c.DynamicTransport {
			a.Dynamic = reverse.New()
			defer a.Dynamic.Close()
		}
		if c.OAuthBrokerSecretFile != "" {
			if a.Dynamic == nil {
				return fail("public OAuth requires dynamic transport")
			}
			brokerSecret, e := readPrivate(c.OAuthBrokerSecretFile)
			if e != nil {
				return fail("OAuth broker identity unavailable")
			}
			a.Public = management.NewOAuthBroker(c.PublicBase, db, a.Dynamic, management.BrokerIdentity{Base: c.PublicBase, Issuer: c.Issuer, Secret: brokerSecret})
			a.Public.Modern = mcpedge.ModernTools
		}
		ln, e := net.Listen("tcp", c.Listen)
		if e != nil {
			return fail("management listener unavailable")
		}
		defer ln.Close()
		srv := &http.Server{Handler: a.Handler(), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 25 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 32768}
		done := make(chan error, 1)
		go func() { done <- srv.Serve(ln) }()
		live, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		fmt.Fprintln(out, "Central management development API on", ln.Addr())
		select {
		case e = <-done:
			if e != http.ErrServerClosed {
				return fail("management server stopped unexpectedly")
			}
		case <-live.Done():
			shut, end := context.WithTimeout(context.Background(), 3*time.Second)
			defer end()
			if srv.Shutdown(shut) != nil {
				srv.Close()
				return fail("management shutdown failed")
			}
		}
	default:
		return fail("unknown management command")
	}
	return 0
}
