// Package reverse carries bounded HTTP requests over an outbound WebSocket.
// It has no access to application source, credentials on the server, or SSH.
package reverse

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
 "github.com/MellowYAK/YakRelay/internal/limits"
)

const MaxBody = 1024 * 1024
const maxFrame = 2 * MaxBody
const maxStreams = 8

type frame struct {
	Kind   string      `json:"kind"`
	ID     uint64      `json:"id,omitempty"`
	Method string      `json:"method,omitempty"`
	Header http.Header `json:"header,omitempty"`
	Code   int         `json:"code,omitempty"`
	Body   []byte      `json:"body,omitempty"`
	Token  string      `json:"token,omitempty"`
}

func read(ctx context.Context, c *websocket.Conn) (frame, error) {
	var f frame
	typ, b, e := c.Read(ctx)
	if e != nil {
		return f, e
	}
	if typ != websocket.MessageText || len(b) > maxFrame || json.Unmarshal(b, &f) != nil {
		return f, errors.New("invalid relay frame")
	}
	return f, nil
}
func write(ctx context.Context, c *websocket.Conn, f frame) error {
	b, e := json.Marshal(f)
	if e != nil || len(b) > maxFrame {
		return errors.New("relay frame exceeds limit")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.Write(ctx, websocket.MessageText, b)
}
func headers(h http.Header,response bool)http.Header{return configuredHeaders(h,response,limits.Default())}
func configuredHeaders(h http.Header,response bool,c limits.Config)http.Header{
	out := make(http.Header)
	names := []string{"Accept", "Content-Type", "Mcp-Protocol-Version", "Mcp-Session-Id", "Last-Event-Id"}
	if response {
		names = []string{"Content-Type", "Mcp-Protocol-Version", "Mcp-Session-Id", "Retry-After"}
	}
total:=0
 for _,n:=range names{count:=0;for _,v:=range h.Values(n){
 if !safeHeaderValue(v)||(c.HeaderValues>0&&count>=c.HeaderValues)||(c.HeaderValueBytes>0&&len(v)>c.HeaderValueBytes)||(c.HeaderBytes>0&&total+len(n)+len(v)>c.HeaderBytes){continue}
 out.Add(n,v);count++;total+=len(n)+len(v)
 }}
	return out
}

type Hub struct {
	mu    sync.Mutex
	peers map[string]*peer
}

func New() *Hub { return &Hub{peers: map[string]*peer{}} }

type peer struct {
	conn    *websocket.Conn
	ctx     context.Context
	cancel  context.CancelFunc
	rev     string
	mu      sync.Mutex
	seq     uint64
	streams map[uint64]chan frame
}

func (h *Hub) Connected(key, rev string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.peers[key]
	return p != nil && p.rev == rev && p.ctx.Err() == nil
}

// Attach is called only after authenticating the owner and validating the
// exact saved reservation. Renewal must recheck both identity and revision.
func (h *Hub) Attach(w http.ResponseWriter, r *http.Request, key, rev string, renew func(context.Context, string) bool) {
	h.mu.Lock()
	if old := h.peers[key]; old != nil && old.ctx.Err() == nil {
		h.mu.Unlock()
		http.Error(w, "route already connected", 409)
		return
	}
	if len(h.peers) >= 32 {
		h.mu.Unlock()
		http.Error(w, "relay capacity reached", 503)
		return
	}
	c, e := websocket.Accept(w, r, nil)
	if e != nil {
		h.mu.Unlock()
		return
	}
	c.SetReadLimit(maxFrame)
	ctx, cancel := context.WithCancel(r.Context())
	p := &peer{conn: c, ctx: ctx, cancel: cancel, rev: rev, streams: map[uint64]chan frame{}}
	h.peers[key] = p
	h.mu.Unlock()
	defer func() {
		cancel()
		c.CloseNow()
		h.mu.Lock()
		if h.peers[key] == p {
			delete(h.peers, key)
		}
		h.mu.Unlock()
	}()
	lease := time.AfterFunc(65*time.Second, cancel)
	defer lease.Stop()
	for {
		f, e := read(ctx, c)
		if e != nil {
			return
		}
		switch f.Kind {
		case "renew":
			if len(f.Token) < 8 || len(f.Token) > 16384 || !renew(ctx, f.Token) {
				return
			}
			lease.Reset(65 * time.Second)
			if write(ctx, c, frame{Kind: "renewed"}) != nil {
				return
			}
		case "head", "data", "end", "error":
			p.mu.Lock()
			q := p.streams[f.ID]
			if q != nil {
				select {
				case q <- f:
				default:
					p.mu.Unlock()
					return
				}
			}
			p.mu.Unlock()
		default:
			return
		}
	}
}
func (h *Hub) Revoke(key string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if p := h.peers[key]; p != nil {
		p.cancel()
	}
}

// Forward sends one HTTP request to the authenticated, revision-bound device.
// The only destination is the local URL chosen by that device. No bearer
// from the public caller is included in a relay request.
func (h *Hub) Forward(w http.ResponseWriter, r *http.Request, key, rev string) {
	if r.Method != "GET" && r.Method != "POST" && r.Method != "DELETE" {
		http.Error(w, "method not allowed", 405)
		return
	}
	var b []byte
	var e error
	if r.Body != nil {
		b, e = io.ReadAll(io.LimitReader(r.Body, MaxBody+1))
	}
	if e != nil || len(b) > MaxBody {
		http.Error(w, "request too large", 413)
		return
	}
	h.mu.Lock()
	p := h.peers[key]
	h.mu.Unlock()
	if p == nil || p.rev != rev || p.ctx.Err() != nil {
		http.Error(w, "device disconnected", 503)
		return
	}
	p.mu.Lock()
	if len(p.streams) >= maxStreams {
		p.mu.Unlock()
		http.Error(w, "route busy", 429)
		return
	}
	p.seq++
	id := p.seq
	q := make(chan frame, 16)
	p.streams[id] = q
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		delete(p.streams, id)
		p.mu.Unlock()
		ctx, cancel := context.WithTimeout(p.ctx, time.Second)
		defer cancel()
		_ = write(ctx, p.conn, frame{Kind: "cancel", ID: id})
	}()
	if write(r.Context(), p.conn, frame{Kind: "request", ID: id, Method: r.Method, Header: headers(r.Header, false), Body: b}) != nil {
		http.Error(w, "device unavailable", 503)
		return
	}
	started := false
	for {
		select {
		case <-r.Context().Done():
			return
		case <-p.ctx.Done():
			if !started {
				http.Error(w, "device disconnected", 503)
			}
			return
		case f := <-q:
			switch f.Kind {
			case "head":
				if started || f.Code < 200 || f.Code > 599 {
					return
				}
				for k, v := range headers(f.Header, true) {
					w.Header()[k] = v
				}
				w.WriteHeader(f.Code)
				started = true
				_ = http.NewResponseController(w).Flush()
			case "data":
				if !started || len(f.Body) > 32768 {
					return
				}
				if _, e = w.Write(f.Body); e != nil {
					return
				}
				_ = http.NewResponseController(w).Flush()
			case "end":
				if !started {
					http.Error(w, "incomplete device response", 502)
				}
				return
			case "error":
				if !started {
					http.Error(w, "local MCP unavailable", 502)
				}
				return
			}
		}
	}
}
func (h *Hub) String() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return fmt.Sprintf("%d connected routes", len(h.peers))
}

func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range h.peers {
		p.cancel()
	}
}
