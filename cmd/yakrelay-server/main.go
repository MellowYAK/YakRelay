// Development-only server process. No public listeners or tunnel admission.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/MellowYAK/YakRelay/internal/buildinfo"
	"github.com/MellowYAK/YakRelay/internal/pilot"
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
		_ = json.NewEncoder(w).Encode(map[string]any{"version": buildinfo.Version, "relay_ready": false, "mode": "development", "ui_mode": "headless", "connections_supported": false})
	}
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { send(w, 200) })
	m.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) { send(w, 503) })
	return m
}

const defaultListen = "127.0.0.1:18776"

// startAddress preserves the original development command for installed units.
// Headless is the default. A UI must be implemented before its flag can succeed.
func startAddress(args []string) (string, error) {
	if len(args) == 2 && args[0] == "serve-dev" {
		return args[1], nil
	}
	if len(args) == 0 || args[0] != "start" {
		return "", fmt.Errorf("usage: yakrelay-server version | start [--headless] [--listen loopback-ip:port]")
	}
	address := defaultListen
	modeSet, listenSet := false, false
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--headless":
			if modeSet {
				return "", fmt.Errorf("duplicate mode")
			}
			modeSet = true
		case "--web-ui":
			return "", fmt.Errorf("web UI not implemented; use headless")
		case "--listen":
			if listenSet || i+1 >= len(args) {
				return "", fmt.Errorf("invalid --listen")
			}
			listenSet = true
			i++
			address = args[i]
		default:
			return "", fmt.Errorf("unknown start option")
		}
	}
	return address, nil
}

func run(args []string, out, errOut io.Writer) int {
	if len(args) == 1 && args[0] == "version" {
		fmt.Fprintln(out, buildinfo.Version)
		return 0
	}
	if len(args) > 0 && args[0] == "admission-serve" {
		return admissionCommand(args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "mcp-serve" {
		return mcpCommand(args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "manage" {
		return managementCommand(args[1:], out, errOut)
	}
	if handled, code := pilotDispatch(args, out, errOut); handled {
		return code
	}
	args, config, err := pilotStart(args)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	raw, err := startAddress(args)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	addr, err := localListen(raw)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	h := handler()
	if config != "" {
		reg, e := pilot.Load(config)
		if e != nil {
			fmt.Fprintln(errOut, "invalid pilot registry")
			return 2
		}
		edge, e := pilot.Handler(reg)
		if e != nil {
			fmt.Fprintln(errOut, "invalid pilot route configuration")
			return 2
		}
		base := h
		h = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
				base.ServeHTTP(w, r)
				return
			}
			edge.ServeHTTP(w, r)
		})
		fmt.Fprintln(out, "Loopback pilot routes configured:", len(reg.Routes))
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	defer ln.Close()
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 8192}
	if config != "" {
		srv.WriteTimeout = 0
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	fmt.Fprintln(out, "Headless development server; relay NOT READY:", ln.Addr())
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
