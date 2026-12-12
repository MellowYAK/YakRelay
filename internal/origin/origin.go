// Package origin validates explicitly selected local HTTP MCP origins.
package origin

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

type Origin struct {
	URL     string `json:"url"`
	Address string `json:"address"`
}

// Parse accepts only literal loopback IPs or localhost, explicit ports and HTTP(S).
// It does not grant permission, establish a tunnel or make a network request.
func Parse(raw string) (Origin, error) {
	bad := func(reason string) (Origin, error) { return Origin{}, errors.New(reason) }
	if raw == "" || strings.TrimSpace(raw) != raw || strings.ContainsAny(raw, "\\\r\n\t") {
		return bad("invalid origin URL")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.Host == "" {
		return bad("invalid origin URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return bad("HTTP or HTTPS required")
	}
	if u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(raw, "#") {
		return bad("credentials, queries and fragments are not supported")
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") {
		host = "127.0.0.1"
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || ip.Zone() != "" || (ip.String() != "127.0.0.1" && ip.String() != "::1") {
		return bad("only 127.0.0.1, ::1 or localhost are supported")
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil || port == 0 {
		return bad("explicit port 1-65535 required")
	}
	if u.Path == "" {
		u.Path = "/"
	}
	// Reject ambiguous path encodings, backslash and dot segments rather than
	// silently rewriting an MCP endpoint. Normal URL path escaping is preserved.
	if strings.ContainsAny(u.Path, "\\\x00\r\n\t") || u.RawPath != "" {
		return bad("ambiguous path encoding")
	}
	for _, segment := range strings.Split(u.Path, "/") {
		if segment == "." || segment == ".." {
			return bad("dot path segment not allowed")
		}
	}
	addr := net.JoinHostPort(ip.String(), fmt.Sprint(port))
	u.Host = addr
	return Origin{URL: u.String(), Address: addr}, nil
}
