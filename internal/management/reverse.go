package management

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/MellowYAK/YakRelay/internal/origin"
)

func (a API) findProject(ctx context.Context, sub, slug, rev string) (Project, bool) {
	if !ValidSlug(slug) || !ValidRevision(rev) {
		return Project{}, false
	}
	list, e := a.Store.List(ctx, sub)
	if e != nil {
		return Project{}, false
	}
	for _, p := range list {
		if p.Slug == slug && p.Revision == rev {
			return p, true
		}
	}
	return Project{}, false
}
func reverseKey(sub, slug string) string { return sub + "\x00" + slug }
func (a API) registerReverse(m *http.ServeMux) {
	if a.Dynamic == nil {
		return
	}
	m.HandleFunc("GET /api/v1/projects/{slug}/tunnel", a.withUser(func(w http.ResponseWriter, r *http.Request, u User, sub string) {
		slug, rev := r.PathValue("slug"), r.Header.Get("X-YakRelay-Revision")
		p, ok := a.findProject(r.Context(), sub, slug, rev)
		if !ok {
			http.Error(w, "reservation changed", 409)
			return
		}
		o, e := origin.Parse(p.LocalURL)
		if e != nil || o.URL != p.LocalURL || !strings.HasPrefix(o.URL, "http://") {
			http.Error(w, "unsupported origin", 400)
			return
		}
		a.Dynamic.Attach(w, r, reverseKey(sub, slug), rev, func(ctx context.Context, token string) bool {
			who, e := a.Auth.Subject(ctx, token)
			if e != nil || who != sub {
				return false
			}
			current, e := a.Store.User(ctx, who)
			if e != nil || current.Slug != u.Slug {
				return false
			}
			_, ok := a.findProject(ctx, sub, slug, rev)
			return ok
		})
	}))
}
func (a API) connectionStatus(ctx context.Context, u User, sub string, p Project, test bool) ConnectionStatus {
	if a.Dynamic == nil {
		return a.Connection.status(ctx, u, p, test)
	}
	st := ConnectionStatus{Transport: "https", State: "dynamic_ready", Approved: true, Revision: p.Revision, LocalURL: p.LocalURL}
	if !ValidRevision(p.Revision) {
		st.Approved = false
		st.State = "approval_required"
		return st
	}
	if !a.Dynamic.Connected(reverseKey(sub, p.Slug), p.Revision) {
		return st
	}
	st.State = "dynamic_connected"
	st.CheckedAt = time.Now().UTC().Format(time.RFC3339)
	if !test {
		return st
	}
	st.State = "private_mcp_failed"
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	w := &probeResponse{header: make(http.Header), stop: cancel}
	r, _ := http.NewRequestWithContext(ctx, "POST", "http://relay.invalid/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"YakRelay connection check","version":"1"}}}`))
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("Content-Type", "application/json")
	a.Dynamic.Forward(w, r, reverseKey(sub, p.Slug), p.Revision)
	if session := w.header.Get("Mcp-Session-Id"); session != "" && len(session) <= 1024 {
		end, stop := context.WithTimeout(context.Background(), 2*time.Second)
		del, _ := http.NewRequestWithContext(end, "DELETE", "http://relay.invalid/mcp", nil)
		del.Header.Set("Mcp-Session-Id", session)
		a.Dynamic.Forward(&probeResponse{header: make(http.Header), stop: stop}, del, reverseKey(sub, p.Slug), p.Revision)
		stop()
	}
	if w.code == 401 || w.code == 403 {
		st.State = "native_auth_required"
		return st
	}
	if w.code != 200 || w.body.Len() > 65536 {
		return st
	}
	b, e := readInitializeResponse(bytes.NewReader(w.body.Bytes()), w.header.Get("Content-Type"))
	if e != nil {
		return st
	}
	var v struct {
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
	if json.Unmarshal(b, &v) == nil && v.JSONRPC == "2.0" && v.ID == 1 && v.Result.Protocol != "" && v.Result.Server.Name != "" && len(v.Error) == 0 {
		st.State = "private_mcp_verified"
	}
	return st
}

type probeResponse struct {
	header http.Header
	code   int
	body   bytes.Buffer
	stop   context.CancelFunc
}

func (w *probeResponse) Header() http.Header { return w.header }
func (w *probeResponse) WriteHeader(code int) {
	if w.code == 0 {
		w.code = code
	}
}
func (w *probeResponse) Write(b []byte) (int, error) {
	if w.code == 0 {
		w.code = 200
	}
	left := 65537 - w.body.Len()
	if left < len(b) {
		if left > 0 {
			w.body.Write(b[:left])
		}
		w.stop()
		return len(b), nil
	}
	n, e := w.body.Write(b)
	if strings.HasPrefix(w.header.Get("Content-Type"), "text/event-stream") {
		data, err := readInitializeResponse(bytes.NewReader(w.body.Bytes()), w.header.Get("Content-Type"))
		if err == nil && len(data) > 0 {
			w.stop()
		}
	}
	return n, e
}
func (w *probeResponse) Flush() {}
