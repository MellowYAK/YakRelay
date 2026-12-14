package desktop

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestNativeOAuthDiscoveryExchangeAndRefresh(t *testing.T) {
	var base string
	var refreshes int
	verifier:="fixture-verifier"
	srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		w.Header().Set("Content-Type","application/json")
		switch r.URL.Path {
		case "/mcp":
			if r.Header.Get("Authorization")!="Bearer fixture-access" {
				w.Header().Set("WWW-Authenticate",`Bearer resource_metadata="`+base+`/.well-known/oauth-protected-resource/mcp", scope="read"`)
				w.WriteHeader(401);return
			}
			w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18","serverInfo":{"name":"fixture"}}}`))
		case "/.well-known/oauth-protected-resource/mcp":
			json.NewEncoder(w).Encode(map[string]any{"resource":base+"/mcp","authorization_servers":[]string{base}})
		case "/.well-known/oauth-authorization-server":
			json.NewEncoder(w).Encode(map[string]any{"issuer":base,"authorization_endpoint":base+"/authorize","token_endpoint":base+"/token","registration_endpoint":base+"/register","code_challenge_methods_supported":[]string{"S256"},"token_endpoint_auth_methods_supported":[]string{"none"}})
		case "/register":
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body)!=nil||body["token_endpoint_auth_method"]!="none"{t.Error("bad registration")}
			w.Write([]byte(`{"client_id":"fixture-client","token_endpoint_auth_method":"none"}`))
		case "/token":
			if r.ParseForm()!=nil||r.Form.Get("resource")!=base+"/mcp"||r.Form.Get("client_id")!="fixture-client"{t.Error("bad token request")}
			if r.Form.Get("grant_type")=="authorization_code"{
				if r.Form.Get("code_verifier")!=verifier||r.Form.Get("code")!="fixture-code"{t.Error("bad PKCE exchange")}
			}else if r.Form.Get("grant_type")=="refresh_token"{
				if r.Form.Get("refresh_token")!="fixture-refresh"{t.Error("bad refresh")}
				refreshes++
			}else{t.Error("unexpected grant")}
			w.Write([]byte(`{"access_token":"fixture-access","refresh_token":"fixture-refresh","token_type":"Bearer","expires_in":300}`))
		default:t.Error("unexpected route",r.URL.Path);http.NotFound(w,r)
		}
	}))
	defer srv.Close()
	base=srv.URL
	ctx,cancel:=context.WithTimeout(context.Background(),10*time.Second);defer cancel()
	var ch nativeChallenge
	if got:=probeLocalMCPChallenge(ctx,base+"/mcp",&ch);nativeProbePassed(got)||ch.Status!=401{t.Fatal("expected challenge",got)}
	if fallback,err:=discoverNative(ctx,base+"/mcp",nativeChallenge{Status:403});err!=nil||fallback.Issuer!=base{t.Fatal("missing challenge should use matching local metadata",err)}
	plan,e:=discoverNative(ctx,base+"/mcp",ch)
	if e!=nil||plan.Scope!="read"{t.Fatal("discovery failed",e)}
	id,e:=registerNative(ctx,plan);if e!=nil||id!="fixture-client"{t.Fatal("registration failed",e)}
	f:=nativeFlow{Plan:plan,Verifier:verifier,State:"fixture-state",ClientID:id}
	u,e:=url.Parse(f.target());sum:=sha256.Sum256([]byte(verifier))
	if e!=nil||u.Query().Get("code_challenge")!=base64.RawURLEncoding.EncodeToString(sum[:])||u.Query().Get("state")!=f.State||u.Query().Get("redirect_uri")!=nativeCallbackURL||u.Query().Get("resource")!=base+"/mcp"{t.Fatal("invalid authorize URL")}
	tok,e:=nativeExchange(ctx,plan,url.Values{"grant_type":{"authorization_code"},"client_id":{id},"code":{"fixture-code"},"code_verifier":{verifier},"redirect_uri":{nativeCallbackURL}})
	if e!=nil||!nativeProbePassed(probeLocalMCP(ctx,base+"/mcp",tok.Access)){t.Fatal("authenticated probe failed",e)}
	a:=nativeAccess{Plan:plan,ClientID:id,Access:tok.Access,Refresh:tok.Refresh,Until:time.Now().Add(-time.Second)}
	if v,e:=a.get(ctx);e!=nil||v!=tok.Access||refreshes!=1{t.Fatal("refresh failed",e)}
	if _,e:=a.get(ctx);e!=nil||refreshes!=1{t.Fatal("unnecessary refresh")}
}
func TestNativeOAuthRejectsUnsafeOrUnsupported(t *testing.T){
	local,_:=url.Parse("http://127.0.0.1:12345/mcp")
	for _,v:=range []string{"http://127.0.0.1:9999/token","http://example.org/token","https://u:p@example.org/token","https://example.org/token?x=1","https://example.org/token#fragment","https://example.org:8443/token"}{
		if _,e:=nativeURL(v,local);e==nil{t.Fatal("unsafe URL accepted")}
	}
	for _,v:=range []string{"127.0.0.1","10.0.0.1","169.254.169.254","::1","fc00::1","100.64.0.1","::ffff:192.168.1.1","64:ff9b::a00:1"}{
		if publicNativeIP(netip.MustParseAddr(v)){t.Fatal("nonpublic address accepted")}
	}
	denied:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.WriteHeader(403)}))
	defer denied.Close()
	if _,e:=discoverNative(context.Background(),denied.URL+"/mcp",nativeChallenge{Status:403});e==nil{t.Fatal("invented OAuth from naked 403")}
	s:=New();s.nativePending=&nativeFlow{Slug:"demo",State:"fixture",Until:time.Now().Add(time.Minute)}
	s.cancelNativePending("other");if s.nativePending==nil{t.Fatal("unrelated pending grant cleared")}
	s.cancelNativePending("demo");if s.nativePending!=nil{t.Fatal("pending authorization not cleared")}
	w:=httptest.NewRecorder();s.nativeCallback(w,httptest.NewRequest("GET","http://"+Address+"/native/callback?state=fixture&code=fixture",nil))
	if w.Code!=400||!strings.Contains(w.Body.String(),"expired"){t.Fatal("replayed callback accepted")}
}
