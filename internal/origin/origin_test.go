package origin

import "testing"

func TestParseAccepted(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"http://127.0.0.1:8000/mcp", "http://127.0.0.1:8000/mcp"},
		{"https://[::1]:8443/api/mcp", "https://[::1]:8443/api/mcp"},
		{"http://localhost:9000", "http://127.0.0.1:9000/"},
	} {
		t.Run(tc.in, func(t *testing.T) {
			got, err := Parse(tc.in)
			if err != nil || got.URL != tc.want {
				t.Fatalf("got %#v %v; want %s", got, err, tc.want)
			}
		})
	}
}
func TestParseRejected(t *testing.T) {
	for _, in := range []string{"", "https://example.org:443/mcp", "http://0.0.0.0:8000/mcp", "http://192.168.1.1:80/", "http://169.254.169.254:80/", "http://127.0.0.2:8000/", "http://[::ffff:127.0.0.1]:80/", "http://localhost/mcp", "http://localhost:0/", "http://localhost:65536/", "http://user:pass@localhost:80/", "http://localhost:80/mcp?token=x", "http://localhost:80/mcp#", "file:///tmp/mcp", "http://localhost:80/a/../mcp", "http://localhost:80/a%2fb", "http://localhost:80/a%5cb", "http://localhost:80/a%00b", " http://localhost:80/", "http://localhost:80/a\\b"} {
		t.Run(in, func(t *testing.T) {
			if _, err := Parse(in); err == nil {
				t.Fatal("unexpected acceptance")
			}
		})
	}
}
