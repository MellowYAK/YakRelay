package pilot

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/MellowYAK/YakRelay/internal/traffic"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Handler only runs on the explicitly enabled loopback development listener.
// Native bearer auth is preserved. No OAuth, public ingress or automatic replay.
func Handler(reg Registry) (http.Handler, error) {
	if e := reg.Validate(); e != nil {
		return nil, e
	}
	routes := map[string]http.Handler{}
	for _, r := range reg.Routes {
		local, e := url.Parse(r.Origin)
		if e != nil {
			return nil, e
		}
		target := &url.URL{Scheme: "https", Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(r.RelayPort))}
		pin, _ := hex.DecodeString(r.AdapterCertSHA256)
		// Trust exactly the explicitly approved leaf certificate. Verify the pin
		// during TLS handshake before sending any native authorization header.
		tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true, VerifyConnection: func(s tls.ConnectionState) error {
			if len(s.PeerCertificates) == 0 {
				return fmt.Errorf("missing adapter certificate")
			}
			cert := s.PeerCertificates[0]
			h := sha256.Sum256(cert.Raw)
			if subtle.ConstantTimeCompare(h[:], pin) != 1 || time.Now().Before(cert.NotBefore) || time.Now().After(cert.NotAfter) {
				return fmt.Errorf("untrusted adapter certificate")
			}
			return nil
		}}
		routes[r.Path()] = boundedProxy(target, local.Host, local.Path, r.TokenSHA256, tlsConfig)
	}
	return exactRoutes(routes), nil
}

