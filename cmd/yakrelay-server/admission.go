package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/MellowYAK/YakRelay/internal/admission"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func admissionCommand(args []string, out, errOut io.Writer) int {
	fail := func(s string) int { fmt.Fprintln(errOut, s); return 2 }
	if len(args) != 2 {
		return fail("usage: admission-serve <private-config> <loopback-address>")
	}
	addr, e := localListen(args[1])
	if e != nil {
		return fail("loopback required")
	}
	f, e := os.Open(args[0])
	if e != nil {
		return fail("admission config unavailable")
	}
	defer f.Close()
	var cfg admission.Config
	d := json.NewDecoder(io.LimitReader(f, 8193))
	d.DisallowUnknownFields()
	if d.Decode(&cfg) != nil {
		return fail("invalid admission config")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return fail("trailing config")
	}
	g, e := admission.New(cfg)
	if e != nil {
		return fail("invalid admission policy")
	}
	ln, e := net.Listen("tcp", addr)
	if e != nil {
		return fail("admission listener unavailable")
	}
	defer ln.Close()
	srv := &http.Server{Handler: g.Handler(), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 8192}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	fmt.Fprintln(out, "Private FRP admission hook on", ln.Addr())
	select {
	case e = <-done:
		if e != http.ErrServerClosed {
			return fail("admission stopped unexpectedly")
		}
	case <-ctx.Done():
		shut, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if srv.Shutdown(shut) != nil {
			srv.Close()
			return fail("shutdown failed")
		}
	}
	return 0
}
