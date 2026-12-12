package pilot

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type ClientProxy struct {
	User        string `json:"user"`
	Project     string `json:"project"`
	AdapterPort int    `json:"adapter_port"`
	RelayPort   int    `json:"relay_port"`
}
type ClientConfig struct {
	Schema    int           `json:"schema"`
	Host      string        `json:"host"`
	Port      int           `json:"port"`
	TokenFile string        `json:"token_file"`
	CAFile    string        `json:"ca_file,omitempty"`
	Proxies   []ClientProxy `json:"proxies"`
}

var hostPattern = regexp.MustCompile("^[a-z0-9](?:[a-z0-9.-]{0,251}[a-z0-9])?$")

func LoadClientConfig(path string) (ClientConfig, error) {
	var c ClientConfig
	f, e := os.Open(path)
	if e != nil {
		return c, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 1048577))
	if e != nil || len(b) > 1048576 {
		return c, fmt.Errorf("invalid client config size")
	}
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.DisallowUnknownFields()
	if e = d.Decode(&c); e != nil {
		return c, e
	}
	var x any
	if d.Decode(&x) != io.EOF {
		return c, fmt.Errorf("trailing client config data")
	}
	return c, c.Validate()
}
func (c ClientConfig) Validate() error {
	if c.Schema != 1 || !hostPattern.MatchString(c.Host) || strings.Contains(c.Host, "..") || c.Port < 1 || c.Port > 65535 || !filepath.IsAbs(c.TokenFile) || c.CAFile != "" && !filepath.IsAbs(c.CAFile) || len(c.Proxies) == 0 || len(c.Proxies) > 128 {
		return fmt.Errorf("invalid client config")
	}
	if ip := net.ParseIP(c.Host); ip != nil && !ip.IsLoopback() {
		return fmt.Errorf("use the verified relay DNS hostname, not public IP")
	}
	ids := map[string]bool{}
	local := map[int]bool{}
	remote := map[int]bool{}
	for _, p := range c.Proxies {
		key := p.User + "/" + p.Project
		if !slugPattern.MatchString(p.User) || !slugPattern.MatchString(p.Project) || p.AdapterPort < 1 || p.AdapterPort > 65535 || p.RelayPort < 20000 || p.RelayPort > 29999 || ids[key] || local[p.AdapterPort] || remote[p.RelayPort] {
			return fmt.Errorf("invalid or duplicate approved proxy")
		}
		ids[key] = true
		local[p.AdapterPort] = true
		remote[p.RelayPort] = true
	}
	return nil
}
func auth(path string) map[string]any {
	return map[string]any{"method": "token", "additionalScopes": []string{"HeartBeats", "NewWorkConns"}, "tokenSource": map[string]any{"type": "file", "file": map[string]any{"path": path}}}
}
func WriteClientFRP(out io.Writer, c ClientConfig) error {
	if e := c.Validate(); e != nil {
		return e
	}
	tls := map[string]any{"enable": true, "serverName": c.Host, "useSystemCa": true}
	if c.CAFile != "" {
		tls["trustedCaFile"] = c.CAFile
	}
	var proxies []map[string]any
	for _, p := range c.Proxies {
		proxies = append(proxies, map[string]any{"name": fmt.Sprintf("%s-%s-%d", p.User, p.Project, p.RelayPort), "type": "tcp", "localIP": "127.0.0.1", "localPort": p.AdapterPort, "remotePort": p.RelayPort})
	}
	cfg := map[string]any{"serverAddr": c.Host, "serverPort": c.Port, "auth": auth(c.TokenFile), "transport": map[string]any{"protocol": "wss", "tls": tls}, "proxies": proxies}
	d := json.NewEncoder(out)
	d.SetIndent("", "  ")
	return d.Encode(cfg)
}

// WriteServerFRP emits a loopback-only proof configuration. Shared token auth
// is not per-device admission. Do not expose the listener through a public
// TLS proxy until the production admission hook has been implemented/tested.
func WriteServerFRP(out io.Writer, r Registry, tokenFile string, bindPort int) error {
	if e := r.Validate(); e != nil {
		return e
	}
	if len(r.Routes) == 0 || !filepath.IsAbs(tokenFile) || bindPort < 1 || bindPort > 65535 {
		return fmt.Errorf("invalid FRP pilot server config")
	}
	var ports []map[string]int
	for _, p := range r.Routes {
		if p.RelayPort == bindPort {
			return fmt.Errorf("conflicting bind port")
		}
		ports = append(ports, map[string]int{"single": p.RelayPort})
	}
	cfg := map[string]any{"bindAddr": "127.0.0.1", "bindPort": bindPort, "proxyBindAddr": "127.0.0.1", "auth": auth(tokenFile), "allowPorts": ports, "maxPortsPerClient": len(ports)}
	d := json.NewEncoder(out)
	d.SetIndent("", "  ")
	return d.Encode(cfg)
}
