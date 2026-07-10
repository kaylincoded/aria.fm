package localorigin

import (
	"net/http"
	"testing"
)

const serverHost = "127.0.0.1:34115"

func reqWithOrigin(origin string) *http.Request {
	r, _ := http.NewRequest(http.MethodPost, "http://"+serverHost+"/api/SignIn", nil)
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	return r
}

func TestAllowed(t *testing.T) {
	cases := []struct {
		name   string
		origin string
		want   bool
	}{
		{"same-origin renderer", "http://127.0.0.1:34115", true},
		{"absent origin (curl/native/health)", "", true},
		{"cross-origin http site", "http://evil.example", false},
		{"cross-origin https site", "https://evil.example", false},
		{"loopback wrong port", "http://127.0.0.1:9999", false},
		{"localhost alias (not an allowed host)", "http://localhost:34115", false},
		{"malformed origin", "http://[::1", false},
		{"null origin string", "null", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Allowed(reqWithOrigin(c.origin), serverHost)
			if got != c.want {
				t.Errorf("Allowed(origin=%q) = %v, want %v", c.origin, got, c.want)
			}
		})
	}
}
