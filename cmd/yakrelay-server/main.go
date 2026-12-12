// Development-only server process. No public listeners or tunnel admission.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/MellowYAK/YakRelay/internal/buildinfo"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

func localListen(raw string) (string, error) {
	host, port, err := net.SplitHostPort(raw)
	if err != nil || (host != "127.0.0.1" && host != "::1") {
		return "", fmt.Errorf("development server requires a literal loopback address and explicit port")
	}
	p, err := strconv.ParseUint(port, 10, 16)
	if err != nil || p == 0 {
		return "", fmt.Errorf("port must be 1-65535")
	}
	return net.JoinHostPort(host, strconv.FormatUint(p, 10)), nil
}
func handler() http.Handler {
	m := http.NewServeMux()
	send := func(w http.ResponseWriter, status int) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"version": buildinfo.Version, "relay_ready": false, "mode": "development"})
	}
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { send(w, 200) })
	m.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) { send(w, 503) })
	return m
}
func run(args []string, out, errOut io.Writer) int {
	if len(args) == 1 && args[0] == "version" {
		fmt.Fprintln(out, buildinfo.Version)
		return 0
	}
	if len(args) != 2 || args[0] != "serve-dev" {
		fmt.Fprintln(errOut, "Usage: yakrelay-server version | serve-dev <loopback-ip:port>")
		return 2
	}
	addr, err := localListen(args[1])
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	defer ln.Close()
	srv := &http.Server{Handler: handler(), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 8192}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	fmt.Fprintln(out, "Development liveness only; relay NOT READY:", ln.Addr())
	select {
	case err = <-done:
		if err != http.ErrServerClosed {
			fmt.Fprintln(errOut, err)
			return 1
		}
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err = srv.Shutdown(shutdown); err != nil {
			_ = srv.Close()
			fmt.Fprintln(errOut, err)
			return 1
		}
		if err = <-done; err != http.ErrServerClosed {
			fmt.Fprintln(errOut, err)
			return 1
		}
	}
	return 0
}
func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
