package pilot

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"strconv"
	"strings"
)

func WriteManagedClientFRP(out io.Writer, c ClientConfig, device, proof string) error {
	if e := c.Validate(); e != nil {
		return e
	}
	if len(c.Proxies) != 1 || !slugPattern.MatchString(device) || len(proof) < 32 || len(proof) > 1024 || strings.ContainsAny(proof, " \t\r\n") {
		return fmt.Errorf("invalid single-device client approval")
	}
	p := c.Proxies[0]
	name := fmt.Sprintf("%s-%s-%d", p.User, p.Project, p.RelayPort)
	if !slugPattern.MatchString(name) {
		return fmt.Errorf("proxy name too long")
	}
	tls := map[string]any{"enable": true, "serverName": c.Host, "useSystemCa": true}
	if c.CAFile != "" {
		tls["trustedCaFile"] = c.CAFile
	}
	cfg := map[string]any{"serverAddr": c.Host, "serverPort": c.Port, "user": device, "clientID": device, "loginFailExit": false, "metadatas": map[string]string{"yakrelay_device_proof": proof}, "auth": auth(c.TokenFile), "transport": map[string]any{"protocol": "wss", "tls": tls, "poolCount": 1, "heartbeatInterval": 20, "heartbeatTimeout": 60}, "proxies": []map[string]any{{"name": name, "type": "tcp", "localIP": "127.0.0.1", "localPort": p.AdapterPort, "remotePort": p.RelayPort}}}
	d := json.NewEncoder(out)
	d.SetIndent("", "  ")
	return d.Encode(cfg)
}
func WriteManagedServerFRP(out io.Writer, r Registry, tokenFile string, bindPort int, hook string) error {
	if e := r.Validate(); e != nil {
		return e
	}
	host, p, e := net.SplitHostPort(hook)
	hp, pe := strconv.Atoi(p)
	if e != nil || pe != nil || host != "127.0.0.1" || hp < 1 || hp > 65535 || len(r.Routes) != 1 || !filepath.IsAbs(tokenFile) || bindPort < 1 || bindPort > 65535 || bindPort == hp || r.Routes[0].RelayPort == bindPort || r.Routes[0].RelayPort == hp {
		return fmt.Errorf("invalid private admission FRP configuration")
	}
	cfg := map[string]any{"bindAddr": "127.0.0.1", "bindPort": bindPort, "proxyBindAddr": "127.0.0.1", "auth": auth(tokenFile), "allowPorts": []map[string]int{{"single": r.Routes[0].RelayPort}}, "maxPortsPerClient": 1, "detailedErrorsToClient": false, "transport": map[string]any{"maxPoolCount": 1, "heartbeatTimeout": 90}, "httpPlugins": []map[string]any{{"name": "yakrelay-admission", "addr": hook, "path": "/handler", "ops": []string{"Login", "NewProxy", "Ping", "NewWorkConn", "NewUserConn"}}}}
	d := json.NewEncoder(out)
	d.SetIndent("", "  ")
	return d.Encode(cfg)
}
