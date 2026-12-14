package traffic

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

type Event struct {
	Method     string `json:"method"`
	Operation  string `json:"operation"`
	Received   uint64 `json:"received"`
	Sent       uint64 `json:"sent"`
	Status     int    `json:"status"`
	DurationMS int64  `json:"duration_ms"`
	At         string `json:"at"`
}
type Snapshot struct {
	Active     uint64            `json:"active"`
	Requests   uint64            `json:"requests"`
	Received   uint64            `json:"received"`
	Sent       uint64            `json:"sent"`
	Recent     []Event           `json:"recent"`
	Operations map[string]uint64 `json:"operations"`
}
type Monitor struct {
	mu sync.Mutex
	s  Snapshot
}
type Request struct {
	m     *Monitor
	e     Event
	start time.Time
	once  sync.Once
}

// Classify only fixed protocol operations; never retain user strings or payloads.
func classify(method string, body []byte) (string, string) {
	switch method {
	case "GET":
		return "GET", "stream"
	case "DELETE":
		return "DELETE", "session-close"
	case "POST":
		if len(body) <= 131072 {
			var rpc struct {
				Method string `json:"method"`
			}
			if json.Unmarshal(body, &rpc) == nil {
				switch rpc.Method {
				case "initialize", "notifications/initialized", "ping", "tools/list", "tools/call", "resources/list", "resources/templates/list", "resources/read", "prompts/list", "prompts/get", "completion/complete", "logging/setLevel":
					return "POST", rpc.Method
				}
			}
		}
		return "POST", "other"
	}
	return "other", "other"
}
func (m *Monitor) Begin(method string, body []byte) *Request {
	if m == nil {
		return nil
	}
	method, op := classify(method, body)
	r := &Request{m: m, e: Event{Method: method, Operation: op, Received: uint64(len(body))}, start: time.Now()}
	m.mu.Lock()
	m.s.Active++
	m.s.Requests++
	m.s.Received += r.e.Received
	if m.s.Operations == nil {
		m.s.Operations = map[string]uint64{}
	}
	m.s.Operations[op]++
	m.mu.Unlock()
	return r
}
func (r *Request) Status(code int) {
	if r != nil && code >= 100 && code <= 599 {
		r.e.Status = code
	}
}
func (r *Request) Send(n int) {
	if r == nil || n <= 0 {
		return
	}
	r.m.mu.Lock()
	r.e.Sent += uint64(n)
	r.m.s.Sent += uint64(n)
	r.m.mu.Unlock()
}
func (r *Request) End() {
	if r == nil {
		return
	}
	r.once.Do(func() {
		r.m.mu.Lock()
		defer r.m.mu.Unlock()
		r.m.s.Active--
		r.m.s.Operations[r.e.Operation]--
		if r.m.s.Operations[r.e.Operation] == 0 {
			delete(r.m.s.Operations, r.e.Operation)
		}
		r.e.DurationMS = time.Since(r.start).Milliseconds()
		r.e.At = time.Now().UTC().Format(time.RFC3339)
		if len(r.m.s.Recent) >= 20 {
			copy(r.m.s.Recent, r.m.s.Recent[1:])
			r.m.s.Recent = r.m.s.Recent[:19]
		}
		r.m.s.Recent = append(r.m.s.Recent, r.e)
	})
}
func (m *Monitor) Snapshot() Snapshot {
	if m == nil {
		return Snapshot{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.s
	s.Recent = append([]Event(nil), s.Recent...)
	s.Operations = map[string]uint64{}
	for k, v := range m.s.Operations {
		s.Operations[k] = v
	}
	return s
}

// Writer allows ResponseController to reach the underlying streaming writer.
type Writer struct {
	http.ResponseWriter
	Request *Request
	wrote   bool
}

func (w *Writer) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *Writer) WriteHeader(code int) {
	if !w.wrote {
		w.Request.Status(code)
		if code >= 200 {
			w.wrote = true
		}
	}
	w.ResponseWriter.WriteHeader(code)
}
func (w *Writer) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(200)
	}
	n, e := w.ResponseWriter.Write(b)
	w.Request.Send(n)
	return n, e
}
