package limits

import(
 "bufio"
 "encoding/json"
 "io"
 "fmt"
 "bytes"
)

// ServeMCP is an explicitly launched local stdio server, never registered
// as a public relay route. OS-user authority is required to launch it.
func ServeMCP(in io.Reader,out io.Writer)error{
 scan:=bufio.NewScanner(in);scan.Buffer(make([]byte,4096),65536)
 enc:=json.NewEncoder(out)
 for scan.Scan(){
  var req struct{JSONRPC string `json:"jsonrpc"`; ID json.RawMessage `json:"id"`;Method string `json:"method"`;Params json.RawMessage `json:"params"`}
  if json.Unmarshal(scan.Bytes(),&req)!=nil||req.JSONRPC!="2.0"{if e:=enc.Encode(map[string]any{"jsonrpc":"2.0","id":nil,"error":map[string]any{"code":-32700,"message":"invalid request"}});e!=nil{return e};continue}
  if len(req.ID)==0{continue}
  res:=map[string]any{"jsonrpc":"2.0","id":req.ID}
  fail:=func(code int,msg string){res["error"]=map[string]any{"code":code,"message":msg}}
  switch req.Method{
  case "initialize":
   var p struct{ProtocolVersion string `json:"protocolVersion"`};_ = json.Unmarshal(req.Params,&p)
   ver:="2025-11-25";if p.ProtocolVersion=="2025-03-26"||p.ProtocolVersion=="2025-06-18"{ver=p.ProtocolVersion}
   res["result"]=map[string]any{"protocolVersion":ver,"capabilities":map[string]any{"tools":map[string]any{}},"serverInfo":map[string]any{"name":"YakRelay local settings","version":"1"}}
  case "ping":res["result"]=map[string]any{}
  case "tools/list":
   props:=map[string]any{};var defaults map[string]any;_ = json.Unmarshal([]byte(JSON(Default())),&defaults)
   for k,v:=range defaults{props[k]=map[string]any{"type":"integer","minimum":0,"default":v}}
   res["result"]=map[string]any{"tools":[]any{
    map[string]any{"name":"yakrelay_limits_get","description":"Read the current device-owner operational limits. No secrets or remote access.","inputSchema":map[string]any{"type":"object","properties":map[string]any{},"additionalProperties":false}},
    map[string]any{"name":"yakrelay_limits_set","description":"Replace the local operational settings. Supply the complete desired object from get; omitted fields use defaults. Zero disables optional quotas; existing wire limits remain. Requires reconnect. Does not change security authorization.","inputSchema":map[string]any{"type":"object","properties":props,"additionalProperties":false}},
   }}
  case "tools/call":
   var p struct{Name string `json:"name"`;Arguments json.RawMessage `json:"arguments"`};var c Config;var e error
   if json.Unmarshal(req.Params,&p)!=nil{fail(-32602,"invalid tool arguments");break}
   switch p.Name{
   case "yakrelay_limits_get":c,e=Load()
   case "yakrelay_limits_set":
    if len(bytes.TrimSpace(p.Arguments))==0{e=fmt.Errorf("settings object required")}else{c,e=Decode(p.Arguments);if e==nil{e=Save(c)}}
   default:fail(-32602,"unknown tool");break
   }
   if _,bad:=res["error"];bad{break}
   msg:=JSON(c);if e!=nil{msg=e.Error()}
   res["result"]=map[string]any{"isError":e!=nil,"content":[]any{map[string]any{"type":"text","text":msg}}}
  default:fail(-32601,"method not found")
  }
  if e:=enc.Encode(res);e!=nil{return e}
 }
 return scan.Err()
}