// Adapter is a separate local TLS listener using the exact same validation
// and proxy implementation. FRP carries bytes, not arbitrary local requests.
func Adapter(raw, tokenDigest string) (http.Handler, error) {
	o, e := validateOrigin(raw)
	if e != nil {
		return nil, e
	}
	if !validDigest(tokenDigest) {
		return nil, fmt.Errorf("invalid bearer digest")
	}
	local, e := url.Parse(o)
	if e != nil {
		return nil, e
	}
	return exactRoutes(map[string]http.Handler{local.Path: boundedProxy(local, local.Host, local.Path, tokenDigest, nil)}), nil
}
func exactRoutes(routes map[string]http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h, ok := routes[r.URL.Path]
		if !ok || r.URL.RawPath != "" {
			http.NotFound(w, r)
			return
		}
		h.ServeHTTP(w, r)
	})
}
func ManagedAdapter(raw, bridgeDigest, nativeToken string) (http.Handler, error) {
	return ManagedAdapterObserved(raw, bridgeDigest, nativeToken, nil)
}
func ManagedAdapterObserved(raw, bridgeDigest, nativeToken string, monitor *traffic.Monitor) (http.Handler, error) {
	o, e := validateOrigin(raw)
	if e != nil {
		return nil, e
	}
	if !validDigest(bridgeDigest) || len(nativeToken) < 32 || len(nativeToken) > 1024 || strings.ContainsAny(nativeToken, " \r\n\t") || fmt.Sprintf("%x", sha256.Sum256([]byte(nativeToken))) == bridgeDigest {
		return nil, fmt.Errorf("invalid or reused managed credential")
	}
	local, e := url.Parse(o)
	if e != nil {
		return nil, e
	}
	return exactRoutes(map[string]http.Handler{local.Path: boundedProxyObserved(local, local.Host, local.Path, bridgeDigest, nil, nativeToken, monitor)}), nil
}
func boundedProxy(target *url.URL, host, path, tokenDigest string, tlsConfig *tls.Config) http.Handler {
	return boundedProxyWithNative(target, host, path, tokenDigest, tlsConfig, "")
}
func boundedProxyWithNative(target *url.URL, host, path, tokenDigest string, tlsConfig *tls.Config, nativeToken string) http.Handler {
	return boundedProxyObserved(target, host, path, tokenDigest, tlsConfig, nativeToken, nil)
}
func boundedProxyObserved(target *url.URL, host, path, tokenDigest string, tlsConfig *tls.Config, nativeToken string, monitor *traffic.Monitor) http.Handler {
	digest, _ := hex.DecodeString(tokenDigest)
	proxy := &httputil.ReverseProxy{
		Rewrite: func(p *httputil.ProxyRequest) {
			p.SetURL(target)
			p.Out.URL.Path = path
			p.Out.URL.RawPath = ""
			p.Out.URL.RawQuery = ""
			p.Out.Host = host
			if nativeToken != "" {
				p.Out.Header = make(http.Header)
				for _, h := range []string{"Accept", "Content-Type", "Mcp-Protocol-Version", "Mcp-Session-Id", "Last-Event-Id"} {
					for _, v := range p.In.Header.Values(h) {
						p.Out.Header.Add(h, v)
					}
				}
				p.Out.Header.Set("Authorization", "Bearer "+nativeToken)
			}
			for _, h := range []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Real-IP", "Idempotency-Key", "X-Idempotency-Key", "Cookie", "Proxy-Authorization"} {
				p.Out.Header.Del(h)
			}
		},
		Transport:     &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 3 * time.Second}).DialContext, DisableKeepAlives: true, TLSClientConfig: tlsConfig, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 30 * time.Second, MaxResponseHeaderBytes: 65536, DisableCompression: true},
		FlushInterval: -1,
		ModifyResponse: func(resp *http.Response) error {
			log.Printf("approved MCP upstream response %d", resp.StatusCode)
			if resp.StatusCode >= 300 && resp.StatusCode < 400 {
				return fmt.Errorf("upstream redirect not supported")
			}
			if nativeToken != "" && (resp.StatusCode == 401 || resp.StatusCode == 403) {
				return fmt.Errorf("native origin denied")
			}
			if nativeToken != "" {
				resp.Header.Del("WWW-Authenticate")
			}
			resp.Header.Del("Set-Cookie")
			resp.Header.Set("Cache-Control", "no-store")
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			log.Print("approved MCP upstream unavailable")
			http.Error(w, "local MCP unavailable", http.StatusBadGateway)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.Method != "GET" && q.Method != "POST" && q.Method != "DELETE" {
			w.Header().Set("Allow", "GET, POST, DELETE")
			http.Error(w, "method not allowed", 405)
			return
		}
		if q.URL.RawQuery != "" || q.URL.ForceQuery || q.URL.RawPath != "" || q.Header.Get("Origin") != "" || q.Header.Get("Upgrade") != "" {
			http.Error(w, "unsupported request", 400)
			return
		}
		auth := q.Header.Values("Authorization")
		if len(auth) != 1 || !strings.HasPrefix(auth[0], "Bearer ") || len(auth[0]) < 39 || len(auth[0]) > 1031 {
			http.Error(w, "forbidden", 403)
			return
		}
		h := sha256.Sum256([]byte(strings.TrimPrefix(auth[0], "Bearer ")))
		if subtle.ConstantTimeCompare(h[:], digest) != 1 {
			http.Error(w, "forbidden", 403)
			return
		}
		if q.ContentLength > 131072 {
			http.Error(w, "request too large", 413)
			return
		}
		var observation *traffic.Request
		if q.Body != nil {
			b, e := io.ReadAll(io.LimitReader(q.Body, 131073))
			q.Body.Close()
			if e != nil || len(b) > 131072 {
				http.Error(w, "invalid or oversized request body", 413)
				return
			}
			observation = monitor.Begin(q.Method, b)
			q.Body = io.NopCloser(bytes.NewReader(b))
			q.ContentLength = int64(len(b))
			q.TransferEncoding = nil
			var rpc struct {
				Method string `json:"method"`
				Params struct {
					ProtocolVersion string `json:"protocolVersion"`
				} `json:"params"`
			}
			if json.Unmarshal(b, &rpc) == nil {
				kind := "other"
				switch rpc.Method {
				case "initialize", "tools/list", "notifications/initialized", "ping", "tools/call", "resources/list", "resources/templates/list", "resources/read", "prompts/list", "prompts/get", "completion/complete", "logging/setLevel":
					kind = rpc.Method
				}
				version := "other"
				if len(rpc.Params.ProtocolVersion) == 10 && rpc.Params.ProtocolVersion[4] == '-' && rpc.Params.ProtocolVersion[7] == '-' {
					valid := true
					for i, ch := range rpc.Params.ProtocolVersion {
						if i != 4 && i != 7 && (ch < '0' || ch > '9') {
							valid = false
						}
					}
					if valid {
						version = rpc.Params.ProtocolVersion
					}
				}
				methodHash := sha256.Sum256([]byte(rpc.Method))
				log.Printf("approved MCP request kind=%s method_bytes=%d method_sha48=%x version=%s", kind, len(rpc.Method), methodHash[:6], version)
			}
		}
		ctx, cancel := context.WithTimeout(q.Context(), 2*time.Minute)
		defer cancel()
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2 * time.Minute))
		w.Header().Set("Cache-Control", "no-store")
		if observation == nil {
			observation = monitor.Begin(q.Method, nil)
		}
		defer observation.End()
		if observation != nil {
			w = &traffic.Writer{ResponseWriter: w, Request: observation}
		}
		proxy.ServeHTTP(w, q.WithContext(ctx))
	})
}
