package desktop

import (
 "testing"
 "os"
 "bytes"
 "github.com/MellowYAK/YakRelay/internal/management"
)
func TestWindowsRememberAccess(t *testing.T){
 t.Setenv("LOCALAPPDATA",t.TempDir())
 s:=New()
 p:=management.Project{Slug:"app",Revision:"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",LocalURL:"http://127.0.0.1:2345/mcp",Connection:&management.ConnectionStatus{Transport:"https",Approved:true}}
 k:=s.transportKey(p.Slug)+"|"+p.Revision
 if err:=saveAccess(k,p.LocalURL,savedAccess{Bearer:"fixture-secret"});err!=nil{t.Fatal(err)}
 b,e:=os.ReadFile(vaultFile(k))
 if e!=nil||bytes.Contains(b,[]byte("fixture-secret")){t.Fatal("plaintext or missing")}
 other:=p
 other.LocalURL+="/other"
 s.restoreAccess(other)
 if s.nativeCredentials[k]!=""{t.Fatal("wrong endpoint")}
 s.restoreAccess(p)
 if s.nativeCredentials[k]!="fixture-secret"||s.nativeState(k)!="stopped"{t.Fatal("restore failed")}
 s.clearNativeProject(p.Slug,p.Revision)
 if _,e=os.Stat(vaultFile(k));!os.IsNotExist(e){t.Fatal("not forgotten")}
}
