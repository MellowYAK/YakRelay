package desktop

import(
 "net/http/httptest"
 "strings"
 "testing"
 "time"
 "github.com/MellowYAK/YakRelay/internal/management"
)
func TestLocalEndpointBoundary(t *testing.T){
 s:=New()
 s.user.Slug="owner"
 p:=management.Project{Slug:"app",Revision:strings.Repeat("a",32),LocalURL:"http://127.0.0.1:2000/mcp"}
 if s.approveLocalBinding(p,"") == nil {t.Fatal("missing approval accepted")}
 if s.approveLocalBinding(p,"http://127.0.0.1:2001/mcp")==nil{t.Fatal("mismatched approval accepted")}
 if s.approveLocalBinding(p,p.LocalURL)!=nil || !s.localBindingMatches(p){t.Fatal("explicit matching approval rejected")}
 p.LocalURL="http://127.0.0.1:2001/mcp"
 if s.approveLocalBinding(p,p.LocalURL)==nil || s.localBindingMatches(p){t.Fatal("changed endpoint accepted with same revision")}
 p.Revision=strings.Repeat("b",32)
 if s.approveLocalBinding(p,p.LocalURL)!=nil{t.Fatal("new explicitly approved revision rejected")}
 for _,raw:=range []string{"http://"+Address+"/mcp","http://[::1]:18779/mcp","http://localhost:18779/mcp","http://127.0.0.1:18779/oauth/callback"}{
 if _,_,e:=applicationLink(raw);e==nil{t.Fatal("local management endpoint accepted")}
 }
 s.resetNative()
 if s.localBindingMatches(p){t.Fatal("local session approval survived reset")}
}
func TestTrafficBrowserAndExpiryBoundary(t *testing.T){
 s:=New();s.user.Slug="owner";s.access="fixture";s.expires=time.Now().Add(time.Minute)
 for _,site:=range []string{"cross-site","same-site"}{
  q:=httptest.NewRequest("GET",s.URL()+"traffic",nil);q.Header.Set("Sec-Fetch-Site",site)
  w:=httptest.NewRecorder();s.Handler().ServeHTTP(w,q);if w.Code!=403{t.Fatal("cross-origin browser traffic read accepted",w.Code)}
 }
 s.expires=time.Now().Add(-time.Minute)
 w:=httptest.NewRecorder();s.Handler().ServeHTTP(w,httptest.NewRequest("GET",s.URL()+"traffic",nil));if w.Code!=401{t.Fatal("expired local session accepted")}
}
