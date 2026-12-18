// Package report builds an in-app bug report, scrubs what would identify the
// listener out of it, and sends it to report.aria.fm (aria.fm-gxdu, design
// in docs/bug-reports.md). Nothing here runs on the window's thread.
package report

import (
	"regexp"
	"sort"
	"strings"
)

// Scrubber takes out of free text what identifies the listener or their
// machine. The listener sees the scrubbed text before sending, so what they
// approve is exactly what goes.
type Scrubber struct {
	UserID     string // the account's user id
	Hostname   string
	DeviceName string // the Connect device name, which carries the hostname
	Home       string // the home directory
}

var (
	// key=value or "key":"value" for anything that names a secret. The key
	// must start a word ("hasCode=true" is not a code). The value ends at a
	// quote, &, whitespace or a closing bracket.
	secretField = regexp.MustCompile(`(?i)((?:^|[^A-Za-z0-9_])"?(?:access_token|refresh_token|id_token|client_token|client-token|token|auth_data|code|state|password|secret|client_secret|device_id|deviceid|device-id)"?\s*[:=]\s*"?)([^"&\s,}\]]+)`)
	bearer      = regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._~+/=-]+`)
	userURI     = regexp.MustCompile(`spotify:user:[^:\s"']+`)
	email       = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)
	ipv4        = regexp.MustCompile(`\b(?:(?:25[0-5]|2[0-4]\d|1?\d?\d)\.){3}(?:25[0-5]|2[0-4]\d|1?\d?\d)\b`)
	// IPv6 needs hex groups and either "::" or seven colons, so clock times
	// (22:55:07) and log areas never match.
	ipv6 = regexp.MustCompile(`(?i)\b(?:[0-9a-f]{1,4}:){7}[0-9a-f]{1,4}\b|(?i)\b(?:[0-9a-f]{1,4}:){1,6}:(?:[0-9a-f]{1,4}:){0,5}[0-9a-f]{1,4}\b`)
	mac  = regexp.MustCompile(`(?i)\b(?:[0-9a-f]{2}:){5}[0-9a-f]{2}\b`)
	// The player's device id is a SHA-1 of the device name, 40 hex digits,
	// the same in every report from one machine: an install id in all but
	// name (aria.fm-gxdu.5). A named device_id is caught above, whatever
	// its shape.
	hexID = regexp.MustCompile(`(?i)\b[0-9a-f]{40}\b`)
	// The Web API names the same device by a UUID, logged under a bare "id"
	// (R-3HGKY, aria.fm-gxdu.5). Any UUID goes: none in aria.log helps a
	// bug report, and one that names this install would follow it.
	uuid = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
)

// Scrub returns in with secrets and identifiers replaced by placeholders.
func (s Scrubber) Scrub(in string) string {
	out := in
	// The home directory first, so the path keeps its shape as ~/...
	if h := strings.TrimRight(s.Home, "/\\"); len(h) > 1 {
		out = strings.ReplaceAll(out, h, "~")
	}
	out = bearer.ReplaceAllString(out, "${1}<redacted>")
	out = secretField.ReplaceAllString(out, "${1}<redacted>")
	out = userURI.ReplaceAllString(out, "spotify:user:<user>")
	out = email.ReplaceAllString(out, "<email>")
	out = mac.ReplaceAllString(out, "<mac>")
	out = hexID.ReplaceAllString(out, "<device-id>")
	out = uuid.ReplaceAllString(out, "<device-id>")
	out = ipv6.ReplaceAllString(out, "<ip>")
	out = ipv4.ReplaceAllStringFunc(out, func(ip string) string {
		if strings.HasPrefix(ip, "127.") || ip == "0.0.0.0" {
			return ip // loopback says nothing about anyone
		}
		return "<ip>"
	})
	// Then the listener's own names, longest first so the device name goes
	// before the hostname inside it. Short values (under 3 characters) are
	// skipped: replacing "a" everywhere would wreck the log and hide nothing.
	type sub struct{ from, to string }
	var subs []sub
	add := func(v, to string) {
		if len(v) >= 3 {
			subs = append(subs, sub{v, to})
		}
	}
	add(s.DeviceName, "<device>")
	add(s.UserID, "<user>")
	add(s.Hostname, "<host>")
	if h := strings.TrimRight(s.Home, "/\\"); len(h) > 1 {
		// The bare account name in the home path, in case it appears alone.
		parts := strings.FieldsFunc(h, func(r rune) bool { return r == '/' || r == '\\' })
		if len(parts) > 0 {
			add(parts[len(parts)-1], "<user>")
		}
	}
	sort.SliceStable(subs, func(i, j int) bool { return len(subs[i].from) > len(subs[j].from) })
	for _, x := range subs {
		out = replaceWord(out, x.from, x.to)
	}
	return out
}

// replaceWord replaces v where it stands as a word: a hostname "nova" must
// go, but not the "nova" inside "casanova".
func replaceWord(s, v, to string) string {
	re := regexp.MustCompile(`(^|[^A-Za-z0-9_-])` + regexp.QuoteMeta(v) + `($|[^A-Za-z0-9_-])`)
	for {
		next := re.ReplaceAllString(s, "${1}"+to+"${2}")
		if next == s {
			return s
		}
		s = next
	}
}
