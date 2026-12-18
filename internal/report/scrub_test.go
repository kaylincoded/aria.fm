package report

import (
	"strings"
	"testing"
)

// Each case is a line shaped like one aria.log really contains (or could),
// and what must not survive scrubbing (aria.fm-gxdu.4).
func TestScrubRemovesWhatIdentifiesTheListener(t *testing.T) {
	s := Scrubber{
		UserID:     "31fakeuseridforscrubtests000",
		Hostname:   "nova",
		DeviceName: "aria.fm (nova)",
		Home:       "/home/kaylin",
	}
	cases := []struct {
		name, in string
		gone     []string
	}{
		{"librespot sign-in line", `[2026-10-31T06:55:08Z INFO  librespot_core::session] Authenticated as '31fakeuseridforscrubtests000' !`, []string{"31fakeuseridforscrubtests000"}},
		{"credentials json", `{"auth_data":"<redacted>","auth_type":1,"username":"31fakeuseridforscrubtests000"}`, []string{"31fakeuseridforscrubtests000"}},
		{"another user's playlist", `context="spotify:user:someoneelse123:playlist:37i9dQZF1DXcBWIGoYBM5M"`, []string{"someoneelse123"}},
		{"home directory", `aria.fm: logging to /home/kaylin/.config/aria.fm/logs/aria.log`, []string{"/home/kaylin", "kaylin"}},
		{"device name", `resolveAriaDeviceID: device not found device="aria.fm (nova)" attempts=3`, []string{"nova"}},
		{"hostname alone", `mpris: published on nova`, []string{"nova"}},
		{"oauth state in a url", `https://accounts.spotify.com/authorize?client_id=abc&state=Zq3fakeStateForTest_Ab&scope=x`, []string{"Zq3fakeStateForTest_Ab"}},
		{"oauth code in a url", `GET /callback?code=AQD3xYz-very-secret_code123&state=s`, []string{"AQD3xYz-very-secret_code123"}},
		{"bearer header", `Authorization: Bearer BQC4kq0-abc.def_ghi`, []string{"BQC4kq0-abc.def_ghi"}},
		{"token field", `"access_token":"BQDsecretvalue123","refresh_token": "AQCrefresh456"`, []string{"BQDsecretvalue123", "AQCrefresh456"}},
		{"client token header", `client-token: AABx9secret`, []string{"AABx9secret"}},
		{"email", `signed in as listener.name+tag@example.co.uk`, []string{"listener.name+tag@example.co.uk"}},
		{"ipv4", `dial tcp 203.0.113.45:4070: connection refused`, []string{"203.0.113.45"}},
		{"ipv6", `dial tcp [2001:db8:85a3::8a2e:370:7334]:443`, []string{"2001:db8:85a3::8a2e:370:7334"}},
		{"mac address", `iface wlan0 hw a4:5e:60:d2:1f:0b`, []string{"a4:5e:60:d2:1f:0b"}},
		// A device id is the same in every report from one machine: an
		// install id in all but name (aria.fm-gxdu.5, found in a live run).
		{"device id in a url", `PUT /v1/me/player/play?device_id=4a916840-8326-4c67-9d76-4ae9721c352c  status=204`, []string{"4a916840-8326-4c67-9d76-4ae9721c352c"}},
		{"device id in json", `{"device_id":"0d1c7e5a9b8f4e2d3c4b5a6978f8e9d0c1b2a3f4","volume":50}`, []string{"0d1c7e5a9b8f4e2d3c4b5a6978f8e9d0c1b2a3f4"}},
		{"device id in a log field", `resolveAriaDeviceID: cached device=<device> id=0d1c7e5a9b8f4e2d3c4b5a6978f8e9d0c1b2a3f4`, []string{"0d1c7e5a9b8f4e2d3c4b5a6978f8e9d0c1b2a3f4"}},
		// The Web API names the same device by a UUID, and logs it under a
		// bare "id" no key rule can safely catch; R-3HGKY carried one.
		{"web api device id in a log field", `resolveAriaDeviceID: cached  device="<device>" id=1f0e2d3c-4b5a-4697-8877-a6b5c4d3e2f1`, []string{"1f0e2d3c-4b5a-4697-8877-a6b5c4d3e2f1"}},
		{"web api device id in json", `{"id":"1F0E2D3C-4B5A-4697-8877-A6B5C4D3E2F1","is_active":true}`, []string{"1F0E2D3C-4B5A-4697-8877-A6B5C4D3E2F1"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := s.Scrub(c.in)
			for _, g := range c.gone {
				if strings.Contains(got, g) {
					t.Errorf("%q survived: %s", g, got)
				}
			}
		})
	}
}

// Scrubbing must leave what makes a log useful: times, levels, areas,
// status codes, durations, track and artist ids, the AP host.
func TestScrubKeepsWhatMakesTheLogUseful(t *testing.T) {
	s := Scrubber{UserID: "31fakeuseridforscrubtests000", Hostname: "nova", Home: "/home/kaylin"}
	keep := []string{
		`2026/10/30 22:55:07 webapi: GET /v1/me/player/queue → 200 (202ms)`,
		`[2026-10-31T06:55:07Z INFO  librespot_core::session] Connecting to AP "ap-guc3.spotify.com:4070"`,
		`playing spotify:track:5rYlZ8gsixT7gM3ny5qBYJ position_ms=0`,
		`updater: v0.8.1 declares no applyable artifact for this install (linux/amd64/tarball)`,
		`auth: callback hit: /callback (error="" hasCode=true)`,
	}
	for _, line := range keep {
		if got := s.Scrub(line); got != line {
			t.Errorf("changed a harmless line:\n in: %s\nout: %s", line, got)
		}
	}
}

// An empty identity must not turn into a pattern that eats everything.
func TestScrubWithNoIdentityStillWorks(t *testing.T) {
	var s Scrubber
	in := "2026/10/30 webapi: GET /v1/me → 200 (229ms)"
	if got := s.Scrub(in); got != in {
		t.Errorf("got %q", got)
	}
}
