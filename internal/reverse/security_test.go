package reverse
import("testing";"time";"net/http";"strings";"github.com/MellowYAK/YakRelay/internal/limits")
func TestRelayTransportBoundary(t *testing.T){
 for _,base:=range []string{"http://example.invalid","https://user@example.invalid","https://example.invalid?x=1","https://example.invalid/path"}{if safeRelayURL(base,"/tunnel/app"){t.Fatal("unsafe relay URL accepted")}}
 if !safeRelayURL("https://example.invalid","/tunnel/app"){t.Fatal("approved HTTPS target rejected")}
 for _,p:=range []string{"//other.invalid","/path?x=1","/path#frag"}{if safeRelayURL("https://example.invalid",p){t.Fatal("unsafe relay path accepted")}}
 h:=http.Header{"Authorization":{"secret"},"Cookie":{"secret"},"Accept":{"application/json","bad\r\nHeader:value"},"Mcp-Session-Id":{strings.Repeat("a",8193)}}
 for i:=0;i<20;i++{h.Add("Content-Type","application/json")}
 out:=headers(h,false)
 if out.Get("Authorization")!=""||out.Get("Cookie")!=""||out.Get("Mcp-Session-Id")!=""||len(out.Values("Accept"))!=1||len(out.Values("Content-Type"))!=limits.Default().HeaderValues{t.Fatal("header boundary failed")}
 b:=requestBudget{config:limits.Default()};now:=time.Now();for i:=0;i<b.config.RequestBurst;i++{if !b.allow(now){t.Fatal("legitimate burst rejected")}};if b.allow(now){t.Fatal("budget exceeded")};if !b.allow(now.Add(time.Second)){t.Fatal("budget failed to replenish")}
}

func TestOwnerConfigurableBudget(t *testing.T){c:=limits.Default();c.RequestBurst=3;c.RequestsPerSecond=2;b:=requestBudget{config:c};now:=time.Now();for i:=0;i<3;i++{if !b.allow(now){t.Fatal("early limit")}};if b.allow(now){t.Fatal("configured burst ignored")};c.RequestBurst=0;c.RequestsPerSecond=0;b=requestBudget{config:c};for i:=0;i<100;i++{if !b.allow(now){t.Fatal("disabled quota still enforced")}}}
