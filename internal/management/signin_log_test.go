package management

import (
	"bytes"
	"log"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestSignInLogHasStepButNoToken(t *testing.T) {
	var out bytes.Buffer
	log.SetOutput(&out)
	defer log.SetOutput(os.Stderr)
	signIn(httptest.NewRequest("GET", "/api/v1/projects", nil), "ok", "alice")
	if out.Len() != 0 {
		t.Fatal("only the account step is a sign-in")
	}
	r := httptest.NewRequest("GET", "/api/v1/me", nil)
	r.Header.Set("Authorization", "Bearer fixture-secret")
	signIn(r, "ok", "alice")
	signIn(r, "token_rejected", "bad\nname")
	got := out.String()
	if !strings.Contains(got, "step=account result=ok account=alice") || !strings.Contains(got, "result=token_rejected\n") || strings.Contains(got, "secret") || strings.Contains(got, "bad") {
		t.Fatal(got)
	}
}
