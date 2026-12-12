package main

import (
	"bytes"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

func TestVersion(t *testing.T) {
	var out, errOut bytes.Buffer
	if run([]string{"version"}, &out, &errOut, nil) != 0 || strings.TrimSpace(out.String()) != version {
		t.Fatal(out.String())
	}
}
func TestDoctorNeverDialsInvalid(t *testing.T) {
	var out, errOut bytes.Buffer
	dial := func(string, string, time.Duration) (net.Conn, error) { t.Fatal("unexpected dial"); return nil, nil }
	if run([]string{"doctor", "http://example.org:80/mcp"}, &out, &errOut, dial) != 2 {
		t.Fatal("expected validation error")
	}
}
func TestDoctorUnreachable(t *testing.T) {
	var out, errOut bytes.Buffer
	dial := func(n, a string, _ time.Duration) (net.Conn, error) {
		if n != "tcp" || a != "127.0.0.1:8000" {
			t.Fatal(a)
		}
		return nil, errors.New("fixture")
	}
	if run([]string{"doctor", "http://localhost:8000/mcp"}, &out, &errOut, dial) != 1 {
		t.Fatal("expected failure")
	}
}
func TestDoctorReachable(t *testing.T) {
	var out, errOut bytes.Buffer
	dial := func(n, a string, _ time.Duration) (net.Conn, error) { c, p := net.Pipe(); _ = p.Close(); return c, nil }
	if run([]string{"doctor", "http://localhost:8000/mcp"}, &out, &errOut, dial) != 0 || !strings.Contains(out.String(), "not checked") {
		t.Fatal(out.String())
	}
}
func TestValidate(t *testing.T) {
	var out, errOut bytes.Buffer
	if run([]string{"validate-url", "http://localhost:8000/mcp"}, &out, &errOut, nil) != 0 || !strings.Contains(out.String(), "127.0.0.1:8000") {
		t.Fatal(out.String())
	}
}
