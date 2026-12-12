package buildinfo

import (
	"os"
	"strings"
	"testing"
)

func TestVersionFile(t *testing.T) {
	b, err := os.ReadFile("../../VERSION")
	if err != nil || strings.TrimSpace(string(b)) != Version {
		t.Fatalf("VERSION mismatch: %q %v", b, err)
	}
}
