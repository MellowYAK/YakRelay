package admission

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAdmission(t *testing.T) {
	proof := "synthetic-device-proof-12345678901234567890"
	g, e := New(Config{Device: "alice-desktop", DeviceSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(proof))), ProxyName: "alice-examplemcp-20001", Port: 20001})
	if e != nil {
		t.Fatal(e)
	}
	call := func(op string, v any) response {
		b, _ := json.Marshal(map[string]any{"version": "0.1.0", "op": op, "content": v})
		r := httptest.NewRequest("POST", "/handler?version=0.1.0&op="+op, strings.NewReader(string(b)))
		w := httptest.NewRecorder()
		g.Handler().ServeHTTP(w, r)
		var out response
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatal("invalid hook response")
		}
		return out
	}
	login := func(p string) response {
		return call("Login", map[string]any{"user": "alice-desktop", "client_id": "alice-desktop", "run_id": "attacker-chosen", "pool_count": 1, "metas": map[string]string{"yakrelay_device_proof": p}})
	}
	if !login("bad").Reject {
		t.Fatal("invalid proof")
	}
	a := login(proof)
	if a.Reject || a.Unchange || g.run == "" || g.run == "attacker-chosen" {
		t.Fatal("login")
	}
	run := g.run
	b, _ := json.Marshal(a.Content)
	if strings.Contains(string(b), proof) {
		t.Fatal("proof retained")
	}
	user := map[string]string{"user": "alice-desktop", "run_id": run}
	proxy := map[string]any{"user": user, "proxy_name": "alice-desktop.alice-examplemcp-20001", "proxy_type": "tcp", "remote_port": 20001}
	if call("NewProxy", proxy).Reject {
		t.Fatal("valid proxy denied")
	}
	proxy["remote_port"] = 20002
	if !call("NewProxy", proxy).Reject {
		t.Fatal("foreign port allowed")
	}
	proxy["remote_port"] = 20001
	proxy["proxy_type"] = "stcp"
	if !call("NewProxy", proxy).Reject {
		t.Fatal("foreign type allowed")
	}
	proxy["proxy_type"] = "tcp"
	proxy["group"] = "bad"
	if !call("NewProxy", proxy).Reject {
		t.Fatal("group allowed")
	}
	delete(proxy, "group")
	if call("NewWorkConn", map[string]any{"user": user, "run_id": run}).Reject {
		t.Fatal("valid work conn denied")
	}
	if !call("NewWorkConn", map[string]any{"user": user, "run_id": "bad"}).Reject {
		t.Fatal("foreign run allowed")
	}
	if call("NewUserConn", proxy).Reject || call("Ping", map[string]any{"user": user}).Reject {
		t.Fatal("valid followup denied")
	}
	if !call("Other", proxy).Reject {
		t.Fatal("unknown op allowed")
	}
	if login("bad").Reject == false || g.run != run {
		t.Fatal("invalid login replaced run")
	}
	if login(proof).Reject || g.run == run || !call("NewProxy", proxy).Reject {
		t.Fatal("stale run accepted")
	}
	g.until = time.Now().Add(-time.Second)
	if !call("Ping", map[string]any{"user": map[string]string{"user": "alice-desktop", "run_id": g.run}}).Reject {
		t.Fatal("expired run accepted")
	}
}
