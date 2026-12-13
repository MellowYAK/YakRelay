package management

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type OIDC struct {
	Issuer, ClientID, Secret, Audience, AuthorizedParty, RequiredScope string
	Client                                                             *http.Client
}

func (o OIDC) Subject(ctx context.Context, token string) (string, error) {
	deny := errors.New("inactive or invalid identity")
	u, e := url.Parse(o.Issuer)
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || strings.HasSuffix(o.Issuer, "/") {
		return "", deny
	}
	values := url.Values{"token": {token}, "token_type_hint": {"access_token"}}
	// An exact resource URL contains ':' and cannot be used as a raw HTTP Basic
	// username. Keycloak accepts client_secret_post for this dedicated client.
	resourceClient := o.ClientID == o.Audience && strings.HasPrefix(o.ClientID, "https://")
	if resourceClient {
		values.Set("client_id", o.ClientID)
		values.Set("client_secret", o.Secret)
	}
	req, e := http.NewRequestWithContext(ctx, "POST", o.Issuer+"/protocol/openid-connect/token/introspect", strings.NewReader(values.Encode()))
	if e != nil {
		return "", deny
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if !resourceClient {
		req.SetBasicAuth(o.ClientID, o.Secret)
	}
	c := o.Client
	if c == nil {
		c = &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{Proxy: nil}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	res, e := c.Do(req)
	if e != nil {
		return "", deny
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", deny
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, 65537))
	if e != nil || len(b) > 65536 {
		return "", deny
	}
	var v struct {
		Active    bool            `json:"active"`
		Issuer    string          `json:"iss"`
		Subject   string          `json:"sub"`
		AZP       string          `json:"azp"`
		Audience  json.RawMessage `json:"aud"`
		Expiry    int64           `json:"exp"`
		Scope     string          `json:"scope"`
		NotBefore int64           `json:"nbf"`
		Type      string          `json:"typ"`
	}
	if json.Unmarshal(b, &v) != nil || !v.Active || v.Issuer != o.Issuer || v.Subject == "" || len(v.Subject) > 255 || v.AZP != o.AuthorizedParty || v.Expiry <= time.Now().Unix() || v.Type != "Bearer" || v.NotBefore > time.Now().Unix() {
		return "", deny
	}
	if o.RequiredScope != "" {
		found := false
		for _, scope := range strings.Fields(v.Scope) {
			if scope == o.RequiredScope {
				found = true
			}
		}
		if !found {
			return "", deny
		}
	}
	var s string
	var aud []string
	if json.Unmarshal(v.Audience, &s) == nil {
		aud = []string{s}
	} else if json.Unmarshal(v.Audience, &aud) != nil {
		return "", deny
	}
	for _, a := range aud {
		if a == o.Audience {
			return v.Subject, nil
		}
	}
	return "", deny
}
