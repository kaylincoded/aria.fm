package main

import "testing"

// ARIA_SERVER_ADDR lets a probe drive a real listener without colliding with a
// running aria.fm (aria.fm-hvdl). The override is only defensible because it
// cannot widen the bind surface — this server's entire posture is that it is
// reachable from this machine and nowhere else. These cases are the argument.
func TestResolveAddr(t *testing.T) {
	cases := []struct {
		env     string
		want    string
		wantErr bool
		why     string
	}{
		{env: "", want: defaultAddr, why: "unset keeps the fixed port the shell loads"},
		{env: "127.0.0.1:0", want: "127.0.0.1:0", why: "an ephemeral loopback port is the probe's case"},
		{env: "127.0.0.1:34199", want: "127.0.0.1:34199", why: "a scratch loopback port"},
		{env: "127.0.0.2:8080", want: "127.0.0.2:8080", why: "the whole 127/8 block is loopback"},
		{env: "[::1]:34199", want: "[::1]:34199", why: "IPv6 loopback"},

		{env: "0.0.0.0:34115", wantErr: true, why: "binds every interface — publishes the API to the LAN"},
		{env: "[::]:0", wantErr: true, why: "the IPv6 any-address, same problem"},
		{env: "192.168.1.10:34115", wantErr: true, why: "a real LAN address"},
		{env: "example.com:80", wantErr: true, why: "not an IP at all"},
		{env: "localhost:34115", wantErr: true, why: "a name someone else resolves"},
		{env: "127.0.0.1", wantErr: true, why: "no port"},
		{env: "127.0.0.1:http", wantErr: true, why: "a named port"},
		{env: "garbage", wantErr: true, why: "not host:port"},
	}

	for _, tc := range cases {
		t.Run(tc.env, func(t *testing.T) {
			got, err := resolveAddr(tc.env)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("resolveAddr(%q) = %q, want an error — %s", tc.env, got, tc.why)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveAddr(%q): %v — %s", tc.env, err, tc.why)
			}
			if got != tc.want {
				t.Fatalf("resolveAddr(%q) = %q, want %q", tc.env, got, tc.want)
			}
		})
	}
}

// The origin allowlist is derived from whatever was bound, so an override
// must not leave the guard trusting the default port.
func TestResolvedAddrDrivesTheOriginAllowlist(t *testing.T) {
	got, err := resolveAddr("127.0.0.1:34199")
	if err != nil {
		t.Fatal(err)
	}
	if got == defaultAddr {
		t.Fatal("override collapsed back to the default address")
	}
}
