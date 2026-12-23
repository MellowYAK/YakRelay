package management

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"regexp"
	"time"

	"github.com/MellowYAK/YakRelay/internal/reverse"
)

// usageName is what a method or tool name may look like in the log. Anything
// else is written as "other", so request content cannot shape a log line.
var usageName = regexp.MustCompile(`^[A-Za-z0-9_./:-]{1,96}$`)

// recordUsage writes one line per authorized MCP request once it ends: who, which
// project, which AI client, which method and tool, and sizes. Arguments, results,
// tokens and headers are never written. The caller must have verified the grant.
// The returned request and writer carry the same traffic unchanged.
func recordUsage(w http.ResponseWriter, r *http.Request, g OAuthGrant) (http.ResponseWriter, *http.Request, func()) {
	start := time.Now()
	out := &usageWriter{ResponseWriter: w}
	in := &usageBody{ReadCloser: r.Body}
	if r.Body != nil {
		r = r.WithContext(r.Context())
		r.Body = in
	}
	return out, r, func() {
		status := out.status
		if status == 0 {
			status = http.StatusOK
		}
		method, tool := usageCall(in.seen.Bytes())
		log.Printf("public_oauth event=mcp_usage account=%s project=%s client=%s http=%s rpc=%s tool=%s bytes_in=%d bytes_out=%d status=%d duration_ms=%d",
			g.User, g.Project, g.Client, r.Method, method, tool, in.size, out.size, status, time.Since(start).Milliseconds())
	}
}

// usageCall names the JSON-RPC method and, for a tool call, the tool.
func usageCall(body []byte) (method, tool string) {
	method, tool = "none", "none"
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return
	}
	if body[0] == '[' {
		return "batch", tool
	}
	var call struct {
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if json.Unmarshal(body, &call) != nil || !usageName.MatchString(call.Method) {
		return "other", tool
	}
	if call.Method == "tools/call" {
		var params struct {
			Name string `json:"name"`
		}
		tool = "other"
		if json.Unmarshal(call.Params, &params) == nil && usageName.MatchString(params.Name) {
			tool = params.Name
		}
	}
	return call.Method, tool
}

// usageBody keeps what the relay reads, up to the size the relay accepts.
type usageBody struct {
	io.ReadCloser
	seen bytes.Buffer
	size int64
}

func (b *usageBody) Read(p []byte) (int, error) {
	n, e := b.ReadCloser.Read(p)
	b.size += int64(n)
	if left := reverse.MaxBody - b.seen.Len(); left > 0 {
		b.seen.Write(p[:min(n, left)])
	}
	return n, e
}

type usageWriter struct {
	http.ResponseWriter
	status int
	size   int64
}

func (w *usageWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *usageWriter) WriteHeader(code int) {
	if w.status == 0 && code >= 200 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}
func (w *usageWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, e := w.ResponseWriter.Write(b)
	w.size += int64(n)
	return n, e
}
