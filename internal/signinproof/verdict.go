package signinproof

import (
	"fmt"
	"sort"
	"strings"
)

// Log markers. These are the exact strings app/app.go writes on the sign-in
// path, named here so the run script and the verdict agree on one spelling
// and a rename on either side fails a test rather than a run.
const (
	MarkerWebAPIGrant    = "aria: SignIn succeeded (web api grant)"
	MarkerLibrespotGrant = "aria: SignIn succeeded (librespot grant)"
	// MarkerConsentOnRestart is app/app.go's migration path in
	// startSessionAsync: it fires when the Web API grant is held and the
	// librespot grant is NOT, and it opens a browser. On a cold restart that
	// is precisely the "browser round-trip" contract C-2 forbids, which is
	// why the restart phase is a discriminator and not just a convenience.
	MarkerConsentOnRestart = "aria: startSession: no librespot grant yet — opening consent"
)

// Consent loopback ports, from internal/auth/defaults.go. auth.SignIn binds
// the redirect URI's port BEFORE opening the browser (the fix recorded in
// memory oauth-loopback-race), so a bind is a reliable, browser-agnostic
// signal that a consent round-trip started — more reliable than watching for
// a browser process, which may already be running.
const (
	ConsentPortWebAPI    = 8888
	ConsentPortLibrespot = 5588
)

// Keyring entry names, from internal/auth/{store,defaults}.go. Entry NAMES
// are the only keyring state this rig ever handles; no code path in this
// package or its binary reads a secret value.
const (
	KeyringService      = "aria.fm"
	EntryWebAPI         = "spotify"
	EntryLibrespot      = "spotify-librespot"
	EventSessionPlaying = "connect:playing"
)

// KeyringSnapshot is an inventory of one service's items, by entry name and
// COUNT. The count is the point: go-keyring's Get and Delete both act on
// SearchItems()[0], so a second item with the same {service, username}
// attributes is invisible to the app and is picked up or deleted at random.
// A snapshot that only said "present" could not tell a clean entry from a
// shadowed one.
type KeyringSnapshot struct {
	Service string         `json:"service"`
	Entries map[string]int `json:"entries"`
	// Foreign lists entry names holding at least one item whose attribute
	// set is not exactly {service, username} — the signature of an item
	// written by something other than go-keyring (secret-tool adds
	// xdg:schema, for one). Such an item still matches go-keyring's subset
	// search, so the app may read it, and `secret-tool clear` will not
	// remove go-keyring's item nor vice versa.
	Foreign []string `json:"foreign"`
	Total   int      `json:"total"`
}

func (k *KeyringSnapshot) count(name string) int {
	if k == nil {
		return 0
	}
	return k.Entries[name]
}

func (k *KeyringSnapshot) foreign() bool { return k != nil && len(k.Foreign) > 0 }

