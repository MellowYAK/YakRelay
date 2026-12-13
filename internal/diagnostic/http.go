// Package diagnostic records bounded, secret-free operational events.
package diagnostic

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"net/http"
	"time"
)

func ID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "unavailable"
	}
	return hex.EncodeToString(b[:])
}

type Emit func(string)

func Server(line string) { log.Print(line) }

// Route and component MUST be fixed classifications, never raw paths or queries.
func Trace(w http.ResponseWriter, r *http.Request, component, route string, emit Emit, quiet bool) (http.ResponseWriter, func()) {
	id := ID()
	start := time.Now()
	method := "other"
	switch r.Method {
	case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS":
		method = r.Method
	}
	prefix := fmt.Sprintf("component=%s request=%s route=%s method=%s", component, id, route, method)
	if !quiet {
		emit(prefix + " event=start")
	}
	t := &writer{ResponseWriter: w}
	return t, func() {
		status := t.status
		if status == 0 {
			status = 200
		}
		if !quiet || status >= 400 || r.Context().Err() != nil {
			emit(fmt.Sprintf("%s event=end status=%d duration_ms=%d cancelled=%t", prefix, status, time.Since(start).Milliseconds(), r.Context().Err() != nil))
		}
	}
}

type writer struct {
	http.ResponseWriter
	status int
}

func (w *writer) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *writer) WriteHeader(n int) {
	if w.status == 0 && n >= 200 {
		w.status = n
	}
	w.ResponseWriter.WriteHeader(n)
}
func (w *writer) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = 200
	}
	return w.ResponseWriter.Write(b)
}
func (w *writer) Flush() {
	if w.status == 0 {
		w.status = 200
	}
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}
func (w *writer) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	c, b, e := http.NewResponseController(w.ResponseWriter).Hijack()
	if e == nil {
		w.status = 101
	}
	return c, b, e
}
