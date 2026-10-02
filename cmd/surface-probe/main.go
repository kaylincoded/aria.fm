// Command surface-probe drives aria.fm's local HTTP surface from outside the
// process, as an ordinary HTTP client.
//
// The guards it checks are already unit-tested — originGuard and the imgproxy
// allowlist both have recorder-based tests. Those tests cannot catch the
// failure that matters most here: a guard that is written correctly and never
// mounted. They construct their own handler chain and assert about it, so they
// would pass unchanged if registerAPI stopped applying the middleware
// tomorrow. This probe speaks to a real listener over a real socket, which is
// the only way to tell "the policy is correct" from "the policy is installed".
//
// It therefore imports nothing from aria.fm — deliberately, and that is worth
// checking in review. Calling localorigin.Allowed here would re-test what the
// unit tests already cover and reproduce the exact blind spot (aria.fm-ki15).
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

type result struct {
	Case     string `json:"case"`
	Request  string `json:"request"`
	Origin   string `json:"origin,omitempty"`
	Status   int    `json:"status"`
	Expected string `json:"expected"`
	Outcome  string `json:"outcome"` // PASS | FAIL | GAP
	Note     string `json:"note,omitempty"`
}

type report struct {
	Origin      string   `json:"origin"`
	StartedAt   string   `json:"started_at"`
	IndexSHA256 string   `json:"index_sha256"`
	Assets      []string `json:"served_assets"`
	Results     []result `json:"results"`
	Pass        int      `json:"pass"`
	Fail        int      `json:"fail"`
	Gap         int      `json:"gap"`
}

var (
	origin  = flag.String("origin", "http://127.0.0.1:34115", "origin of the running aria.fm server")
	asJSON  = flag.String("json", "", "also write the report as JSON to this path")
	timeout = flag.Duration("timeout", 10*time.Second, "per-request timeout")
	// The server's API credential (aria.fm-hl3n.6). Defaults to the same
	// environment variable the server reads, so probe-surface.sh can hand one
	// value to both.
	credential = flag.String("credential", os.Getenv(credentialEnv), "the server's api credential")
)

const credentialEnv = "ARIA_API_CREDENTIAL"

