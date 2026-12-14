package reverse

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/MellowYAK/YakRelay/internal/diagnostic"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/MellowYAK/YakRelay/internal/origin"
 "github.com/MellowYAK/YakRelay/internal/limits"
	"github.com/MellowYAK/YakRelay/internal/traffic"
	"github.com/coder/websocket"
)

// Run connects over HTTPS/WSS with an existing desktop account token.
// The native credential remains on this device and is never sent to relay.
func Run(ctx context.Context, base, path, revision, local, native string, client *http.Client, token func(context.Context) (string, error), log func(string, string)) error {
	return RunWithNative(ctx, base, path, revision, local, native, nil, client, token, log)
}

func RunWithNative(ctx context.Context, base, path, revision, local, native string, provider func(context.Context) (string, error), client *http.Client, token func(context.Context) (string, error), log func(string, string)) error {
	return RunObserved(ctx, base, path, revision, local, native, provider, client, token, log, nil)
}
func RunObserved(ctx context.Context, base, path, revision, local, native string, provider func(context.Context) (string, error), client *http.Client, token func(context.Context) (string, error), log func(string, string), monitor *traffic.Monitor) error {
 return RunConfigured(ctx,base,path,revision,local,native,provider,client,token,log,monitor,limits.Default())
}
func RunConfigured(ctx context.Context, base, path, revision, local, native string, provider func(context.Context) (string, error), client *http.Client, token func(context.Context) (string, error), log func(string, string), monitor *traffic.Monitor, config limits.Config) error {
 if err:=config.Validate();err!=nil{return err}
	if !safeRelayURL(base,path){return errors.New("invalid HTTPS relay endpoint")}
 o, e := origin.Parse(local)
	if e != nil || o.URL != local || !strings.HasPrefix(local, "http://") {
		return errors.New("unsupported local endpoint")
	}
	if len(native) > 8192 || strings.ContainsAny(native, "\r\n") {
		return errors.New("invalid native bearer")
	}
	access, e := token(ctx)
	if e != nil {
		return e
	}
	h := http.Header{"Authorization": {"Bearer " + access}, "X-YakRelay-Revision": {revision}}
	if client==nil{client=http.DefaultClient}
 relayClient:=*client
 relayClient.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}
 c, resp, e := websocket.Dial(ctx, base+path, &websocket.DialOptions{HTTPClient: &relayClient, HTTPHeader: h})
	if e != nil {
		if resp != nil && resp.Body != nil {
			resp.Body.Close()
		}
		return errors.New("relay refused tunnel")
	}
	defer c.CloseNow()
	c.SetReadLimit(maxFrame)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	localClient := &http.Client{Transport: &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 3 * time.Second}).DialContext, DisableKeepAlives: true, ResponseHeaderTimeout: 15 * time.Second, MaxResponseHeaderBytes: 65536}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer localClient.CloseIdleConnections()
	log("tunnel_connected", "Authenticated outbound HTTPS tunnel connected. Public OAuth is a separate check.")
	var mu sync.Mutex
	active := map[uint64]context.CancelFunc{}
 budget:=requestBudget{config:config}
	defer func() {
		mu.Lock()
		defer mu.Unlock()
		for _, stop := range active {
			stop()
		}
	}()
	go func() {
		t := time.NewTicker(20 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				access, e := token(ctx)
				if e != nil || write(ctx, c, frame{Kind: "renew", Token: access}) != nil {
					cancel()
					return
				}
			}
		}
	}()
	for {
		f, e := read(ctx, c)
		if e != nil {
			return e
		}
		switch f.Kind {
		case "renewed":
		case "cancel":
			mu.Lock()
			if stop := active[f.ID]; stop != nil {
				stop()
			}
			mu.Unlock()
		case "request":
			if f.ID == 0 || f.Token!="" || f.Code!=0 || !config.WithinRequest(len(f.Body),MaxBody) || (f.Method != "GET" && f.Method != "POST" && f.Method != "DELETE") {
				return errors.New("invalid request frame")
			}
if !budget.allow(time.Now()){return errors.New("relay request budget exceeded")}
			mu.Lock()
			if !config.WithinStreams(len(active),maxStreams) || active[f.ID] != nil {
				mu.Unlock()
				return errors.New("relay stream limit")
			}
			var qctx context.Context;var stop context.CancelFunc
 if seconds:=config.ContextSeconds(f.Method);seconds>0{qctx,stop=context.WithTimeout(ctx,time.Duration(seconds)*time.Second)}else{qctx,stop=context.WithCancel(ctx)}
			active[f.ID] = stop
			mu.Unlock()
			go func(f frame) {
				start := time.Now()
				observation := monitor.Begin(f.Method, f.Body)
				defer observation.End()
				diagnostic.Local(fmt.Sprintf("component=reverse_client stream=%d event=origin_request_start method=%s native_bearer_configured=%t", f.ID, f.Method, native != "" || provider != nil))
				defer func() {
					diagnostic.Local(fmt.Sprintf("component=reverse_client stream=%d event=origin_request_end duration_ms=%d", f.ID, time.Since(start).Milliseconds()))
				}()
				defer func() { stop(); mu.Lock(); delete(active, f.ID); mu.Unlock() }()
				send := func(v frame) bool {
					v.ID = f.ID
					if write(qctx, c, v) != nil {
						return false
					}
					if v.Kind == "head" {
						observation.Status(v.Code)
					}
					if v.Kind == "data" {
						observation.Send(len(v.Body))
					}
					return true
				}
				req, e := http.NewRequestWithContext(qctx, f.Method, local, bytes.NewReader(f.Body))
				if e != nil {
					send(frame{Kind: "error"})
					return
				}
				req.Header = configuredHeaders(f.Header,false,config)
				credential := native
				if provider != nil {
					var err error
					credential, err = provider(qctx)
					if err != nil || credential == "" || len(credential) > 8192 || strings.ContainsAny(credential, "\r\n") {
						diagnostic.Local(fmt.Sprintf("component=reverse_client stream=%d event=native_authorization_unavailable", f.ID))
						if send(frame{Kind: "head", Code: 403, Header: http.Header{"Content-Type": {"text/plain"}}}) {
							send(frame{Kind: "data", Body: []byte("Local application authorization expired. Reconnect in YakRelay.")})
							send(frame{Kind: "end"})
						}
						return
					}
				}
				if credential != "" {
					req.Header.Set("Authorization", "Bearer "+credential)
				}
				res, e := localClient.Do(req)
				if e != nil {
					reason := "transport_failed"
					if errors.Is(e, context.Canceled) {
						reason = "cancelled"
					} else if errors.Is(e, context.DeadlineExceeded) {
						reason = "timeout"
					} else {
						var ne net.Error
						if errors.As(e, &ne) && ne.Timeout() {
							reason = "timeout"
						}
					}
					diagnostic.Local(fmt.Sprintf("component=reverse_client stream=%d event=origin_failed reason=%s", f.ID, reason))
					send(frame{Kind: "error"})
					return
				}
				diagnostic.Local(fmt.Sprintf("component=reverse_client stream=%d event=origin_response status=%d", f.ID, res.StatusCode))
				defer res.Body.Close()
				if !send(frame{Kind: "head", Code: res.StatusCode, Header: configuredHeaders(res.Header,true,config)}) {
					return
				}
				buf := make([]byte, 32768)
                var sentBytes int64
				for {
					n, e := res.Body.Read(buf)
                    if config.ResponseBytes>0&&int64(n)>config.ResponseBytes-sentBytes{send(frame{Kind:"error"});return};sentBytes+=int64(n)
					if n > 0 && !send(frame{Kind: "data", Body: buf[:n]}) {
						return
					}
					if e == io.EOF {
						send(frame{Kind: "end"})
						return
					}
					if e != nil {
						send(frame{Kind: "error"})
						return
					}
				}
			}(f)
		default:
			return errors.New("unexpected relay frame")
		}
	}
}
