package desktop

import (
 "crypto/sha256"
 "encoding/json"
 "fmt"
 "io"
 "os"
 "path/filepath"
 "time"
 "github.com/MellowYAK/YakRelay/internal/management"
)

var vaultCrypt func([]byte,[]byte,bool)([]byte,error)

type savedAccess struct {
 Bearer string
 Plan nativePlan
 ClientID,Access,Refresh string
 Until time.Time
}

func vaultFile(key string) string {
 root:=os.Getenv("LOCALAPPDATA")
 if vaultCrypt==nil || !filepath.IsAbs(root){return ""}
 return filepath.Join(root,"YakRelayClient","access",fmt.Sprintf("%x.bin",sha256.Sum256([]byte(key))))
}
func forgetSaved(key string) error {
 path:=vaultFile(key)
 if path==""{return nil}
 err:=os.Remove(path)
 if os.IsNotExist(err){return nil}
 return err
}
func saveAccess(key,endpoint string,v savedAccess) error {
 path:=vaultFile(key)
 if path==""{return errNative}
 data,err:=json.Marshal(v)
 if err!=nil{return err}
 defer clear(data)
 cipher,err:=vaultCrypt(data,[]byte(key+"|"+endpoint),true)
 if err!=nil{return err}
 dir:=filepath.Dir(path)
 if err=os.MkdirAll(dir,0700);err!=nil{return err}
 f,err:=os.CreateTemp(dir,"new-")
 if err!=nil{return err}
 defer os.Remove(f.Name())
 _,err=f.Write(cipher)
 closeErr:=f.Close()
 if err!=nil{return err}
 if closeErr!=nil{return closeErr}
 return os.Rename(f.Name(),path)
}
func (a *nativeAccess) persist() error {
 return saveAccess(a.vaultKey,a.Plan.Resource,savedAccess{Plan:a.Plan,ClientID:a.ClientID,Access:a.Access,Refresh:a.Refresh,Until:a.Until})
}
func (s *Session) restoreAccess(p management.Project) {
 if !allowedLocalApplication(p.LocalURL)||p.Connection==nil||!p.Connection.Approved||p.Connection.Transport!="https"{return}
 key:=s.transportKey(p.Slug)+"|"+p.Revision
 path:=vaultFile(key)
 if path=="" || s.nativeStatus[key]!=""||s.nativeOAuth[key]!=nil||s.nativeCredentials[key]!=""{return}
 f,err:=os.Open(path)
 if err!=nil{return};defer f.Close()
 st,err:=f.Stat();if err!=nil||!st.Mode().IsRegular()||st.Size()>262144{return}
 data,err:=io.ReadAll(io.LimitReader(f,262145))
 if err!=nil||len(data)>262144{return}
 raw,err:=vaultCrypt(data,[]byte(key+"|"+p.LocalURL),false)
 if err!=nil{return}
 defer clear(raw)
 var v savedAccess
 if json.Unmarshal(raw,&v)!=nil{return}
 if v.Access!=""&&v.Plan.Resource!=p.LocalURL{return}
 if v.Access==""&&v.Bearer==""{return}
 if s.approveLocalBinding(p,p.LocalURL)!=nil{return}
 if v.Access!="" {
  if v.Plan.Resource!=p.LocalURL{return}
  s.nativeOAuth[key]=&nativeAccess{vaultKey:key,Plan:v.Plan,ClientID:v.ClientID,Access:v.Access,Refresh:v.Refresh,Until:v.Until}
 } else if v.Bearer!=""{s.nativeCredentials[key]=v.Bearer}
 s.nativeStatus[key]="stopped"
}
