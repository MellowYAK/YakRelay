package management

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/MellowYAK/YakRelay/internal/pilot"
)

// ConnectionApproval is operator-owned configuration, not client input.
// The single approved private route is never implicitly published.
type ConnectionApproval struct {
	Route                             pilot.Route
	Revision, SSHAccount, BridgeToken string
}
type ConnectionStatus struct {
	Transport    string `json:"transport,omitempty"`
	State        string `json:"state"`
	Approved     bool   `json:"approved"`
	RelayPort    int    `json:"relay_port,omitempty"`
	Pin          string `json:"pin,omitempty"`
	SSHAccount   string `json:"ssh_account,omitempty"`
	Revision     string `json:"revision,omitempty"`
	LocalURL     string `json:"local_url,omitempty"`
	BridgeDigest string `json:"bridge_digest,omitempty"`
	CheckedAt    string `json:"checked_at,omitempty"`
}

func (a *ConnectionApproval) Validate() error {
	if a == nil {
		return fmt.Errorf("missing approval")
	}
	r := a.Route
	reg := pilot.Registry{Schema: pilot.Schema, Users: []pilot.User{{ID: r.User, Name: r.User}}, Routes: []pilot.Route{r}}
	if reg.Validate() != nil || !ValidRevision(a.Revision) || !strings.HasPrefix(a.SSHAccount, "yakrelay-device-") || !ValidSlug(a.SSHAccount) || len(a.BridgeToken) < 32 || len(a.BridgeToken) > 1024 || strings.ContainsAny(a.BridgeToken, " \r\n\t") || fmt.Sprintf("%x", sha256.Sum256([]byte(a.BridgeToken))) != r.TokenSHA256 {
		return fmt.Errorf("invalid private approval")
	}
	return nil
}
func (a *ConnectionApproval) match(u User, p Project) ConnectionStatus {
	if a == nil || a.Route.User != u.Slug || a.Route.Project != p.Slug {
		return ConnectionStatus{State: "approval_required"}
	}
	if p.LocalURL != a.Route.Origin || p.Revision != a.Revision {
		return ConnectionStatus{State: "binding_mismatch"}
	}
	return ConnectionStatus{State: "offline", Approved: true, RelayPort: a.Route.RelayPort, Pin: a.Route.AdapterCertSHA256, SSHAccount: a.SSHAccount, Revision: a.Revision, LocalURL: a.Route.Origin, BridgeDigest: a.Route.TokenSHA256}
}
func (a *ConnectionApproval) tlsConfig() *tls.Config {
	pin, _ := hex.DecodeString(a.Route.AdapterCertSHA256)
	return &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true, VerifyConnection: func(s tls.ConnectionState) error {
		if len(s.PeerCertificates) == 0 {
			return fmt.Errorf("missing certificate")
		}
		c := s.PeerCertificates[0]
		h := sha256.Sum256(c.Raw)
		if subtle.ConstantTimeCompare(pin, h[:]) != 1 || time.Now().Before(c.NotBefore) || time.Now().After(c.NotAfter) {
			return fmt.Errorf("adapter certificate mismatch")
		}
		return nil
	}}
}
func (a *ConnectionApproval) status(ctx context.Context, u User, p Project, test bool) ConnectionStatus {
	st := a.match(u, p)
	if !st.Approved {
		return st
	}
	st.CheckedAt = time.Now().UTC().Format(time.RFC3339)
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(a.Route.RelayPort))
	if !test {
		d := tls.Dialer{NetDialer: &net.Dialer{Timeout: 2 * time.Second}, Config: a.tlsConfig()}
		c, e := d.DialContext(ctx, "tcp", address)
		if e == nil {
			c.Close()
			st.State = "private_tls_verified"
		}
		return st
	}
	// No tools are called. Initialize verifies real MCP, not just a listening port.
	o, e := url.Parse(a.Route.Origin)
	if e != nil {
		return st
	}
	client := &http.Client{Timeout: 6 * time.Second, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true, DialContext: (&net.Dialer{Timeout: 2 * time.Second}).DialContext, TLSClientConfig: a.tlsConfig()}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	target := "https://" + address + o.EscapedPath()
	request := func(method, body, session string) (*http.Response, error) {
		q, e := http.NewRequestWithContext(ctx, method, target, strings.NewReader(body))
		if e != nil {
			return nil, e
		}
		q.Header.Set("Authorization", "Bearer "+a.BridgeToken)
		q.Header.Set("Accept", "application/json, text/event-stream")
		q.Header.Set("Mcp-Protocol-Version", "2025-06-18")
		if body != "" {
			q.Header.Set("Content-Type", "application/json")
		}
		if session != "" {
			q.Header.Set("Mcp-Session-Id", session)
		}
		return client.Do(q)
	}
	resp, e := request("POST", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"YakRelay connection check","version":"1"}}}`, "")
	if e != nil {
		return st
	}
	session := resp.Header.Get("Mcp-Session-Id")
	b, e := readInitializeResponse(resp.Body, resp.Header.Get("Content-Type"))
	resp.Body.Close()
	if session != "" && len(session) <= 1024 {
		defer func() {
			if r, e := request("DELETE", "", session); e == nil {
				r.Body.Close()
			}
		}()
	}
	st.State = "private_mcp_failed"
	if e != nil || resp.StatusCode != 200 || len(b) > 65536 {
		return st
	}
	var result struct {
		JSONRPC string `json:"jsonrpc"`
		ID      int    `json:"id"`
		Result  struct {
			Protocol string `json:"protocolVersion"`
			Server   struct {
				Name string `json:"name"`
			} `json:"serverInfo"`
		} `json:"result"`
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(b, &result) == nil && result.JSONRPC == "2.0" && result.ID == 1 && result.Result.Protocol != "" && result.Result.Server.Name != "" && len(result.Error) == 0 {
		st.State = "private_mcp_verified"
	}
	return st
}
func (a API) registerConnections(m *http.ServeMux) {
	for _, method := range []string{"GET", "POST"} {
		m.HandleFunc(method+" /api/v1/projects/{slug}/connection", a.withUser(func(w http.ResponseWriter, r *http.Request, u User, sub string) {
			slug := r.PathValue("slug")
			if !ValidSlug(slug) {
				send(w, 400, map[string]string{"error": "invalid project"})
				return
			}
			if r.Method == "POST" && (r.ContentLength != 0 || r.Header.Get("Content-Type") != "") {
				send(w, 400, map[string]string{"error": "no body expected"})
				return
			}
			list, e := a.Store.List(r.Context(), sub)
			if e != nil {
				send(w, 503, map[string]string{"error": "storage unavailable"})
				return
			}
			for _, p := range list {
				if p.Slug == slug {
					send(w, 200, a.connectionStatus(r.Context(), u, sub, p, r.Method == "POST"))
					return
				}
			}
			send(w, 404, map[string]string{"error": "project not found"})
		}))
	}
}

func readInitializeResponse(body io.Reader, ctype string) ([]byte, error) {
	if !strings.HasPrefix(ctype, "text/event-stream") {
		return io.ReadAll(io.LimitReader(body, 65537))
	}
	// A server may keep the event stream open after initialize. Read one
	// complete bounded SSE event rather than waiting for EOF.
	scan := bufio.NewScanner(io.LimitReader(body, 65537))
	scan.Buffer(make([]byte, 4096), 65536)
	var data []string
	for scan.Scan() {
		line := scan.Text()
		if line == "" && len(data) > 0 {
			return []byte(strings.Join(data, "\n")), nil
		}
		if strings.HasPrefix(line, "data:") {
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if scan.Err() != nil {
		return nil, scan.Err()
	}
	return nil, fmt.Errorf("incomplete MCP event")
}
