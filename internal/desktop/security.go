package desktop

import (
 "errors"
 "net"
 "strings"

 "github.com/MellowYAK/YakRelay/internal/management"
 "github.com/MellowYAK/YakRelay/internal/origin"
)

var errLocalBinding = errors.New("Local application address changed or was not approved on this device. No credentials were sent.")

// The local dashboard must never become an MCP forwarding target, including
// via IPv6, localhost or alternate paths on its own management port.
func allowedLocalApplication(raw string) bool {
 o,err:=origin.Parse(raw)
 if err!=nil || o.URL!=raw || !strings.HasPrefix(raw,"http://"){return false}
 _,p,err:=net.SplitHostPort(o.Address)
 _,own,_:=net.SplitHostPort(Address)
 return err==nil && p!=own
}

func(s *Session) bindingKey(p management.Project) string {
 return s.transportKey(p.Slug)+"|"+p.Revision
}

// The expected endpoint originates from the local paste or the rendered
// local form, not from a second server response. A revision is immutable for
// the lifetime of this account session; a changed endpoint requires a new
// revision and an explicit local action. Saved access remains DPAPI-bound.
func(s *Session) approveLocalBinding(p management.Project,expected string) error {
 if !allowedLocalApplication(p.LocalURL)||expected!=p.LocalURL||!management.ValidSlug(p.Slug)||!management.ValidRevision(p.Revision){return errLocalBinding}
 k:=s.bindingKey(p)
 if s.localBindings==nil{s.localBindings=map[string]string{}}
 if old,ok:=s.localBindings[k];ok{
  if old!=expected{return errLocalBinding}
  return nil
 }
 config,e:=s.transports.currentLimits();if e!=nil{return e}
 if config.ApprovedBindings>0&&len(s.localBindings)>=config.ApprovedBindings{return errors.New("Local approval limit reached. Change device settings or sign out before adding more applications.")}
 s.localBindings[k]=expected
 return nil
}

func(s *Session) localBindingMatches(p management.Project) bool {
 return allowedLocalApplication(p.LocalURL) && s.localBindings[s.bindingKey(p)]==p.LocalURL
}
