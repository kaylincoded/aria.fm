package apicred

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const good = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestLoad(t *testing.T) {
	env := func(v string) func(string) string {
		return func(k string) string {
			if k == EnvVar {
				return v
			}
			return ""
		}
	}
	if c, minted, err := Load(env(good)); err != nil || minted || c != good {
		t.Fatalf("from env: got %q minted=%v err=%v", c, minted, err)
	}
	for _, bad := range []string{"short", strings.ToUpper(good), good + "zz", "not hex at all, but long enough to pass a length check!!"} {
		if _, _, err := Load(env(bad)); err == nil {
			t.Errorf("Load accepted malformed credential %q", bad)
		}
	}
	a, minted, err := Load(env(""))
	if err != nil || !minted || !format.MatchString(a) {
		t.Fatalf("mint: got %q minted=%v err=%v", a, minted, err)
	}
	b, _, _ := Load(env(""))
	if a == b {
		t.Fatal("two mints produced the same credential")
	}
}

func TestValid(t *testing.T) {
	cases := []struct {
		name string
		set  func(*http.Request)
		want bool
	}{
		{"bearer", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+good) }, true},
		{"websocket subprotocol", func(r *http.Request) {
			r.Header.Set("Sec-WebSocket-Protocol", Protocol+", "+ProtocolPrefix+good)
		}, true},
		{"subprotocol split across headers", func(r *http.Request) {
			r.Header.Add("Sec-WebSocket-Protocol", Protocol)
			r.Header.Add("Sec-WebSocket-Protocol", ProtocolPrefix+good)
		}, true},
		{"nothing", func(*http.Request) {}, false},
		{"wrong bearer", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+strings.Repeat("0", 64)) }, false},
		{"bearer prefix only", func(r *http.Request) { r.Header.Set("Authorization", "Bearer ") }, false},
		{"other scheme", func(r *http.Request) { r.Header.Set("Authorization", "Basic "+good) }, false},
		{"credential truncated", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+good[:40]) }, false},
		{"protocol without credential", func(r *http.Request) { r.Header.Set("Sec-WebSocket-Protocol", Protocol) }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/api/GetVersion", nil)
			c.set(r)
			if got := Valid(r, good); got != c.want {
				t.Fatalf("Valid = %v, want %v", got, c.want)
			}
		})
	}
	// An empty expected credential must never validate, even against an
	// empty presented one.
	if Valid(httptest.NewRequest(http.MethodPost, "/", nil), "") {
		t.Fatal("empty want validated")
	}
}
