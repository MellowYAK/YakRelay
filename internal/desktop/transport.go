package desktop

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/MellowYAK/YakRelay/internal/diagnostic"
	"github.com/MellowYAK/YakRelay/internal/management"
 "github.com/MellowYAK/YakRelay/internal/limits"
	"github.com/MellowYAK/YakRelay/internal/pilot"
	"github.com/MellowYAK/YakRelay/internal/traffic"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type transportConfig struct {
	dynamic      bool
 limits limits.Config
	monitor      *traffic.Monitor
	customRunner func(context.Context, transportConfig, func(string, string)) error
	Base         string `json:"base"`
	Account      string `json:"account"`
	Project      string `json:"project"`
	Revision     string `json:"revision"`
	LocalURL     string `json:"local_url"`
	AdapterPort  int    `json:"adapter_port"`
	dir          string
	approval     management.ConnectionStatus
}

var dnsName = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9.-]{0,251}[a-zA-Z0-9]$")

func loadTransport(base, user string, p management.Project, approval management.ConnectionStatus) (transportConfig, error) {
	var c transportConfig
	u, e := url.Parse(base)
	if e != nil || !management.CanonicalBase(base) || !dnsName.MatchString(u.Hostname()) || strings.Contains(u.Hostname(), "..") || !management.ValidSlug(user) || !management.ValidSlug(p.Slug) || !management.ValidRevision(p.Revision) || !approval.Approved {
		return c, fmt.Errorf("Operator approval required for this exact project binding.")
	}
	root, e := os.UserConfigDir()
	if e != nil {
		return c, fmt.Errorf("Private configuration directory unavailable.")
	}
	// Windows LocalAppData is the existing installation root.
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		root = local
	}
	dir := filepath.Join(root, "YakRelayClient", "connections", u.Hostname(), user, p.Slug)
	f, e := os.Open(filepath.Join(dir, "connection.json"))
	if e != nil {
		return c, fmt.Errorf("Approved device files not installed. Ask the relay administrator to enroll this project.")
	}
	defer f.Close()
	d := json.NewDecoder(io.LimitReader(f, 8193))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil {
		return c, fmt.Errorf("Invalid private connection configuration.")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return c, fmt.Errorf("Invalid private connection configuration.")
	}
	if c.Base != base || c.Account != user || c.Project != p.Slug || c.Revision != p.Revision || c.LocalURL != p.LocalURL || c.AdapterPort < 18000 || c.AdapterPort > 18999 || c.AdapterPort == 18779 || approval.RelayPort < 20000 || approval.RelayPort > 29999 || !strings.HasPrefix(approval.SSHAccount, "yakrelay-device-") || !management.ValidSlug(approval.SSHAccount) || len(approval.Pin) != 64 || approval.Revision != c.Revision || approval.LocalURL != c.LocalURL || len(approval.BridgeDigest) != 64 {
		return c, fmt.Errorf("Device configuration does not match the approved reservation.")
	}
	c.dir = dir
	c.approval = approval
	return c, nil
}
func (c transportConfig) file(name string) string { return filepath.Join(c.dir, name) }
func privateValue(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 1025))
	if e != nil || len(b) > 1024 {
		return "", fmt.Errorf("invalid private credential")
	}
	return strings.TrimSpace(string(b)), nil
}

type transportView struct {
	State        string
	Active, Auto bool
	Logs         []string
}
type managedRun struct {
	monitor *traffic.Monitor
	trace   string
	mu      sync.Mutex
	state   string
	logs    []string
	auto    bool
	cancel  context.CancelFunc
	done    chan struct{}
}

func (w *managedRun) log(state, msg string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	diagnostic.Local("component=transport connection=" + w.trace + " event=state_changed state=" + state)
	w.state = state
	w.logs = append(w.logs, time.Now().Format("15:04:05")+" "+msg)
	if len(w.logs) > 30 {
		w.logs = append([]string(nil), w.logs[len(w.logs)-30:]...)
	}
}
func (w *managedRun) view() transportView {
	w.mu.Lock()
	defer w.mu.Unlock()
	active := true
	select {
	case <-w.done:
		active = false
	default:
	}
	return transportView{State: w.state, Active: active, Auto: w.auto, Logs: append([]string(nil), w.logs...)}
}

