package desktop

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"
	"html/template"
	"github.com/MellowYAK/YakRelay/internal/diagnostic"
)
func nativeProbePassed(result string)bool{return strings.HasPrefix(result,"Local MCP: initialize passed")}

// A failed native refresh invalidates the readiness indication immediately.
func (s *Session) nativeState(key string) string {
	if f:=s.nativePending; f!=nil && key==s.transportKey(f.Slug)+"|"+f.Revision {
		if time.Now().Before(f.Until){return "approval_pending"}
		return "approval_expired"
	}
	if a:=s.nativeOAuth[key]; s.nativeStatus[key]=="ready" && a!=nil && a.failed.Load(){return "reauth_required"}
	return s.nativeStatus[key]
}
func(s *Session)resetNative(){
	s.nativeCredentials=map[string]string{}
 s.localBindings=map[string]string{}
	s.nativeStatus=map[string]string{}
	s.nativePlans=map[string]nativePlan{}
	s.nativeOAuth=map[string]*nativeAccess{}
	s.nativePending=nil
}
func(s *Session)cancelNativePending(slug string){
	if s.nativePending!=nil&&s.nativePending.Slug==slug{s.nativePending=nil}
}
func(s *Session)clearNativeProject(slug,rev string){
	s.cancelNativePending(slug)
	key:=s.transportKey(slug)+"|"+rev
	_ = forgetSaved(key)
	delete(s.nativeCredentials,key);delete(s.nativePlans,key);delete(s.nativeStatus,key);delete(s.nativeOAuth,key);delete(s.tests,key)
}
func (s *Session) waitingApproval(w http.ResponseWriter,r *http.Request) bool {
	if f:=s.nativePending; f!=nil && time.Now().Before(f.Until) {
		s.page(w,r,"An approval is already open for "+f.Slug+". Finish it in the original tab. To start over, cancel that approval in YakRelay first.")
		return true
	}
	return false
}
func(s *Session)nativeLogin(w http.ResponseWriter,r *http.Request){
	if _,e:=s.accessTokenLocked(r.Context());e!=nil{s.page(w,r,"Sign in to YakRelay first.");return}
	p,e:=s.currentProject(r.Context(),r.PostForm.Get("slug"),r.PostForm.Get("revision"))
	if e!=nil{s.page(w,r,"The project changed. Connect again.");return}
	key:=s.transportKey(p.Slug)+"|"+p.Revision
	if s.waitingApproval(w,r){return}
	plan,ok:=s.nativePlans[key]
	if !ok||!s.localBindingMatches(p)||plan.Resource!=p.LocalURL||p.Connection==nil||!p.Connection.Approved||p.Connection.Transport!="https"{s.page(w,r,"Connect first to check the application sign-in.");return}
	ctx,cancel:=context.WithTimeout(r.Context(),10*time.Second);defer cancel()
	s.nativePending=nil
	clientID,e:=registerNative(ctx,plan)
	if e!=nil{s.nativeStatus[key]="key_required";delete(s.nativePlans,key);diagnostic.Local("component=native_oauth event=registration_failed");s.page(w,r,"The application could not register a sign-in client. Use a connection key from the application.");return}
	f:=nativeFlow{Plan:plan,State:random(),Verifier:random(),ClientID:clientID,Slug:p.Slug,Revision:p.Revision,Account:s.user.Slug,Base:s.base,Until:time.Now().Add(11*time.Minute),Auto:r.PostForm.Get("auto")=="yes"}
	s.nativePending=&f
	diagnostic.Local("component=native_oauth event=authorization_started")
	nonce:=random()
	w.Header().Set("Referrer-Policy","no-referrer")
	w.Header().Set("Content-Security-Policy","default-src 'none'; style-src 'nonce-"+nonce+"'; script-src 'nonce-"+nonce+"'; form-action 'none'; base-uri 'none'; frame-ancestors 'none'")
	w.Header().Set("Content-Type","text/html; charset=utf-8")
	_=nativeLoginPage.Execute(w,struct{Nonce,Issuer,Target string}{nonce,plan.Issuer,f.target()})
}
var nativeLoginPage=template.Must(template.New("nativeLogin").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Approve application access</title><style nonce="{{.Nonce}}">body{font:16px system-ui;background:#101827;color:#edf4ff;display:grid;place-items:center;min-height:90vh}main{max-width:520px;padding:32px;border:1px solid #40536b;border-radius:20px;background:#1a2639}a{display:block;padding:14px;background:#4ad7b0;color:#10251e;border-radius:8px;text-align:center;font-weight:bold;text-decoration:none}code{overflow-wrap:anywhere}</style><main><h1>Sign in to your application</h1><p>Approve access on the application's own sign-in page. YakRelay never needs your password.</p><p>Authorization provider: <code>{{.Issuer}}</code></p><a id="continue" rel="noreferrer" href="{{.Target}}">Continue to application sign-in</a><p role="status">Opening sign-in...</p></main><script nonce="{{.Nonce}}">location.replace(document.getElementById("continue").href);</script></html>`))
func(s *Session)nativeCallback(w http.ResponseWriter,r *http.Request){
	f:=s.nativePending
	q:=r.URL.Query()
	w.Header().Set("Referrer-Policy","no-referrer")
	for _,v:=range q{if len(v)!=1{http.Error(w,"Invalid application sign-in response",400);return}}
	if f==nil||q.Get("state")!=f.State||time.Now().After(f.Until)||s.base!=f.Base||s.user.Slug!=f.Account{http.Error(w,"Application sign-in expired. Return to YakRelay and connect again.",400);return}
	s.nativePending=nil
	r.PostForm=url.Values{"slug":{f.Slug}}
	key:=s.transportKey(f.Slug)+"|"+f.Revision
	fail:=func(message,reason string){s.nativeStatus[key]="key_required";delete(s.nativePlans,key);diagnostic.Local("component=native_oauth event="+reason);s.page(w,r,message)}
	if q.Get("error")!=""||q.Get("code")==""||len(q.Get("code"))>8192||q.Get("iss")!=""&&q.Get("iss")!=f.Plan.Issuer{fail("Application sign-in was not completed. Connect again or use its connection key.","authorization_rejected");return}
	p,e:=s.currentProject(r.Context(),f.Slug,f.Revision)
	if e!=nil||!s.localBindingMatches(p)||p.LocalURL!=f.Plan.Resource||p.Connection==nil||!p.Connection.Approved||p.Connection.Transport!="https"{fail("Project changed. Connect again.","binding_changed");return}
	t,e:=nativeExchange(r.Context(),f.Plan,url.Values{"grant_type":{"authorization_code"},"client_id":{f.ClientID},"redirect_uri":{nativeCallbackURL},"code":{q.Get("code")},"code_verifier":{f.Verifier}})
	if e!=nil{fail("The application's sign-in could not be completed. Connect again.","exchange_failed");return}
	result:=probeLocalMCP(r.Context(),p.LocalURL,t.Access)
	if !nativeProbePassed(result){fail("The application did not accept this authorization. Check its permissions.","probe_rejected");return}
	if len(s.nativeOAuth)>=32{s.nativeOAuth=map[string]*nativeAccess{}}
	s.nativeOAuth[key]=&nativeAccess{vaultKey:key,Plan:f.Plan,ClientID:f.ClientID,Access:t.Access,Refresh:t.Refresh,Until:time.Now().Add(time.Duration(t.Expires)*time.Second)}
	delete(s.nativeCredentials,key);delete(s.nativePlans,key)
	if s.nativeOAuth[key].persist()!=nil{_ = forgetSaved(key);diagnostic.Local("component=native_oauth event=vault_write_failed")}
	s.nativeStatus[key]="ready";s.tests[key]=result
	if e=s.startReverse(s.transportKey(p.Slug),p,t.Access,f.Auto,s.transports.view(s.transportKey(p.Slug)).Active);e!=nil{
		diagnostic.Local("component=native_oauth event=tunnel_start_failed")
		s.page(w,r,"Application verified. The relay connection could not start. Select Reconnect.")
		return
	}
	diagnostic.Local("component=native_oauth event=application_verified_tunnel_requested")
	http.Redirect(w,r,s.Path(),http.StatusSeeOther)
}
