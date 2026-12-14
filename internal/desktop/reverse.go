package desktop

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/MellowYAK/YakRelay/internal/management"
	"github.com/MellowYAK/YakRelay/internal/reverse"
)

func (s *Session) startReverse(key string, p management.Project, native string, auto, reconnect bool) error {
	if !s.localBindingMatches(p){return errLocalBinding}
 if len(native) > 8192 || strings.ContainsAny(native, "\r\n") {
		return fmt.Errorf("Invalid local bearer token")
	}
	if reconnect && !s.transports.stop(key) {
		return fmt.Errorf("Previous connection is still stopping")
	}
	base, user, client := s.base, s.user.Slug, s.client
	token := func(ctx context.Context) (string, error) {
		for !s.mu.TryLock() {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(20 * time.Millisecond):
			}
		}
		defer s.mu.Unlock()
		if s.base != base || s.user.Slug != user {
			return "", fmt.Errorf("Account changed")
		}
		return s.accessTokenLocked(ctx)
	}
	c := transportConfig{Base: base, Account: user, Project: p.Slug, Revision: p.Revision, LocalURL: p.LocalURL}
	c.dynamic = true
	var provider func(context.Context) (string, error)
	if a := s.nativeOAuth[key+"|"+p.Revision]; a != nil {
		provider = a.get
	}
	c.customRunner = func(ctx context.Context, cfg transportConfig, log func(string, string)) error {
		return reverse.RunConfigured(ctx, base, "/api/v1/projects/"+p.Slug+"/tunnel", p.Revision, p.LocalURL, native, provider, client, token, log, cfg.monitor,cfg.limits)
	}
	return s.transports.start(key, c, auto, func(ctx context.Context) (bool, error) { _, e := token(ctx); return e == nil, e })
}
