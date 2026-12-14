package limits
import("testing";"strings";"bytes";"encoding/json")
func TestSettingsMCP(t *testing.T){
 t.Setenv("LOCALAPPDATA",t.TempDir())
 input:=strings.NewReader("{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":{\"protocolVersion\":\"2025-06-18\"}}\n{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/list\"}\n{\"jsonrpc\":\"2.0\",\"id\":3,\"method\":\"tools/call\",\"params\":{\"name\":\"yakrelay_limits_set\",\"arguments\":{\"response_bytes\":0}}}\n")
 var out bytes.Buffer;if e:=ServeMCP(input,&out);e!=nil{t.Fatal(e)}
 lines:=strings.Split(strings.TrimSpace(out.String()),"\n");if len(lines)!=3{t.Fatal(out.String())};for _,l:=range lines{var v map[string]any;if json.Unmarshal([]byte(l),&v)!=nil||v["error"]!=nil{t.Fatal(l)}}
 c,e:=Load();if e!=nil||c.ResponseBytes!=0{t.Fatal(c,e)}
}
