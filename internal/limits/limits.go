// Package limits provides device-owner policy; it has no relay API or secrets.
package limits

import (
 "bytes"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "os"
 "path/filepath"
 "time"
)

// Zero disables an optional quota or uses the protocol maximum where the
// current negotiated wire format has a ceiling. Defaults are not hard limits.
type Config struct {
 RequestBurst int `json:"request_burst"`
 RequestsPerSecond int `json:"requests_per_second"`
 RequestTimeoutSeconds int `json:"request_timeout_seconds"`
 StreamTimeoutSeconds int `json:"stream_timeout_seconds"`
 ResponseBytes int64 `json:"response_bytes"`
 RequestBytes int `json:"request_bytes"`
 ConcurrentRequests int `json:"concurrent_requests"`
 HeaderBytes int `json:"header_bytes"`
 HeaderValues int `json:"header_values"`
 HeaderValueBytes int `json:"header_value_bytes"`
 ActiveConnections int `json:"active_connections"`
 RetainedConnections int `json:"retained_connections"`
 ApprovedBindings int `json:"approved_bindings"`
}
// Keep dev.41 throughput behavior unless the device owner enables new quotas.
func Default()Config{return Config{HeaderValueBytes:8192}}
func Recommended()Config{return Config{40,10,900,3600,64*1024*1024,1024*1024,8,32768,8,8192,32,128,128}}
func(c Config)Validate()error{
 for _,v:=range []int{c.RequestBurst,c.RequestsPerSecond,c.RequestTimeoutSeconds,c.StreamTimeoutSeconds,c.RequestBytes,c.ConcurrentRequests,c.HeaderBytes,c.HeaderValues,c.HeaderValueBytes,c.ActiveConnections,c.RetainedConnections,c.ApprovedBindings}{if v<0{return errors.New("limits must be nonnegative integers")}}
 if c.ResponseBytes<0{return errors.New("response bytes must be nonnegative")}
 if (c.RequestBurst==0)!=(c.RequestsPerSecond==0){return errors.New("set both rate and burst to zero to disable the rate limit, or both positive")}
 for _,v:=range []int{c.RequestTimeoutSeconds,c.StreamTimeoutSeconds}{if uint64(v)>uint64((1<<63-1)/int64(time.Second)){return errors.New("timeout exceeds duration representation")}}
 if c.RetainedConnections>0&&c.ActiveConnections>c.RetainedConnections{return errors.New("retained connections must cover active connections")}
 return nil
}
func Decode(raw []byte)(Config,error){
 c:=Default()
 if len(bytes.TrimSpace(raw))==0||bytes.TrimSpace(raw)[0]!='{'{return c,errors.New("settings must be a JSON object")}
 d:=json.NewDecoder(bytes.NewReader(raw));d.DisallowUnknownFields()
 if e:=d.Decode(&c);e!=nil{return c,e}
 var extra any;if d.Decode(&extra)!=io.EOF{return c,errors.New("unexpected trailing settings data")}
 return c,c.Validate()
}
func Path()(string,error){
 root:=os.Getenv("LOCALAPPDATA");if root==""{var e error;root,e=os.UserConfigDir();if e!=nil{return "",e}}
 if !filepath.IsAbs(root){return "",errors.New("invalid local settings directory")}
 return filepath.Join(root,"YakRelayClient","limits.json"),nil
}
func Load()(Config,error){p,e:=Path();if e!=nil{return Config{},e};f,e:=os.Open(p);if os.IsNotExist(e){return Default(),nil};if e!=nil{return Config{},e};defer f.Close();s,e:=f.Stat();if e!=nil||!s.Mode().IsRegular(){return Config{},errors.New("invalid local settings file")};b,e:=io.ReadAll(io.LimitReader(f,65537));if e!=nil||len(b)>65536{return Config{},errors.New("invalid settings size")};return Decode(b)}
func Save(c Config)error{
 if e:=c.Validate();e!=nil{return e};p,e:=Path();if e!=nil{return e};if e=os.MkdirAll(filepath.Dir(p),0700);e!=nil{return e}
 b,e:=json.MarshalIndent(c,"","  ");if e!=nil{return e}
 f,e:=os.CreateTemp(filepath.Dir(p),".limits-");if e!=nil{return e};defer os.Remove(f.Name());_,e=f.Write(append(b,'\n'));closeErr:=f.Close();if e!=nil{return e};if closeErr!=nil{return closeErr};return os.Rename(f.Name(),p)
}
func JSON(c Config)string{b,_:=json.MarshalIndent(c,"","  ");return string(b)}
func(c Config)ContextSeconds(method string)int{if method=="GET"{return c.StreamTimeoutSeconds};return c.RequestTimeoutSeconds}
func(c Config)WithinRequest(n,wire int)bool{return n<=wire&&(c.RequestBytes==0||n<=c.RequestBytes)}
func(c Config)WithinStreams(n,wire int)bool{return n<wire&&(c.ConcurrentRequests==0||n<c.ConcurrentRequests)}
func(c Config)Description()string{return fmt.Sprintf("Local settings. Rate: %d/s; response cap: %d bytes. Reconnect to apply.",c.RequestsPerSecond,c.ResponseBytes)}
