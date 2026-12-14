package desktop

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/MellowYAK/YakRelay/internal/management"
)

func TestApplicationLinkSeparation(t *testing.T) {
	const raw = "http://localhost:2000/mcp"
	for _, q := range []string{"?access_token=a%2Bb%3D", "?token=a%2Bb%3D"} {
		o, key, err := applicationLink(raw+q)
		if err != nil || o.URL != "http://127.0.0.1:2000/mcp" || key != "a+b=" {
			t.Fatal("link did not yield a clean reservation and local key")
		}
	}
	for _, raw := range []string{raw+"?token=", raw+"?token=x&token=y", raw+"?token=x&foo=y", raw+"?token=x%0a", raw+"?token=x#foo", "http://example.com:2000/mcp?token=x"} {
		if _, _, err := applicationLink(raw); err == nil {
			t.Fatal("ambiguous or nonlocal link accepted")
		}
	}
}

func TestPasteLinkStartsApplicationLogin(t *testing.T) {
	var base string
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mcp":
			if r.Header.Get("Authorization") != "Bearer private-fixture-key" || r.URL.RawQuery != "" {
				t.Error("wrong local credential or query")
			}
			w.WriteHeader(403)
		case "/.well-known/openid-configuration":
			json.NewEncoder(w).Encode(map[string]any{"issuer":base, "authorization_endpoint":base+"/authorize", "token_endpoint":base+"/token", "registration_endpoint":base+"/register", "code_challenge_methods_supported":[]string{"S256"}})
		case "/register":
			if r.Method != http.MethodPost { t.Error("registration expected") }
			io.WriteString(w, `{"client_id":"local-fixture","token_endpoint_auth_method":"none"}`)
		default:
			http.NotFound(w,r)
		}
	}))
	defer app.Close()
	base = app.URL
	s := New()
	defer s.transports.stopAll()
	s.base = "https://relay.example.invalid"
	s.user = management.User{Slug:"owner"}
	s.access, s.expires = "relay-session", time.Now().Add(time.Hour)
	var projects []management.Project
	created := 0
	s.client = &http.Client{Transport:roundTripFunc(func(r *http.Request)(*http.Response,error){
		if r.URL.Path != "/api/v1/projects" || r.Header.Get("Authorization")!="Bearer relay-session" { t.Fatal("unexpected relay request") }
		var data any = projects
		if r.Method == "POST" {
			body,_ := io.ReadAll(r.Body)
			var p management.Project
			if strings.Contains(string(body),"private-fixture-key") || json.Unmarshal(body,&p)!=nil || p.LocalURL!=base+"/mcp" || p.Name=="" { t.Fatal("unsafe or missing reservation") }
			p.Slug,p.Revision = p.Name, strings.Repeat("a",32)
			p.Connection = &management.ConnectionStatus{Transport:"https",Approved:true,State:"dynamic_ready"}
			projects = append(projects,p)
			created++
			data = p
		}
		raw,_ := json.Marshal(data)
		return &http.Response{StatusCode:200, Body:io.NopCloser(strings.NewReader(string(raw))),Header:make(http.Header)},nil
	})}
	var pending *nativeFlow
	for i:=0;i<2;i++ {
		form:=url.Values{"local_url":{base+"/mcp?token=private-fixture-key"}}
		r:=httptest.NewRequest("POST",s.URL()+"add",strings.NewReader(form.Encode()))
		r.Header.Set("Origin","http://"+Address)
		r.Header.Set("Content-Type","application/x-www-form-urlencoded")
		w:=httptest.NewRecorder()
		s.Handler().ServeHTTP(w,r)
		if i==1 {
			if created!=1 || s.nativePending!=pending || !strings.Contains(w.Body.String(),"Cancel approval") || !strings.Contains(w.Body.String(),"Save key and connect") || !strings.Contains(w.Body.String(),"name=\"native_token\"") || strings.Contains(w.Body.String(),"/authorize?"){t.Fatal("duplicate sign-in replaced pending approval")}
			continue
		}
		pending=s.nativePending
		if pending!=nil && len(projects)==1 {
			keyForm:=url.Values{"slug":{projects[0].Slug},"revision":{projects[0].Revision},"expected_url":{projects[0].LocalURL},"native_token":{"AABB11223344"}}
			req:=httptest.NewRequest("POST",s.URL()+"save_key",strings.NewReader(keyForm.Encode()))
			req.Header.Set("Origin","http://"+Address)
			req.Header.Set("Content-Type","application/x-www-form-urlencoded")
			response:=httptest.NewRecorder()
			s.Handler().ServeHTTP(response,req)
			if !strings.Contains(response.Body.String(),"Approval code detected") || s.nativePending!=pending || strings.Contains(response.Body.String(),"AABB11223344"){t.Fatal("pairing code not handled locally")}
		}
		if w.Code!=200 || created!=1 || s.nativePending==nil || s.nativePending.ClientID!="local-fixture" || !strings.Contains(w.Body.String(),"/authorize?") || strings.Contains(w.Body.String(),"private-fixture-key") || s.transports.view(s.transportKey(projects[0].Slug)).Active {
			t.Fatalf("expected automatic login before tunnel on attempt %d, status %d, reservations %d",i,w.Code,created)
		}
	}
}
