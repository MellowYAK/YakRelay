//go:build windows && amd64

package desktop

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOwnedProcessFixture(t *testing.T) {
	dir := os.Getenv("YAKRELAY_OWNED_TEST_DIR")
	if dir == "" {
		return
	}
	if e := os.WriteFile(filepath.Join(dir, "started"), []byte("started"), 0600); e != nil {
		t.Fatal(e)
	}
	time.Sleep(30 * time.Second)
	if e := os.WriteFile(filepath.Join(dir, "completed"), []byte("completed"), 0600); e != nil {
		t.Fatal(e)
	}
}
func TestWindowsOwnedProcessJob(t *testing.T) {
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	t.Setenv("YAKRELAY_OWNED_TEST_DIR", dir)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	child, closeJob, e := startOwnedProcess(ctx, exe, []string{"-test.run=^TestOwnedProcessFixture$"})
	if e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() { done <- child.Wait() }()
	closed := false
	defer func() {
		if !closed {
			closeJob()
		}
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, e = os.Stat(filepath.Join(dir, "started")); e == nil {
			break
		}
		select {
		case <-done:
			t.Fatal("child exited before readiness")
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("child not ready")
		}
		time.Sleep(20 * time.Millisecond)
	}
	select {
	case <-done:
		t.Fatal("child already exited")
	default:
	}
	closeJob()
	closed = true
	// Windows may report exit code zero for job-close termination. Verify
	// actual timely exit after readiness, not a guessed exit code.
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		t.Fatal("job did not stop child")
	}
	if _, e = os.Stat(filepath.Join(dir, "completed")); !os.IsNotExist(e) {
		t.Fatal("child completed naturally or unexpected file error")
	}
	if ctx.Err() != nil {
		t.Fatal("test context, rather than job close, stopped child")
	}
}