type transportSupervisor struct {
	mu         sync.Mutex
	workers    map[string]*managedRun
	runner     func(context.Context, transportConfig, func(string, string)) error
	retryDelay time.Duration
 loadLimits func()(limits.Config,error)
}

func newSupervisor() *transportSupervisor {
	return &transportSupervisor{workers: map[string]*managedRun{}, runner: runTransport, retryDelay: 3 * time.Second}
}
func (t *transportSupervisor) view(key string) transportView {
	t.mu.Lock()
	w := t.workers[key]
	t.mu.Unlock()
	if w == nil {
		return transportView{State: "disconnected"}
	}
	return w.view()
}
func (t *transportSupervisor) stop(key string) bool {
	t.mu.Lock()
	w := t.workers[key]
	t.mu.Unlock()
	if w == nil {
		return true
	}
	w.cancel()
	select {
	case <-w.done:
		return true
	case <-time.After(4 * time.Second):
		return false
	}
}
func (t *transportSupervisor) stopAll() {
	t.mu.Lock()
	all := make([]*managedRun, 0, len(t.workers))
	for _, w := range t.workers {
		all = append(all, w)
        w.monitor=nil // drop the local view when signing out or resetting the account
	}
	t.mu.Unlock()
	for _, w := range all {
		if w.cancel!=nil{w.cancel()}
	}
}
func (t *transportSupervisor) shutdown() {
	t.mu.Lock()
	all := make([]*managedRun, 0, len(t.workers))
	for _, w := range t.workers {
		all = append(all, w)
		w.cancel()
	}
	t.mu.Unlock()
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	for _, w := range all {
		select {
		case <-w.done:
		case <-deadline.C:
			return
		}
	}
}
func(t *transportSupervisor) currentLimits()(limits.Config,error){if t.loadLimits!=nil{return t.loadLimits()};return limits.Default(),nil}
func (t *transportSupervisor) start(key string, c transportConfig, auto bool, authorize func(context.Context) (bool, error)) error {
 config,err:=t.currentLimits();if err!=nil{return fmt.Errorf("Local settings invalid: %w",err)};c.limits=config
	t.mu.Lock()
	defer t.mu.Unlock()
	if old := t.workers[key]; old != nil && old.view().Active {
		return fmt.Errorf("Connection already running.")
	}
	// Limit both active and retained worker entries. Prune completed workers only at capacity.
 if config.RetainedConnections>0&&len(t.workers)>=config.RetainedConnections{for k,w:=range t.workers{if !w.view().Active{delete(t.workers,k)}}}
 if config.RetainedConnections>0&&len(t.workers)>=config.RetainedConnections&&t.workers[key]==nil{return fmt.Errorf("Local connection capacity reached.")}
 activeCount:=0;for _,w:=range t.workers{if w.view().Active{activeCount++}}
 if config.ActiveConnections>0&&activeCount>=config.ActiveConnections{return fmt.Errorf("Local active connection capacity reached.")}
 // One independently provisioned pilot per desktop. Never open multiple
	// copies of an approved remote listening port.
	for _, w := range t.workers {
		if !c.dynamic && w.view().Active {
			return fmt.Errorf("Only one approved pilot can run in this preview.")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.monitor = &traffic.Monitor{}
	w := &managedRun{monitor: c.monitor, trace: diagnostic.ID(), state: "starting", auto: auto, cancel: cancel, done: make(chan struct{})}
	diagnostic.Local("component=transport connection=" + w.trace + " event=start_requested")
	t.workers[key] = w
	go func() {
		defer close(w.done)
		defer cancel()
		defer func() {
			if ctx.Err() != nil {
				w.log("disconnected", "Connection stopped.")
			}
		}()
		for failures := 0; ctx.Err() == nil; {
			w.log("checking", "Checking current server approval.")
			ok, e := authorize(ctx)
			if e == nil && !ok {
				w.log("approval_required", "Server approval changed. Connection stopped.")
				return
			}
			if e == nil {
				attempt, stop := context.WithCancel(ctx)
				checked := make(chan struct{})
				revoked := make(chan struct{}, 1)
				go func() {
					defer close(checked)
					timer := time.NewTicker(20 * time.Second)
					defer timer.Stop()
					for {
						select {
						case <-attempt.Done():
							return
						case <-timer.C:
							ok, e := authorize(attempt)
							if e != nil || !ok {
								if e == nil {
									revoked <- struct{}{}
								}
								stop()
								return
							}
						}
					}
				}()
				started := time.Now()
				runner := t.runner
				if c.customRunner != nil {
					runner = c.customRunner
				}
				e = runner(attempt, c, w.log)
				stop()
				<-checked
				select {
				case <-revoked:
					w.log("approval_required", "Server approval revoked or changed.")
					return
				default:
				}
				if ctx.Err() != nil {
					return
				}
				if time.Since(started) > 45*time.Second {
					failures = 0
				}
			}
			if ctx.Err() != nil {
				return
			}
			failures++
			if e != nil {
				w.log("offline", "Connection attempt ended. Check local prerequisites and server approval.")
			}
			if !auto || failures >= 3 {
				w.log("offline", "Connection stopped. Use Reconnect to try again.")
				return
			}
			w.log("reconnecting", "Retrying with the same approved binding.")
			select {
			case <-ctx.Done():
				return
			case <-time.After(t.retryDelay * time.Duration(failures)):
			}
		}
	}()
	return nil
}
func runTransport(ctx context.Context, c transportConfig, log func(string, string)) error {
	if e := verifyTransportFiles(ctx, c); e != nil {
		return e
	}
	native, e := privateValue(c.file("native.token"))
	if e != nil {
		return e
	}
	digest, e := privateValue(c.file("bridge.sha256"))
	if e != nil {
		return e
	}
	if digest != c.approval.BridgeDigest {
		return fmt.Errorf("bridge credential does not match approved binding")
	}
	cert, e := tls.LoadX509KeyPair(c.file("adapter.crt"), c.file("adapter.key"))
	if e != nil || len(cert.Certificate) == 0 {
		return fmt.Errorf("adapter certificate unavailable")
	}
	if fmt.Sprintf("%x", sha256.Sum256(cert.Certificate[0])) != c.approval.Pin {
		return fmt.Errorf("adapter certificate is not approved")
	}
	h, e := pilot.ManagedAdapterObserved(c.LocalURL, digest, native, c.monitor)
	if e != nil {
		return e
	}
	ln, e := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(c.AdapterPort)))
	if e != nil {
		return fmt.Errorf("approved local adapter port is occupied")
	}
	defer ln.Close()
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 32768}
	adapterDone := make(chan error, 1)
	go func() {
		adapterDone <- srv.Serve(tls.NewListener(ln, &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}}))
	}()
	defer srv.Close()
	childCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	child, closeJob, e := startSSH(childCtx, c)
	if e != nil {
		return e
	}
	done := make(chan error, 1)
	go func() { done <- child.Wait() }()
	// This means the owned process started, NOT that remote traffic is verified.
	log("ssh_running", "Owned SSH process and local TLS adapter started. Verify private MCP from the server.")
	select {
	case e = <-done:
		closeJob()
		return e
	case e = <-adapterDone:
		cancel()
		closeJob()
		<-done
		if errors.Is(e, http.ErrServerClosed) {
			return nil
		}
		return e
	case <-ctx.Done():
		cancel()
		closeJob()
		<-done
		return ctx.Err()
	}
}
func localReachable(raw string) bool {
	if !allowedLocalApplication(raw) {
		return false
	}
	u, e := url.Parse(raw)
	if e != nil {
		return false
	}
	c, e := net.DialTimeout("tcp", u.Host, 700*time.Millisecond)
	if e != nil {
		return false
	}
	c.Close()
	return true
}

// localTraffic returns only this signed-in account's owned connection metadata.
func (t *transportSupervisor) localTraffic(prefix string) map[string]traffic.Snapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := map[string]traffic.Snapshot{}
	for key, w := range t.workers {
		if w.monitor!=nil && strings.HasPrefix(key, prefix) {
			out[strings.TrimPrefix(key, prefix)] = w.monitor.Snapshot()
		}
	}
	return out
}