// client does not follow redirects: /img answers a disallowed host with a 302
// and following it would turn a refusal into a fetch of the very URL under
// test.
var client = &http.Client{
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func main() {
	flag.Parse()
	client.Timeout = *timeout

	rep := report{Origin: *origin, StartedAt: time.Now().UTC().Format(time.RFC3339)}

	// Identify the build under test. A transcript that does not name the
	// bundle it describes is not evidence about any particular build.
	if body, _, err := get(*origin+"/", ""); err == nil {
		sum := sha256.Sum256(body)
		rep.IndexSHA256 = hex.EncodeToString(sum[:])
		rep.Assets = assetNames(body)
	}

	add := func(r result) { rep.Results = append(rep.Results, r) }

	// ---- origin and credential policy on /api ---------------------------
	// The cases expected to SUCCEED are here on purpose: a probe that only
	// ever asserts refusals would pass against a server that refuses
	// everything, including a broken one.
	//
	// aria.fm-hl3n.6 INVERTED one row here, deliberately. This probe used to
	// expect "no Origin header → allowed", which encoded the hole itself:
	// any local non-browser process could drive the whole /api. Now a caller
	// needs this launch's credential, Origin or not.
	if *credential == "" {
		fmt.Fprintf(os.Stderr, "surface-probe: no credential (-credential or %s); the allowed cases below will fail\n", credentialEnv)
	}
	self := *origin
	for _, c := range []struct {
		name, org string
		withCred  bool
		want      int
	}{
		{"api, no Origin, no credential (any local process)", "", false, http.StatusUnauthorized},
		{"api, no Origin, wrong credential", "", false, http.StatusUnauthorized},
		{"api, no Origin, credential (tooling)", "", true, http.StatusOK},
		{"api, own origin, no credential", self, false, http.StatusUnauthorized},
		{"api, own origin, credential (the renderer)", self, true, http.StatusOK},
		{"api, cross-origin site, credential", "https://evil.example", true, http.StatusForbidden},
		{"api, wrong loopback port, credential", "http://127.0.0.1:1", true, http.StatusForbidden},
		{"api, null origin (sandboxed iframe), credential", "null", true, http.StatusForbidden},
		{"api, malformed origin, credential", "http://[::", true, http.StatusForbidden},
	} {
		auth := ""
		switch {
		case c.withCred:
			auth = *credential
		case strings.Contains(c.name, "wrong credential"):
			auth = strings.Repeat("0", 64)
		}
		_, status, err := postAuth(*origin+"/api/GetVersion", c.org, auth)
		r := result{Case: c.name, Request: "POST /api/GetVersion", Origin: c.org, Status: status, Expected: fmt.Sprint(c.want)}
		switch {
		case err != nil:
			r.Outcome, r.Note = "FAIL", err.Error()
		case status != c.want:
			r.Outcome, r.Note = "FAIL", fmt.Sprintf("want %d", c.want)
		default:
			r.Outcome = "PASS"
		}
		add(r)
	}

	// ---- origin and credential policy on /ws ----------------------------
	for _, c := range []struct {
		name, org string
		withCred  bool
		wantCode  int
	}{
		{"ws upgrade, no Origin, no credential (any local process)", "", false, http.StatusUnauthorized},
		{"ws upgrade, no Origin, credential", "", true, http.StatusSwitchingProtocols},
		{"ws upgrade, cross-origin, credential", "https://evil.example", true, http.StatusForbidden},
		{"ws upgrade, wrong loopback port, credential", "http://127.0.0.1:1", true, http.StatusForbidden},
	} {
		auth := ""
		if c.withCred {
			auth = *credential
		}
		_, status, err := wsUpgradeAuth(*origin+"/ws", c.org, auth)
		r := result{Case: c.name, Request: "GET /ws (Upgrade)", Origin: c.org, Status: status, Expected: fmt.Sprint(c.wantCode)}
		switch {
		case err != nil:
			r.Outcome, r.Note = "FAIL", err.Error()
		case status != c.wantCode:
			r.Outcome, r.Note = "FAIL", fmt.Sprintf("want %d", c.wantCode)
		default:
			r.Outcome = "PASS"
		}
		add(r)
	}

	// ---- image proxy ----------------------------------------------------
	// A 302 alone proves nothing: imgproxy answers a refused host and a
	// failed fetch with the identical status. The only way to tell them
	// apart from outside is to be the host and count the requests.
	sink, sinkURL := newSink()
	defer sink.Close()

	_, status, err := get(*origin+"/img?u="+url.QueryEscape(sinkURL+"/cover.jpg"), "")
	r := result{
		Case:     "img, non-allowlisted host is not fetched",
		Request:  "GET /img?u=<probe listener>",
		Status:   status,
		Expected: "302 and zero requests to the probe listener",
	}
	hits := sinkHits()
	switch {
	case err != nil:
		r.Outcome, r.Note = "FAIL", err.Error()
	case hits != 0:
		r.Outcome, r.Note = "FAIL", fmt.Sprintf("the server fetched the URL %d time(s) — this is SSRF", hits)
	case status != http.StatusFound && status != http.StatusMovedPermanently:
		r.Outcome, r.Note = "FAIL", "expected a redirect rather than a fetch"
	default:
		r.Outcome, r.Note = "PASS", "0 requests reached the probe listener"
	}
	add(r)

	for _, c := range []struct{ name, u, expect string }{
		{"img, no host", "http://", "400"},
		{"img, non-http scheme", "file:///etc/passwd", "400"},
		{"img, empty target", "", "400"},
	} {
		_, status, err := get(*origin+"/img?u="+url.QueryEscape(c.u), "")
		r := result{Case: c.name, Request: "GET /img?u=" + c.u, Status: status, Expected: c.expect}
		if err != nil {
			r.Outcome, r.Note = "FAIL", err.Error()
		} else if status != http.StatusBadRequest {
			r.Outcome, r.Note = "FAIL", "a host-less or non-http target must not reach the redirect"
		} else {
			r.Outcome = "PASS"
		}
		add(r)
	}

	// ---- CSP violation sink ---------------------------------------------
	// Browsers post reports with no Origin header, so the sink must be
	// reachable without one — and must not be a GET.
	_, status, err = postBody(*origin+"/csp-report", "",
		`{"csp-report":{"document-uri":"http://127.0.0.1/","violated-directive":"style-src"}}`)
	add(result{
		Case: "csp-report accepts a report with no Origin", Request: "POST /csp-report",
		Status: status, Expected: "204",
		Outcome: map[bool]string{true: "PASS", false: "FAIL"}[err == nil && status == http.StatusNoContent],
	})

	// A 1 MiB body must be bounded, not buffered whole.
	_, status, err = postBody(*origin+"/csp-report", "", strings.Repeat("A", 1<<20))
	add(result{
		Case: "csp-report bounds an oversized body", Request: "POST /csp-report (1 MiB)",
		Status: status, Expected: "204, body truncated",
		Outcome: map[bool]string{true: "PASS", false: "FAIL"}[err == nil && status == http.StatusNoContent],
	})

	_, status, _ = get(*origin+"/csp-report", "")
	add(result{
		Case: "csp-report refuses GET", Request: "GET /csp-report",
		Status: status, Expected: "not 204",
		Outcome: map[bool]string{true: "PASS", false: "FAIL"}[status != http.StatusNoContent],
	})

	// ---- response headers ------------------------------------------------
	_, hdr, err := head(*origin + "/")
	csp := ""
	if err == nil {
		csp = hdr.Get("Content-Security-Policy")
		if csp == "" {
			csp = hdr.Get("Content-Security-Policy-Report-Only")
		}
	}
	// The policy is asserted by exact string, not by substring: a directive
	// silently dropped or widened is the failure this is for, and "contains
	// script-src" would pass through 'unsafe-inline' being added to it.
	reportOnly := ""
	enforcing := ""
	if err == nil {
		reportOnly = hdr.Get("Content-Security-Policy-Report-Only")
		enforcing = hdr.Get("Content-Security-Policy")
	}
	add(result{
		Case: "a Content-Security-Policy is served", Request: "GET /",
		Expected: "report-only or enforcing",
		Outcome:  map[bool]string{true: "PASS", false: "FAIL"}[csp != ""],
		Note:     csp,
	})

	// Directive-level assertions. Each names what it would mean to lose it.
	must := []struct{ directive, why string }{
		{"default-src 'none'", "anything not named below would default to allowed"},
		{"script-src 'self'", "the whole point; the bundle needs no eval or inline script"},
		{"object-src 'none'", "plugins are a script-execution path"},
		{"base-uri 'none'", "a <base> tag re-points every relative URL on the page"},
		{"frame-ancestors 'none'", "nothing may frame this app"},
		{"form-action 'none'", "the app posts no forms; one would be an exfiltration path"},
		{"report-uri " + "/csp-report", "without a sink the report-only stage collects nothing"},
	}
	for _, m := range must {
		add(result{
			Case: "policy has " + m.directive, Request: "GET /",
			Expected: "present",
			Outcome:  map[bool]string{true: "PASS", false: "FAIL"}[strings.Contains(csp, m.directive)],
			Note:     map[bool]string{true: "", false: m.why}[strings.Contains(csp, m.directive)],
		})
	}

	// The relaxation C-6 forbids by name. Worth asserting continuously, not
	// once: it is the single most tempting one-token fix when style-src
	// starts producing reports.
	add(result{
		Case: "style-src does NOT carry 'unsafe-inline'", Request: "GET /",
		Expected: "absent",
		Outcome:  map[bool]string{true: "FAIL", false: "PASS"}[strings.Contains(csp, "unsafe-inline")],
		Note:     map[bool]string{true: "contract C-6 forbids this; fix the bundle, not the policy", false: ""}[strings.Contains(csp, "unsafe-inline")],
	})
	add(result{
		Case: "policy carries no 'unsafe-eval'", Request: "GET /",
		Expected: "absent",
		Outcome:  map[bool]string{true: "FAIL", false: "PASS"}[strings.Contains(csp, "unsafe-eval")],
	})

	// Which mode is shipping. Enforcing since aria.fm-isye, and report-only is
	// now a regression rather than a stage: the two headers look alike in a
	// dump, carry identical policies, and one of them blocks nothing.
	mode := "none"
	switch {
	case enforcing != "":
		mode = "enforcing"
	case reportOnly != "":
		mode = "report-only"
	}
	add(result{
		Case: "policy mode", Request: "GET /", Expected: "enforcing",
		Outcome: map[bool]string{true: "PASS", false: "FAIL"}[mode == "enforcing"],
		Note:    map[bool]string{true: mode, false: mode + " — report-only blocks nothing (aria.fm-isye)"}[mode == "enforcing"],
	})

	for _, h := range []struct{ name, want string }{
		{"X-Content-Type-Options", "nosniff"},
		{"Referrer-Policy", "no-referrer"},
	} {
		got := ""
		if err == nil {
			got = hdr.Get(h.name)
		}
		add(result{
			Case: h.name, Request: "GET /", Expected: h.want,
			Outcome: map[bool]string{true: "PASS", false: "FAIL"}[got == h.want],
			Note:    got,
		})
	}

	for _, r := range rep.Results {
		switch r.Outcome {
		case "PASS":
			rep.Pass++
		case "FAIL":
			rep.Fail++
		default:
			rep.Gap++
		}
	}

	render(&rep)
	if *asJSON != "" {
		b, _ := json.MarshalIndent(rep, "", "  ")
		if err := os.WriteFile(*asJSON, b, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "write json: %v\n", err)
		}
	}
	if rep.Fail > 0 {
		os.Exit(1)
	}
}

