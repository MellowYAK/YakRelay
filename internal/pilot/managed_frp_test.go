package pilot

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestManagedFRP(t *testing.T) {
	c := ClientConfig{Schema: 1, Host: "relay.example.invalid", Port: 443, TokenFile: filepath.Join(t.TempDir(), "frp-token"), Proxies: []ClientProxy{{"alice", "examplemcp", 18001, 20001}}}
	var b bytes.Buffer
	if e := WriteManagedClientFRP(&b, c, "alice-desktop", "synthetic-device-proof-12345678901234567890"); e != nil {
		t.Fatal(e)
	}
	var m map[string]any
	if e := json.Unmarshal(b.Bytes(), &m); e != nil || m["user"] != "alice-desktop" || m["clientID"] != "alice-desktop" {
		t.Fatal("missing approved device")
	}
	r := Registry{Schema: 1, Users: []User{{"alice", "ALICE"}}, Routes: []Route{fixture(20001)}}
	b.Reset()
	if e := WriteManagedServerFRP(&b, r, c.TokenFile, 18777, "127.0.0.1:18781"); e != nil {
		t.Fatal(e)
	}
	for _, v := range []string{"Login", "NewProxy", "Ping", "NewWorkConn", "NewUserConn", "heartbeatTimeout", "127.0.0.1"} {
		if !strings.Contains(b.String(), v) {
			t.Fatal("missing", v)
		}
	}
	if e := WriteManagedServerFRP(&b, r, c.TokenFile, 18777, "0.0.0.0:18781"); e == nil {
		t.Fatal("public hook accepted")
	}
}
