package report

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"
)

// The outside review of the report pipeline (aria.fm-gxdu.8) found shapes
// the scrubber let through. Each case is a line as it would appear in
// aria.log or a debug print, and the secret it must not carry.
func TestTheScrubberTakesOutWhatTheReviewFound(t *testing.T) {
	s := Scrubber{UserID: "", Hostname: "nova", DeviceName: "aria.fm (nova)", Home: "/home/kaylin"}
	cases := []struct{ name, in, secret string }{
		// aria.fm-gxdu.8.3: the user id is unknown until /v1/me answers, and
		// the engine's stored-credentials event names the account itself.
		{"librespot username, escaped JSON", `librespot event  name=connect:credentials-stored payload="{\"auth_data\":\"x\",\"auth_type\":1,\"username\":\"31ezqk5abcdefghijklmnop\"}"`, "31ezqk5abcdefghijklmnop"},
		{"username key", `username=31ezqk5abcdefghijklmnop`, "31ezqk5abcdefghijklmnop"},
		{"user_name key", `"user_name": "listener42"`, "listener42"},
		// aria.fm-gxdu.8.4: camelCase keys, other auth schemes, cookies.
		{"accessToken", `{"accessToken":"BQDsecretsecret"}`, "BQDsecretsecret"},
		{"refreshToken", `refreshToken=AQCsecretsecret`, "AQCsecretsecret"},
		{"clientToken", `clientToken: "AACsecretsecret"`, "AACsecretsecret"},
		{"apiKey", `apiKey=sk_live_secretsecret`, "sk_live_secretsecret"},
		{"Basic auth", `Authorization: Basic dXNlcjpwYXNzd29yZA==`, "dXNlcjpwYXNzd29yZA=="},
		{"cookie header", `cookie: sp_dc=AQBsecretcookie; sp_key=abc123def`, "AQBsecretcookie"},
		{"sp_dc alone", `sp_dc=AQBsecretcookie`, "AQBsecretcookie"},
		{"IPv6 ending ::", `dial 2001:db8:85a3:: refused`, "2001:db8:85a3::"},
		{"home in another case", `open /home/Kaylin/Music/x.flac`, "Kaylin"},
		{"escaped Windows home", `path="C:\\Users\\kaylin\\AppData"`, "kaylin"},
		{"home under /var", `/var/home/kaylin/.config`, "kaylin"},
		{"hostname in another case", `host NOVA answered`, "NOVA"},
	}
	for _, c := range cases {
		got := s.Scrub(c.in)
		if strings.Contains(got, c.secret) {
			t.Errorf("%s: %q kept %q: %q", c.name, c.in, c.secret, got)
		}
	}

	// With no user id known, a name the log itself reveals anywhere is taken
	// out everywhere: the engine names the account in its own lines too.
	log := strings.Join([]string{
		`[INFO  librespot_core::session] Authenticated as '31ezqk5abcdefghijklmnop' !`,
		`[WARN  librespot_core::dealer] failure during data parsing for hm://collection/collection/31ezqk5abcdefghijklmnop/json`,
		`play: issued context=spotify:user:31ezqk5abcdefghijklmnop:collection`,
	}, "\n")
	if got := s.Scrub(log); strings.Contains(got, "31ezqk5abcdefghijklmnop") {
		t.Errorf("a name the log reveals survived elsewhere in it:\n%s", got)
	}
	if got := s.Scrub(`hm://collection/collection/31ezqk5abcdefghijklmnop/json` + "\n" + `username=31ezqk5abcdefghijklmnop`); strings.Contains(got, "31ezqk5abcdefghijklmnop") {
		t.Errorf("a name revealed by a username field survived elsewhere: %s", got)
	}

	// And what must survive: the scrubber may not wreck a log it cleans.
	keep := []string{
		`hasCode=true`,
		`librespot_core::session connected`,
		`22:55:07.123 INFO`,
		`the basic plan`,
		`a casanova song`,
	}
	for _, in := range keep {
		if got := s.Scrub(in); got != in {
			t.Errorf("Scrub(%q) = %q, want it unchanged", in, got)
		}
	}
	if got := s.Scrub("context=spotify:user:spotify:playlist:37i9dQZF1DX\nspotify connect ready"); !strings.Contains(got, "spotify connect ready") {
		t.Errorf("an old service-owned playlist URI made the service's name a name to scrub: %q", got)
	}
	if got := s.Scrub(`/var/home/kaylin/x`); strings.Contains(got, "/var~") {
		t.Errorf("a home under /var became %q: the path should keep its shape", got)
	}
}

// aria.fm-gxdu.8.6: the service refuses a screenshot wider or taller than
// MaxScreenshotSide whatever its size in bytes, so a 5K window's capture,
// small because it is mostly flat colour, must still be brought within it.
func TestAScreenshotIsBroughtWithinTheSidesTheServiceTakes(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 5120, 2880))
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	if b.Len() > LimitScreenshot {
		t.Fatalf("fixture is %d bytes, over the limit; it must be small to test the sides", b.Len())
	}
	got, err := FitScreenshot(b.Bytes(), LimitScreenshot)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(got))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width > MaxScreenshotSide || cfg.Height > MaxScreenshotSide {
		t.Fatalf("screenshot is %d×%d, over the service's %d px side", cfg.Width, cfg.Height, MaxScreenshotSide)
	}
}