// otherEntries names items under the service that are neither grant — a
// stats.fm token, say. Reported, never failed on: the contract is about the
// two grants living apart, and it says nothing about what else may share the
// service.
func (k *KeyringSnapshot) otherEntries() []string {
	if k == nil {
		return nil
	}
	var out []string
	for name := range k.Entries {
		if name != EntryWebAPI && name != EntryLibrespot {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// Phase is what was observed across one window of the run.
type Phase struct {
	// Markers are the log marker constants above that appeared, after
	// redaction, in the captured log for this phase.
	Markers []string `json:"markers"`
	// Events are WebSocket event names from the /ws stream, in arrival
	// order. connect:connected is the one that cannot be faked by the Web
	// API grant: it comes from librespot's own session, which spclient
	// refuses to open for an Aria-id bearer (internal/auth/defaults.go).
	Events []string `json:"events"`
	// ConsentPortsBound lists loopback ports seen bound during the phase.
	ConsentPortsBound []int `json:"consent_ports_bound"`
	// ActiveDevice is the Spotify Connect device name reported as active.
	// It must be THIS install's device — see app.connectDeviceName — or the
	// audible track in the recording proves only that some other client is
	// playing, which grant 1 alone is perfectly capable of arranging.
	ActiveDevice string `json:"active_device"`
	// Leaks is how many credential-shaped strings survived redaction in
	// this phase's captured log.
	Leaks int `json:"leaks"`
}

func (p Phase) has(marker string) bool {
	for _, m := range p.Markers {
		if m == marker {
			return true
		}
	}
	return false
}

func (p Phase) sawEvent(name string) bool {
	for _, e := range p.Events {
		if e == name {
			return true
		}
	}
	return false
}

func (p Phase) boundAnyConsentPort() bool { return len(p.ConsentPortsBound) > 0 }

// Run is the whole observation record the run script writes.
type Run struct {
	Recording    string           `json:"recording"`
	DeviceName   string           `json:"expected_device_name"`
	BeforeClear  *KeyringSnapshot `json:"keyring_before_clear"`
	AfterClear   *KeyringSnapshot `json:"keyring_after_clear"`
	AfterSignIn  *KeyringSnapshot `json:"keyring_after_signin"`
	AfterRestart *KeyringSnapshot `json:"keyring_after_restart"`
	SignIn       Phase            `json:"signin"`
	Restart      Phase            `json:"restart"`
}

// Clause is one testable sentence from contract C-2.
type Clause struct {
	ID     string
	Text   string
	Pass   bool
	Detail string
}

// Verdict is the whole contract, decided.
type Verdict struct {
	Clauses []Clause
}

// Pass is true only when every clause passes. There is no partial credit
// here on purpose: "a partial sign-in is a failure, not a degraded success"
// is the contract's own wording, and a rig that reported 6/7 would reproduce
// the exact reading error it exists to prevent.
func (v Verdict) Pass() bool {
	for _, c := range v.Clauses {
		if !c.Pass {
			return false
		}
	}
	return true
}

func (v Verdict) String() string {
	var b strings.Builder
	for _, c := range v.Clauses {
		mark := "FAIL"
		if c.Pass {
			mark = "pass"
		}
		fmt.Fprintf(&b, "%-4s  %-4s  %s\n            %s\n", c.ID, mark, c.Text, c.Detail)
	}
	if v.Pass() {
		b.WriteString("\nC-2: every clause passes. Human review of the recording is still required.\n")
	} else {
		b.WriteString("\nC-2: NOT satisfied.\n")
	}
	return b.String()
}

// Decide turns an observation record into a verdict.
//
// The clause that earns this function is C2. Contract C-2 exists because
// grant 1 alone looks like a successful sign-in: the library loads, /v1/me
// answers, and App.IsSignedIn() — which consults the Web API grant and
// nothing else (app/app.go) — returns true. Every other clause here is
// checkable; C2 is the one that decides whether the artifact is worth
// anything, so it is checked three independent ways and requires all three.
func Decide(r Run) Verdict {
	v := Verdict{}
	add := func(id, text string, pass bool, format string, args ...any) {
		v.Clauses = append(v.Clauses, Clause{id, text, pass, fmt.Sprintf(format, args...)})
	}

	// P1 — the run started from a cleared keyring.
	//
	// "Cleared" is zero ITEMS under the service, not "the app says it is
	// signed out" and not "Get returned ErrNotFound". Those two answer the
	// question through go-keyring's SearchItems()[0], which returns one
	// arbitrary match, so both report a clean slate while a shadow item is
	// still sitting there ready to be read back.
	clearedOK := r.AfterClear != nil && r.AfterClear.Total == 0
	add("P1", "the run began from a CLEARED keyring", clearedOK,
		"after the clear: %s (before: %s)", describe(r.AfterClear), describe(r.BeforeClear))

	// D1 — both grants obtained.
	bothMarkers := r.SignIn.has(MarkerWebAPIGrant) && r.SignIn.has(MarkerLibrespotGrant)
	add("D1", "sign-in obtained BOTH grants — Web API and librespot session", bothMarkers,
		"web-api marker=%v librespot marker=%v", r.SignIn.has(MarkerWebAPIGrant), r.SignIn.has(MarkerLibrespotGrant))

	// D2 — each grant in its own entry, exactly once, unshadowed.
	//
	// JUDGED ON COUNTS, NOT ON ATTRIBUTES, and the first run of this rig is
	// why. It failed a sound sign-in by calling both items foreign, because
	// it treated any attribute beyond {service, username} as another tool's
	// fingerprint. libsecret adds xdg:schema on store whoever writes, so the
	// items the app had just created from an EMPTY keyring were flagged as
	// not its own. The attribute VALUE does not separate them either: the
	// app's items and secret-tool's both read org.freedesktop.Secret.Generic.
	// There is no attribute reading that identifies the writer, so the check
	// was not mis-tuned, its premise was false.
	//
	// The count survives, and it is the reading that catches the real trap.
	// go-keyring acts on SearchItems()[0] — one arbitrary match — so a second
	// item under the same {service, username} is invisible to the app, may be
	// the one it reads back, and is not removed when it deletes "the" entry.
	// That shadowing shows up as a count above one whoever wrote it, which is
	// what the memory note keyring-secret-tool-duplicates records and what
	// this clause exists to refuse.
	web, lrs := r.AfterSignIn.count(EntryWebAPI), r.AfterSignIn.count(EntryLibrespot)
	ownEntries := web == 1 && lrs == 1
	add("D2", "each grant written to its OWN keyring entry", ownEntries,
		"%q=%d %q=%d (want 1 each; >1 means a shadowed entry) other entries: %v",
		EntryWebAPI, web, EntryLibrespot, lrs, orNone(r.AfterSignIn.otherEntries()))

	// D3 — cold restart resumes signed in with NO browser round-trip.
	//
	// Two signals, both required. The port bind is the direct reading of
	// "browser round-trip"; the log marker is app/app.go announcing the
	// migration path that causes one. They can disagree — a consent the
	// user dismissed instantly still bound the port — and either one alone
	// is a failure.
	restartQuiet := !r.Restart.boundAnyConsentPort() && !r.Restart.has(MarkerConsentOnRestart)
	restartResumed := r.Restart.sawEvent("connect:connected")
	add("D3", "a cold restart resumed signed in, with no browser round-trip", restartQuiet && restartResumed,
		"consent ports bound: %v; consent log marker: %v; connect:connected after restart: %v",
		orNoPorts(r.Restart.ConsentPortsBound), r.Restart.has(MarkerConsentOnRestart), restartResumed)

	// C1 — neither grant logged, echoed or written to a handoff.
	noLeaks := r.SignIn.Leaks == 0 && r.Restart.Leaks == 0
	add("C1", "neither grant logged, echoed to a console, or written out", noLeaks,
		"credential-shaped strings surviving redaction: sign-in=%d restart=%d", r.SignIn.Leaks, r.Restart.Leaks)

	// C2 — the second grant was not silently skipped. THE CLAUSE.
	//
	// Three independent witnesses, because each one alone has a way of
	// being true while grant 2 is missing:
	//
	//   keyring   the entry NAME exists. Cheapest, and the only one that
	//             survives the app being closed — but a stale entry from a
	//             previous sign-in would satisfy it, which is what P1's
	//             cleared start rules out.
	//   session   connect:connected arrived. This one cannot be produced by
	//             grant 1 at all: spclient 403s an Aria-id bearer
	//             (internal/auth/defaults.go, verified 2026-08-10), so no
	//             librespot session exists without grant 2.
	//   device    the ACTIVE Connect device is this install's. Without it,
	//             "a playing track" in the recording is satisfied by the
	//             user's phone, and grant 1 can start playback on a phone
	//             through the Web API perfectly well. This is the witness
	//             that closes the gap the contract names: "a successful API
	//             call is NOT sufficient evidence".
	keyringWitness := lrs == 1
	sessionWitness := r.SignIn.sawEvent("connect:connected")
	deviceWitness := r.DeviceName != "" && r.SignIn.ActiveDevice == r.DeviceName
	add("C2", "the second grant was NOT silently skipped behind a working first one",
		keyringWitness && sessionWitness && deviceWitness,
		"keyring entry %q=%d; connect:connected=%v; active device=%q (expected %q)",
		EntryLibrespot, lrs, sessionWitness, r.SignIn.ActiveDevice, r.DeviceName)

	// P2 — through to a playing track.
	playing := r.SignIn.sawEvent(EventSessionPlaying) || r.SignIn.sawEvent("player:playing")
	add("P2", "the run reached a PLAYING track on this install's own device", playing && deviceWitness,
		"playback event=%v; active device=%q (expected %q)", playing, r.SignIn.ActiveDevice, r.DeviceName)

	// P3 — the artifact exists and is named.
	add("P3", "a recording exists and is referenced by path", r.Recording != "",
		"recording=%q", r.Recording)

	return v
}

func describe(k *KeyringSnapshot) string {
	if k == nil {
		return "not captured"
	}
	if k.Total == 0 {
		return fmt.Sprintf("0 items under service %q", k.Service)
	}
	names := make([]string, 0, len(k.Entries))
	for n, c := range k.Entries {
		names = append(names, fmt.Sprintf("%s×%d", n, c))
	}
	sort.Strings(names)
	return fmt.Sprintf("%d items under service %q — %s", k.Total, k.Service, strings.Join(names, ", "))
}

func orNone(s []string) string {
	if len(s) == 0 {
		return "none"
	}
	return strings.Join(s, ", ")
}

func orNoPorts(p []int) string {
	if len(p) == 0 {
		return "none"
	}
	var b []string
	for _, n := range p {
		b = append(b, fmt.Sprint(n))
	}
	return strings.Join(b, ", ")
}
