package desktop

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/MellowYAK/YakRelay/internal/origin"
)

// Probe the exact user-selected HTTP endpoint without inspecting application
// processes, source, files or credentials. Never follow redirects or call tools.
func probeLocalMCP(ctx context.Context, raw string, credentials ...string) string {
	return probeLocalMCPChallenge(ctx, raw, nil, credentials...)
}

type nativeChallenge struct {
	Status int
	Header string
}

func probeLocalMCPChallenge(ctx context.Context, raw string, challenge *nativeChallenge, credentials ...string) string {
	native := ""
	if len(credentials) > 0 {
		native = credentials[0]
	}
	if len(native) > 8192 || strings.ContainsAny(native, "\r\n") {
		return "Local MCP: invalid bearer token"
	}
	o, e := origin.Parse(raw)
	if e != nil || !strings.HasPrefix(o.URL, "http://") {
		return "Local MCP: unsupported URL"
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	c := &http.Client{Transport: &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: time.Second}).DialContext, DisableKeepAlives: true, ResponseHeaderTimeout: 3 * time.Second, MaxResponseHeaderBytes: 65536}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer c.CloseIdleConnections()
	q, e := http.NewRequestWithContext(ctx, "POST", o.URL, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"YakRelay local test","version":"1"}}}`))
	if e != nil {
		return "Local MCP: invalid request"
	}
	q.Header.Set("Accept", "application/json, text/event-stream")
	q.Header.Set("Content-Type", "application/json")
	if native != "" {
		q.Header.Set("Authorization", "Bearer "+native)
	}
	resp, e := c.Do(q)
	if e != nil {
		return "Local MCP: no response or timed out"
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		if challenge != nil { challenge.Status = resp.StatusCode; challenge.Header = resp.Header.Get("WWW-Authenticate")
			for _, h := range resp.Header.Values("WWW-Authenticate") {
				if strings.HasPrefix(strings.ToLower(strings.TrimSpace(h)), "bearer ") {
					challenge.Header = h
					break
				}
			} }
		return "Local MCP: authentication required or access denied (use the service's existing credentials)"
	}
	if resp.StatusCode != 200 {
		return "Local MCP: HTTP " + http.StatusText(resp.StatusCode)
	}
	var b []byte
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		scan := bufio.NewScanner(io.LimitReader(resp.Body, 65537))
		scan.Buffer(make([]byte, 4096), 65536)
		var data []string
		for scan.Scan() {
			line := scan.Text()
			if line == "" && len(data) > 0 {
				b = []byte(strings.Join(data, "\n"))
				break
			}
			if strings.HasPrefix(line, "data:") {
				data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
			}
		}
	} else {
		b, e = io.ReadAll(io.LimitReader(resp.Body, 65537))
		if e != nil {
			return "Local MCP: incomplete response"
		}
	}
	resp.Body.Close()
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
	if len(b) > 65536 || json.Unmarshal(b, &result) != nil || result.JSONRPC != "2.0" || result.ID != 1 || result.Result.Protocol == "" || result.Result.Server.Name == "" || len(result.Error) > 0 {
		return "Local MCP: invalid initialize response"
	}
	if session := resp.Header.Get("Mcp-Session-Id"); session != "" && len(session) <= 1024 {
		if req, e := http.NewRequestWithContext(ctx, "DELETE", o.URL, nil); e == nil {
			req.Header.Set("Mcp-Session-Id", session)
			req.Header.Set("Mcp-Protocol-Version", result.Result.Protocol)
			if native != "" {
				req.Header.Set("Authorization", "Bearer "+native)
			}
			if res, e := c.Do(req); e == nil {
				res.Body.Close()
			}
		}
	}
	if native != "" {
		return "Local MCP: initialize passed with local bearer"
	}
	return "Local MCP: initialize passed (no native authentication required)"
}
