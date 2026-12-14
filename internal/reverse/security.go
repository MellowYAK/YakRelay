package reverse

import(
 "net/url"
 "strings"
 "time"
)

const (
 maxRequestHeaders = 32768
 maxHeaderValues = 8
 maxResponseBody = 64*1024*1024
 requestBurst = 40
 requestRate = 10
)
func safeRelayURL(base,path string)bool{
 u,e:=url.Parse(base)
 if e!=nil||u.Scheme!="https"||u.Hostname()==""||u.User!=nil||u.Opaque!=""||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||u.Path!=""||u.RawPath!=""{return false}
 p,e:=url.Parse(path)
 return e==nil&&strings.HasPrefix(path,"/")&&!strings.HasPrefix(path,"//")&&p.Host==""&&p.Scheme==""&&p.User==nil&&p.RawQuery==""&&!p.ForceQuery&&p.Fragment==""&&p.RawPath==""&&p.Path==path&&!strings.ContainsAny(path,"\\\r\n\t")
}
func safeHeaderValue(v string)bool{
 if len(v)>8192{return false}
 for i:=0;i<len(v);i++{if v[i]<32&&v[i]!='\t'||v[i]==127{return false}}
 return true
}
type requestBudget struct{tokens float64;last time.Time}
func(b *requestBudget) allow(now time.Time)bool{
 if b.last.IsZero(){b.tokens=requestBurst}else if elapsed:=now.Sub(b.last).Seconds();elapsed>0{b.tokens+=elapsed*requestRate;if b.tokens>requestBurst{b.tokens=requestBurst}}
 b.last=now
 if b.tokens<1{return false}
 b.tokens--;return true
}
func requestLifetime(method string)time.Duration{
 // SSE must be allowed to stream. Bound even these requests, to avoid
 // retaining client resources forever if a relay stops cancelling streams.
 if method=="GET"{return time.Hour}
 return 15*time.Minute
}
