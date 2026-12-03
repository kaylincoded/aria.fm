package signinproof

import (
	"fmt"
	"sort"
	"strings"
)

// Log markers: the exact strings app/session.go writes on the sign-in path,
// so a rename on either side fails a test rather than a run
// (markers_test.go). They carry no "aria.fm: " prefix since the log has an
// area column (aria.fm-supe.2); grep -F still finds them in older logs,
// which had one. One SignIn runs both consents through the provider: the
// first (the Web API grant) is done when it opens the second, and it
// succeeds only once the second (the session grant) is in.
const (
	MarkerWebAPIGrant  = "SignIn: first consent done, opening the next"
	MarkerSessionGrant = "SignIn succeeded"
	// MarkerConsentOnRestart is librespotGrantToken (app/session.go) opening
	// a browser because the librespot grant is missing. On a cold restart
	// that is the "browser round-trip" contract C-2 forbids.
	MarkerConsentOnRestart = "startSession: no librespot grant yet — opening consent"
)

// Consent loopback ports, from the provider's auth/defaults.go. auth.SignIn binds
// the port before opening the browser, so a bind reliably signals that a
// consent round-trip started.
const (
	ConsentPortWebAPI    = 8888
	ConsentPortLibrespot = 5588
)

// Keyring entry names, from the provider's auth/{store,defaults}.go. Entry NAMES
// are the only keyring state this rig ever handles; no code path in this
// package or its binary reads a secret value.
const (
	KeyringService      = "aria.fm"
	EntryWebAPI         = "spotify"
	EntryLibrespot      = "spotify-librespot"
	EventSessionPlaying = "connect:playing"
)

// KeyringSnapshot is an inventory of one service's items, by entry name and
// COUNT. go-keyring's Get and Delete act on SearchItems()[0], so a duplicate
// item is picked up or deleted at random; only a count reveals it.
type KeyringSnapshot struct {
	Service string         `json:"service"`
	Entries map[string]int `json:"entries"`
	// Foreign lists entry names holding an item whose attribute set is not
	// exactly {service, username}. Informational only: libsecret adds
	// xdg:schema whoever writes, so attributes cannot identify the writer
	// (see D2 in Decide).
	Foreign []string `json:"foreign"`
	Total   int      `json:"total"`
}

func (k *KeyringSnapshot) count(name string) int {
	if k == nil {
		return 0
	}
	return k.Entries[name]
}

// otherEntries names items under the service that are neither grant, such as
// a stats.fm token. Reported, never failed on.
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
	// Events are the event names the app emitted, in arrival order, as its
	// capture on EventsEnv recorded them. connect:connected cannot come from
	// the Web API grant: spclient refuses the app's own client-id bearer
	// (the provider's auth/defaults.go).
	Events []string `json:"events"`
	// ConsentPortsBound lists loopback ports seen bound during the phase.
	ConsentPortsBound []int `json:"consent_ports_bound"`
	// ActiveDevice is the Spotify Connect device name reported as active.
	// It must be THIS install's device (app.connectDeviceName); grant 1
	// alone can start playback on some other client.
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

// Pass is true only when every clause passes: per the contract, "a partial
// sign-in is a failure, not a degraded success".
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
// C2 is the key clause: grant 1 alone looks like a successful sign-in
// (App.IsSignedIn consults only the Web API grant), so C2 requires three
// independent witnesses.
func Decide(r Run) Verdict {
	v := Verdict{}
	add := func(id, text string, pass bool, format string, args ...any) {
		v.Clauses = append(v.Clauses, Clause{id, text, pass, fmt.Sprintf(format, args...)})
	}

	// P1 — the run started from a cleared keyring.
	//
	// "Cleared" is zero ITEMS under the service. "Signed out" and
	// ErrNotFound both go through SearchItems()[0] and can miss a shadow
	// item.
	clearedOK := r.AfterClear != nil && r.AfterClear.Total == 0
	add("P1", "the run began from a CLEARED keyring", clearedOK,
		"after the clear: %s (before: %s)", describe(r.AfterClear), describe(r.BeforeClear))

	// D1 — both grants obtained.
	bothMarkers := r.SignIn.has(MarkerWebAPIGrant) && r.SignIn.has(MarkerSessionGrant)
	add("D1", "sign-in obtained BOTH grants — Web API and librespot session", bothMarkers,
		"web-api marker=%v librespot marker=%v", r.SignIn.has(MarkerWebAPIGrant), r.SignIn.has(MarkerSessionGrant))

	// D2 — each grant in its own entry, exactly once, unshadowed.
	//
	// Judged on counts, not attributes: libsecret adds xdg:schema whoever
	// writes, so no attribute identifies the writer. A count above one is a
	// shadowed entry, which go-keyring may read back or fail to delete.
	web, lrs := r.AfterSignIn.count(EntryWebAPI), r.AfterSignIn.count(EntryLibrespot)
	ownEntries := web == 1 && lrs == 1
	add("D2", "each grant written to its OWN keyring entry", ownEntries,
		"%q=%d %q=%d (want 1 each; >1 means a shadowed entry) other entries: %v",
		EntryWebAPI, web, EntryLibrespot, lrs, orNone(r.AfterSignIn.otherEntries()))

	// D3 — cold restart resumes signed in with NO browser round-trip.
	//
	// Two signals, either one a failure: a consent port bind, and the log
	// marker for the path that opens one. A consent dismissed instantly
	// still binds the port.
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
	// Three witnesses, each of which alone could pass with grant 2 missing:
	//
	//   keyring   the entry exists; a stale one is ruled out by P1.
	//   session   connect:connected arrived; spclient 403s the app's own
	//             client-id bearer, so this needs grant 2
	//             (the provider's auth/defaults.go).
	//   device    the ACTIVE Connect device is this install's, not a phone
	//             grant 1 started through the Web API.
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
