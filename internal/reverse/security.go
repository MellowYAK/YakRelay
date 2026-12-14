package reverse

import(
 "net/url"
 "strings"
 "time"
 "github.com/MellowYAK/YakRelay/internal/limits"
)

 func safeRelayURL(base,path string)bool{
 u,e:=url.Parse(base)
 if e!=nil||u.Scheme!="https"||u.Hostname()==""||u.User!=nil||u.Opaque!=""||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||u.Path!=""||u.RawPath!=""{return false}
 p,e:=url.Parse(path)
 return e==nil&&strings.HasPrefix(path,"/")&&!strings.HasPrefix(path,"//")&&p.Host==""&&p.Scheme==""&&p.User==nil&&p.RawQuery==""&&!p.ForceQuery&&p.Fragment==""&&p.RawPath==""&&p.Path==path&&!strings.ContainsAny(path,"\\\r\n\t")
}
func safeHeaderValue(v string)bool{
 for i:=0;i<len(v);i++{if v[i]<32&&v[i]!='\t'||v[i]==127{return false}}
 return true
}
type requestBudget struct{tokens float64;last time.Time;config limits.Config}
func(b *requestBudget) allow(now time.Time)bool{
 burst,rate:=float64(b.config.RequestBurst),float64(b.config.RequestsPerSecond)
 if burst==0||rate==0{return true}
 if b.last.IsZero(){b.tokens=burst}else if elapsed:=now.Sub(b.last).Seconds();elapsed>0{b.tokens+=elapsed*rate;if b.tokens>burst{b.tokens=burst}}
 b.last=now
 if b.tokens<1{return false}
 b.tokens--;return true
}
 
