package pilot

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestFRPConfig(t *testing.T) {
	token := filepath.Join(t.TempDir(), "token")
	c := ClientConfig{Schema: 1, Host: "relay.example.invalid", Port: 443, TokenFile: token, Proxies: []ClientProxy{{"alice", "examplemcp", 18001, 20001}, {"alice", "other", 18002, 20002}}}
	var b bytes.Buffer
	if e := WriteClientFRP(&b, c); e != nil {
		t.Fatal(e)
	}
	var o map[string]any
	if e := json.Unmarshal(b.Bytes(), &o); e != nil {
		t.Fatal(e)
	}
	tr := o["transport"].(map[string]any)
	if tr["protocol"] != "wss" || tr["tls"].(map[string]any)["useSystemCa"] != true || len(o["proxies"].([]any)) != 2 {
		t.Fatal("bad client policy")
	}
	c.Proxies[1].RelayPort = 20001
	if e := WriteClientFRP(&b, c); e == nil {
		t.Fatal("duplicate route accepted")
	}
	r := Registry{Schema: 1, Users: []User{{"alice", "ALICE"}}, Routes: []Route{fixture(20001)}}
	b.Reset()
	if e := WriteServerFRP(&b, r, token, 18777); e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(b.String(), `"proxyBindAddr": "127.0.0.1"`) {
		t.Fatal("nonprivate bind")
	}
}
