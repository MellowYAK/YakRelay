package desktop

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MellowYAK/YakRelay/internal/diagnostic"
)

const nativeCallbackURL = "http://" + Address + "/native/callback"
var errNative = errors.New("application sign-in unavailable")
var challengeMetadata = regexp.MustCompile(`(?i)(?:^|[ ,])resource_metadata="([^"]+)"`)
var challengeScope = regexp.MustCompile(`(?i)(?:^|[ ,])scope="([^"]*)"`)

type nativePlan struct {
	Resource, Issuer, Authorize, Token, Register, Scope string
	RequirePublicConfirmation bool
}
type nativeFlow struct {
	Plan nativePlan
	State, Verifier, ClientID, Slug, Revision, Account, Base string
	Until time.Time
	Auto bool
}
type nativeAccess struct {
 vaultKey string
	mu sync.Mutex
	failed atomic.Bool
	Plan nativePlan
	ClientID, Access, Refresh string
	Until time.Time
}
type nativeToken struct {
	Access string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Type string `json:"token_type"`
	Expires int `json:"expires_in"`
}
func sameNativeOrigin(a,b *url.URL) bool {
	return a.Scheme == b.Scheme && strings.EqualFold(a.Host,b.Host)
}
func nativeURL(raw string, local *url.URL) (*url.URL,error) {
	u,e:=url.Parse(raw)
	if e!=nil || u.User!=nil || u.Host=="" || u.Opaque!="" || u.Fragment!="" || u.RawQuery!="" || u.ForceQuery || strings.ContainsAny(raw,"\\\r\n\t") { return nil,errNative }
	if sameNativeOrigin(u,local) { return u,nil }
	if u.Scheme!="https" || u.Port()!="" && u.Port()!="443" { return nil,errNative }
	return u,nil
}
func publicNativeIP(ip netip.Addr) bool {
	ip=ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() { return false }
	for _,r:=range []string{"100.64.0.0/10","192.0.0.0/24","192.0.2.0/24","198.18.0.0/15","198.51.100.0/24","203.0.113.0/24","240.0.0.0/4","2001:db8::/32","64:ff9b::/96","64:ff9b:1::/48","2002::/16","2001::/32"} { if netip.MustParsePrefix(r).Contains(ip) { return false } }
	return true
}
// No proxies, redirects or DNS rebinding. Only the selected local authority
// or public HTTPS addresses are allowed for authorization metadata/exchanges.
func nativeClient(local *url.URL) *http.Client {
	d:=&net.Dialer{Timeout:3*time.Second}
	t:=&http.Transport{Proxy:nil,DisableKeepAlives:true,ResponseHeaderTimeout:5*time.Second,MaxResponseHeaderBytes:65536,TLSHandshakeTimeout:5*time.Second}
	t.DialContext=func(ctx context.Context,network,address string)(net.Conn,error){
		host,port,e:=net.SplitHostPort(address);if e!=nil{return nil,errNative}
		if strings.EqualFold(host,local.Hostname()) && port==local.Port(){return d.DialContext(ctx,network,address)}
		if port!="443"{return nil,errNative}
		ips,e:=net.DefaultResolver.LookupNetIP(ctx,"ip",host);if e!=nil||len(ips)==0{return nil,errNative}
		for _,ip:=range ips{if !publicNativeIP(ip){return nil,errNative}}
		for _,ip:=range ips{c,e:=d.DialContext(ctx,network,net.JoinHostPort(ip.String(),port));if e==nil{return c,nil}}
		return nil,errNative
	}
	return &http.Client{Timeout:7*time.Second,Transport:t,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
}
func nativeJSON(ctx context.Context,c *http.Client,method,target,ctype string,body io.Reader,out any) error {
	r,e:=http.NewRequestWithContext(ctx,method,target,body);if e!=nil{return errNative}
	r.Header.Set("Accept","application/json");if ctype!=""{r.Header.Set("Content-Type",ctype)}
	resp,e:=c.Do(r);if e!=nil{return errNative};defer resp.Body.Close()
	if resp.StatusCode<200||resp.StatusCode>=300{return errNative}
	b,e:=io.ReadAll(io.LimitReader(resp.Body,65537));if e!=nil||len(b)>65536||json.Unmarshal(b,out)!=nil{return errNative};return nil
}
func hasNative(v []string,s string)bool{for _,x:=range v{if x==s{return true}};return false}

// Supports RFC 9728 resource metadata and RFC 8414 authorization metadata,
// public-client dynamic registration and S256. Unsupported providers use the
// explicit application key route instead of guessing credentials.
func discoverNative(ctx context.Context,resource string,ch nativeChallenge)(nativePlan,error){
	local,e:=url.Parse(resource);if e!=nil{return nativePlan{},errNative}
	if ch.Status!=401&&ch.Status!=403{return nativePlan{},errNative}
	// Some applications omit WWW-Authenticate. Only try well-known
	// metadata on the selected origin, and still require an exact resource match.
	if ch.Header != "" && !strings.HasPrefix(strings.ToLower(strings.TrimSpace(ch.Header)),"bearer"){return nativePlan{},errNative}
	m:=challengeMetadata.FindStringSubmatch(ch.Header)
	if len(m)==0 && strings.Contains(strings.ToLower(ch.Header),"resource_metadata"){return nativePlan{},errNative}
	candidates:=[]string{}
	if len(m)==2{candidates=append(candidates,m[1])}else{
		base:=local.Scheme+"://"+local.Host
		if local.Path!="/"{candidates=append(candidates,base+"/.well-known/oauth-protected-resource"+local.Path)}
		candidates=append(candidates,base+"/.well-known/oauth-protected-resource")
	}
	c:=nativeClient(local);defer c.CloseIdleConnections()
	var pr struct{Resource string `json:"resource"`; Servers []string `json:"authorization_servers"`}
	found:=false
	for _,raw:=range candidates{
		u,e:=nativeURL(raw,local);if e!=nil||!sameNativeOrigin(u,local){continue}
		pr.Resource="";pr.Servers=nil
		if nativeJSON(ctx,c,"GET",u.String(),"",nil,&pr)==nil {
			if pr.Resource!=resource || len(pr.Servers)!=1 {return nativePlan{},errNative}
			found=true
			break
		}
	}
	// Older MCP servers advertise authorization metadata directly. Never
	// replace an explicit resource metadata challenge with a guessed issuer.
	if !found && len(m)!=0 { return nativePlan{},errNative }
	issuers := pr.Servers
	if !found {
		root := local.Scheme + "://" + local.Host
		issuers = []string{root}
		if local.Path!="/" { issuers=append(issuers,resource) }
	}
	for _,id := range issuers {
		issuer,err := nativeURL(id,local)
		if err!=nil || issuer.RawPath!="" || issuer.String()!=id {return nativePlan{},errNative}
		path:=strings.TrimSuffix(issuer.Path,"/")
		base:=issuer.Scheme+"://"+issuer.Host
		paths:=[]string{"/.well-known/oauth-authorization-server"+path,"/.well-known/openid-configuration"+path}
		if path!="" {paths=append(paths,path+"/.well-known/openid-configuration")}
		for _,route:=range paths {
			if ctx.Err()!=nil { return nativePlan{},errNative }
			var a nativeServerMetadata
			if nativeJSON(ctx,c,http.MethodGet,base+route,"",nil,&a)!=nil {continue}
			if a.Issuer!=id && !(issuer.Path=="" && a.Issuer==id+"/"){return nativePlan{},errNative}
			if a.Register==""||!hasNative(a.PKCE,"S256")||len(a.Methods)>0&&!hasNative(a.Methods,"none"){continue}
			return checkedNativePlan(ctx,resource,ch,local,issuer,a)
		}
	}
	return nativePlan{},errNative
}

type nativeServerMetadata struct {
	Issuer string `json:"issuer"`
	Auth string `json:"authorization_endpoint"`
	Token string `json:"token_endpoint"`
	Register string `json:"registration_endpoint"`
	PKCE []string `json:"code_challenge_methods_supported"`
	Methods []string `json:"token_endpoint_auth_methods_supported"`
}

func checkedNativePlan(ctx context.Context,resource string,ch nativeChallenge,local,issuer *url.URL,a nativeServerMetadata)(nativePlan,error) {
	for _,raw:=range []string{a.Auth,a.Token,a.Register}{u,e:=nativeURL(raw,local);if e!=nil||!sameNativeOrigin(u,issuer){return nativePlan{},errNative}}
	if !sameNativeOrigin(issuer,local){ips,e:=net.DefaultResolver.LookupNetIP(ctx,"ip",issuer.Hostname());if e!=nil||len(ips)==0{return nativePlan{},errNative};for _,ip:=range ips{if !publicNativeIP(ip){return nativePlan{},errNative}}}
	scope:="";if v:=challengeScope.FindStringSubmatch(ch.Header);len(v)==2&&len(v[1])<=1024{scope=v[1]}
	return nativePlan{Resource:resource,Issuer:a.Issuer,Authorize:a.Auth,Token:a.Token,Register:a.Register,Scope:scope,RequirePublicConfirmation:len(a.Methods)==0},nil
}
func registerNative(ctx context.Context,p nativePlan)(string,error){
	local,_:=url.Parse(p.Resource);c:=nativeClient(local);defer c.CloseIdleConnections()
	b,_:=json.Marshal(map[string]any{"client_name":"YakRelay","application_type":"native","redirect_uris":[]string{nativeCallbackURL},"grant_types":[]string{"authorization_code","refresh_token"},"response_types":[]string{"code"},"token_endpoint_auth_method":"none"})
	var reg struct{ID string `json:"client_id"`; Secret string `json:"client_secret"`; Method string `json:"token_endpoint_auth_method"`}
	if nativeJSON(ctx,c,"POST",p.Register,"application/json",strings.NewReader(string(b)),&reg)!=nil||reg.ID==""||len(reg.ID)>1024||reg.Secret!=""||p.RequirePublicConfirmation&&reg.Method!="none"||reg.Method!=""&&reg.Method!="none"{return "",errNative}
	return reg.ID,nil
}
func (f nativeFlow) target()string{
	u,_:=url.Parse(f.Plan.Authorize);sum:=sha256.Sum256([]byte(f.Verifier))
	q:=url.Values{"response_type":{"code"},"client_id":{f.ClientID},"redirect_uri":{nativeCallbackURL},"state":{f.State},"code_challenge":{base64.RawURLEncoding.EncodeToString(sum[:])},"code_challenge_method":{"S256"},"resource":{f.Plan.Resource}}
	if f.Plan.Scope!=""{q.Set("scope",f.Plan.Scope)}
	u.RawQuery=q.Encode();return u.String()
}
func nativeExchange(ctx context.Context,p nativePlan,form url.Values)(nativeToken,error){
	local,_:=url.Parse(p.Resource);c:=nativeClient(local);defer c.CloseIdleConnections();form.Set("resource",p.Resource)
	var t nativeToken
	if nativeJSON(ctx,c,"POST",p.Token,"application/x-www-form-urlencoded",strings.NewReader(form.Encode()),&t)!=nil||t.Access==""||len(t.Access)>8192||strings.ContainsAny(t.Access,"\r\n")||len(t.Refresh)>16384||strings.ContainsAny(t.Refresh,"\r\n")||!strings.EqualFold(t.Type,"Bearer")||t.Expires<0||t.Expires>86400{return nativeToken{},errNative}
	if t.Expires==0{t.Expires=300};return t,nil
}
func (a *nativeAccess) get(ctx context.Context)(string,error){
	a.mu.Lock();defer a.mu.Unlock()
	if time.Until(a.Until)>20*time.Second{return a.Access,nil}
	if a.Refresh==""{a.failed.Store(true);return "",errNative}
	t,e:=nativeExchange(ctx,a.Plan,url.Values{"grant_type":{"refresh_token"},"client_id":{a.ClientID},"refresh_token":{a.Refresh}})
	if e!=nil{a.failed.Store(true);diagnostic.Local("component=native_oauth event=refresh_failed");return "",e}
	a.Access=t.Access;a.Until=time.Now().Add(time.Duration(t.Expires)*time.Second);if t.Refresh!=""{a.Refresh=t.Refresh}
	if a.vaultKey!="" && a.persist()!=nil{diagnostic.Local("component=native_oauth event=vault_write_failed")}
	a.failed.Store(false)
	diagnostic.Local("component=native_oauth event=refresh_success");return a.Access,nil
}
