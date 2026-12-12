// Package admission is a single-device development FRP admission hook.
// The production multi-device enrollment and revocation service is not yet implemented.
package admission

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

var slug = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,47}$")

type Config struct {
	Device       string `json:"device"`
	DeviceSHA256 string `json:"device_sha256"`
	ProxyName    string `json:"proxy_name"`
	Port         int    `json:"port"`
}
type Gate struct {
	cfg    Config
	digest []byte
	mu     sync.Mutex
	run    string
	until  time.Time
}

func New(c Config) (*Gate, error) {
	digest, e := hex.DecodeString(c.DeviceSHA256)
	if e != nil || len(digest) != 32 || strings.ToLower(c.DeviceSHA256) != c.DeviceSHA256 || !slug.MatchString(c.Device) || !slug.MatchString(c.ProxyName) || c.Port < 20000 || c.Port > 29999 {
		return nil, fmt.Errorf("invalid private admission configuration")
	}
	return &Gate{cfg: c, digest: digest}, nil
}
func (g *Gate) fullName() string { return g.cfg.Device + "." + g.cfg.ProxyName }

type userInfo struct {
	User  string `json:"user"`
	RunID string `json:"run_id"`
}
type envelope struct {
	Version string          `json:"version"`
	Op      string          `json:"op"`
	Content json.RawMessage `json:"content"`
}
type response struct {
	Reject   bool   `json:"reject"`
	Reason   string `json:"reject_reason,omitempty"`
	Unchange bool   `json:"unchange"`
	Content  any    `json:"content,omitempty"`
}

func deny() response  { return response{Reject: true, Reason: "admission denied"} }
func allow() response { return response{Unchange: true} }
func (g *Gate) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		if r.Method != "POST" || r.URL.Path != "/handler" || r.URL.RawPath != "" {
			http.Error(w, "not found", 404)
			return
		}
		var env envelope
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
		if dec.Decode(&env) != nil {
			json.NewEncoder(w).Encode(deny())
			return
		}
		var x any
		if dec.Decode(&x) != io.EOF || r.URL.Query().Get("version") != "0.1.0" || r.URL.Query().Get("op") != env.Op || env.Version != "" && env.Version != "0.1.0" {
			json.NewEncoder(w).Encode(deny())
			return
		}
		json.NewEncoder(w).Encode(g.handle(env))
	})
}
func (g *Gate) handle(env envelope) response {
	g.mu.Lock()
	defer g.mu.Unlock()
	if env.Op == "Login" {
		var v struct {
			User      string            `json:"user"`
			ClientID  string            `json:"client_id"`
			Metas     map[string]string `json:"metas"`
			PoolCount int               `json:"pool_count"`
		}
		if json.Unmarshal(env.Content, &v) != nil || v.User != g.cfg.Device || v.ClientID != g.cfg.Device || v.PoolCount != 1 || len(v.Metas) != 1 {
			return deny()
		}
		proof := v.Metas["yakrelay_device_proof"]
		h := sha256.Sum256([]byte(proof))
		if len(proof) < 32 || len(proof) > 1024 || subtle.ConstantTimeCompare(h[:], g.digest) != 1 {
			return deny()
		}
		// The hook runs before upstream token verification. A separate device proof
		// prevents an unauthenticated caller from replacing an admitted generation.
		var content map[string]json.RawMessage
		if json.Unmarshal(env.Content, &content) != nil {
			return deny()
		}
		b := make([]byte, 8)
		if _, e := rand.Read(b); e != nil {
			return deny()
		}
		run := hex.EncodeToString(b)
		content["run_id"], _ = json.Marshal(run)
		// Do not retain proof in the server's logged/displayed client metadata.
		content["metas"] = json.RawMessage("{}")
		delete(content, "client_spec")
		g.run = run
		g.until = time.Now().Add(90 * time.Second)
		return response{Content: content}
	}
	var v struct {
		User          userInfo `json:"user"`
		RunID         string   `json:"run_id"`
		ProxyName     string   `json:"proxy_name"`
		ProxyType     string   `json:"proxy_type"`
		Port          int      `json:"remote_port"`
		Group         string   `json:"group"`
		GroupKey      string   `json:"group_key"`
		CustomDomains []string `json:"custom_domains"`
		Subdomain     string   `json:"subdomain"`
		Locations     []string `json:"locations"`
		Multiplexer   string   `json:"multiplexer"`
		Sk            string   `json:"sk"`
		AllowUsers    []string `json:"allow_users"`
	}
	if json.Unmarshal(env.Content, &v) != nil || g.run == "" || v.User.User != g.cfg.Device || v.User.RunID != g.run || time.Now().After(g.until) {
		return deny()
	}
	switch env.Op {
	case "Ping":
		// Upstream FRP still independently checks the native token on Ping.
		g.until = time.Now().Add(90 * time.Second)
		return allow()
	case "NewWorkConn":
		if v.RunID == g.run {
			return allow()
		}
	case "NewProxy":
		if v.ProxyName == g.fullName() && v.ProxyType == "tcp" && v.Port == g.cfg.Port && v.Group == "" && v.GroupKey == "" && len(v.CustomDomains) == 0 && v.Subdomain == "" && len(v.Locations) == 0 && v.Multiplexer == "" && v.Sk == "" && len(v.AllowUsers) == 0 {
			return allow()
		}
	case "NewUserConn":
		if v.ProxyName == g.fullName() && v.ProxyType == "tcp" {
			return allow()
		}
	default:
	}
	return deny()
}
