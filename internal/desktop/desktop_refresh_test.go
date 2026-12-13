package desktop

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestAccessRefreshUsesRotatedToken(t *testing.T) {
	s := New()
	s.base = "https://relay.example.invalid"
	s.access = "old-access"
	s.refresh = "old-refresh"
	s.expires = time.Now().Add(-time.Second)
	refreshes := 0
	s.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body := `{"ok":true}`
		if r.URL.Path == "/auth/realms/yakrelay/protocol/openid-connect/token" {
			b, _ := io.ReadAll(r.Body)
			v, _ := url.ParseQuery(string(b))
			if v.Get("grant_type") != "refresh_token" || v.Get("refresh_token") != "old-refresh" {
				t.Error("wrong refresh grant")
			}
			refreshes++
			body = `{"access_token":"new-access","refresh_token":"new-refresh","expires_in":300,"token_type":"Bearer"}`
		} else if r.Header.Get("Authorization") != "Bearer new-access" {
			t.Error("API request did not use refreshed token")
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	var result map[string]bool
	if err := s.api(context.Background(), "GET", "/api/v1/me", nil, &result); err != nil || !result["ok"] {
		t.Fatal("refresh and API request failed", err)
	}
	if refreshes != 1 || s.refresh != "new-refresh" || s.access != "new-access" {
		t.Fatal("tokens not rotated in memory")
	}
	if err := s.api(context.Background(), "GET", "/api/v1/me", nil, &result); err != nil || refreshes != 1 {
		t.Fatal("unexpected second refresh", err)
	}
}

func TestTrayHandshakeRejectsEOF(t *testing.T) {
	t.Setenv("YAKRELAY_TRAY_HANDSHAKE", "1")
	if err := Serve(strings.NewReader(""), io.Discard); err == nil || !strings.Contains(err.Error(), "handshake") {
		t.Fatal("uncontained startup accepted", err)
	}
	if err := Serve(strings.NewReader("N"), io.Discard); err == nil || !strings.Contains(err.Error(), "handshake") {
		t.Fatal("incorrect startup handshake accepted", err)
	}
}
