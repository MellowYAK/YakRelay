package limits
import("testing";"strings")
func TestOwnerSettings(t *testing.T){
 t.Setenv("LOCALAPPDATA",t.TempDir())
 c,e:=Load();if e!=nil||c!=Default(){t.Fatal("defaults",e)}
 if c.RequestBurst!=0||c.ResponseBytes!=0||c.RequestTimeoutSeconds!=0||c.ActiveConnections!=0{t.Fatal("new quota enabled by default")}
 c=Recommended();c.RequestBurst=0;c.RequestsPerSecond=0;c.ResponseBytes=0;c.StreamTimeoutSeconds=0;c.ActiveConnections=0;c.RetainedConnections=0;c.RequestBytes=0;c.ConcurrentRequests=0
 if e=Save(c);e!=nil{t.Fatal(e)};got,e:=Load();if e!=nil||got!=c{t.Fatal("persist",got,e)}
 if !got.WithinRequest(100,100)||got.WithinRequest(101,100)||got.WithinStreams(8,8){t.Fatal("wire contract not preserved")}
 if _,e=Decode([]byte(`{"request_burst":-1}`));e==nil{t.Fatal("negative accepted")}
 if _,e=Decode([]byte(`{"unknown":5}`));e==nil{t.Fatal("unknown accepted")}
 if _,e=Decode([]byte(`{} {}`));e==nil{t.Fatal("trailing accepted")}
 if !strings.Contains(JSON(got),`"response_bytes": 0`){t.Fatal("zero not retained")}
}