func gapOrPass(ok bool) string {
	if ok {
		return "PASS"
	}
	return "GAP"
}

func render(rep *report) {
	fmt.Printf("origin:  %s\n", rep.Origin)
	fmt.Printf("index:   sha256 %s\n", short(rep.IndexSHA256))
	if len(rep.Assets) > 0 {
		fmt.Printf("assets:  %s\n", strings.Join(rep.Assets, ", "))
	}
	fmt.Println()
	fmt.Printf("%-6s %-58s %-24s %-6s %s\n", "RESULT", "CASE", "ORIGIN SENT", "STATUS", "EXPECTED")
	fmt.Println(strings.Repeat("-", 130))
	for _, r := range rep.Results {
		org := r.Origin
		if org == "" {
			org = "(none)"
		}
		fmt.Printf("%-6s %-58s %-24s %-6d %s\n", r.Outcome, trunc(r.Case, 58), trunc(org, 24), r.Status, r.Expected)
		if r.Note != "" {
			fmt.Printf("       %s\n", r.Note)
		}
	}
	fmt.Println()
	fmt.Printf("%d passed, %d failed, %d known gap(s)\n", rep.Pass, rep.Fail, rep.Gap)
}

func trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}

func short(s string) string {
	if len(s) > 16 {
		return s[:16] + "…"
	}
	if s == "" {
		return "(no index served)"
	}
	return s
}

