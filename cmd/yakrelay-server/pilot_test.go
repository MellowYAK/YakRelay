package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestPilotCommands(t *testing.T) {
	p := filepath.Join(t.TempDir(), "registry.json")
	var out, errOut bytes.Buffer
	if pilotCommand([]string{"init", p, "ALICE"}, strings.NewReader(""), &out, &errOut) != 0 {
		t.Fatal(errOut.String())
	}
	if pilotCommand([]string{"add", p, "alice", "examplemcp", "desktop", "http://127.0.0.1:8766/mcp", "20001"}, strings.NewReader(strings.Repeat("a", 64)+"\n"+strings.Repeat("b", 64)+"\n"), &out, &errOut) != 0 {
		t.Fatal(errOut.String())
	}
	if pilotCommand([]string{"list", p}, strings.NewReader(""), &out, &errOut) != 0 || !strings.Contains(out.String(), "/alice/examplemcp/mcp") || strings.Contains(out.String(), strings.Repeat("a", 64)) {
		t.Fatal(out.String(), errOut.String())
	}
}
func TestPilotStart(t *testing.T) {
	a, p, e := pilotStart([]string{"start", "--headless", "--pilot-config", "registry.json"})
	if e != nil || p != "registry.json" || len(a) != 2 {
		t.Fatal(a, p, e)
	}
	for _, a := range [][]string{{"serve-dev", "--pilot-config", "a"}, {"start", "--pilot-config"}, {"start", "--pilot-config", "a", "--pilot-config", "b"}} {
		if _, _, e := pilotStart(a); e == nil {
			t.Fatal(a)
		}
	}
}