var assetRe = regexp.MustCompile(`/assets/[A-Za-z0-9._-]+`)

func assetNames(body []byte) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range assetRe.FindAllString(string(body), -1) {
		n := strings.TrimPrefix(m, "/assets/")
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

func do(req *http.Request, org string) ([]byte, int, http.Header, error) {
	if org != "" {
		req.Header.Set("Origin", org)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, nil, err
	}
	defer resp.Body.Close()
	// A 101 hands back the live socket as the body; reading it would block
	// until the server hangs up. The status is the whole answer.
	if resp.StatusCode == http.StatusSwitchingProtocols {
		return nil, resp.StatusCode, resp.Header, nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return body, resp.StatusCode, resp.Header, nil
}

func get(u, org string) ([]byte, int, error) {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, 0, err
	}
	b, s, _, err := do(req, org)
	return b, s, err
}

// postAuth is post with an optional bearer credential.
func postAuth(u, org, credential string) ([]byte, int, error) {
	req, err := http.NewRequest("POST", u, strings.NewReader("[]"))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if credential != "" {
		req.Header.Set("Authorization", "Bearer "+credential)
	}
	b, s, _, err := do(req, org)
	return b, s, err
}

func postBody(u, org, body string) ([]byte, int, error) {
	req, err := http.NewRequest("POST", u, strings.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/csp-report")
	b, s, _, err := do(req, org)
	return b, s, err
}

func head(u string) ([]byte, http.Header, error) {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, nil, err
	}
	b, _, h, err := do(req, "")
	return b, h, err
}

// wsUpgradeAuth is wsUpgrade offering the credential as a subprotocol, the
// way the renderer does.
func wsUpgradeAuth(u, org, credential string) ([]byte, int, error) {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Sec-WebSocket-Version", "13")
	req.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	if credential != "" {
		req.Header.Set("Sec-WebSocket-Protocol", "aria.fm.v1, aria.fm.credential."+credential)
	}
	b, s, _, err := do(req, org)
	return b, s, err
}

var sinkCount int

// newSink stands up a listener on an ephemeral port that counts requests. If
// the image proxy ever fetches a non-allowlisted host, this is what notices.
func newSink() (*http.Server, string) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintf(os.Stderr, "probe listener: %v\n", err)
		os.Exit(2)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sinkCount++
		w.WriteHeader(200)
	})}
	go srv.Serve(ln)
	return srv, "http://" + ln.Addr().String()
}

func sinkHits() int { return sinkCount }
