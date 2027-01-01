// Package whatsnew extracts the user-facing "What's New" bullets
// authored as YAML front-matter in docs/releases/<tag>.md (see
// docs/releases/README.md) and serves them to the UI. The notes
// are embedded at build time via docs/releases — never read from disk —
// so packaged builds behave exactly like dev (aria.fm-7lx1).
//
// A version with no authored notes (missing file, no front-matter,
// malformed YAML, empty bullet list — including the 0.0.0-dev dev
// build) yields nil, and callers no-op silently rather than erroring.
package whatsnew

import (
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"aria.fm/docs/releases"
	"aria.fm/internal/updater"
)

// changelogBase is the public release page a modal's "full changelog"
// link points at. Matches the project URL scripts/release-notes.sh and
// internal/updater already hardcode.
const changelogBase = "https://gitlab.com/cmdly/aria.fm/-/releases/"

// Notes is the user-facing announcement for one version. Bullets are
// emoji-led, written for real users (no internal component names), 3-5
// entries by convention.
type Notes struct {
	Version string `json:"version"`
	// Date is the day the release was tagged, zero if its notes don't say.
	Date         time.Time `json:"date"`
	Bullets      []string  `json:"bullets"`
	ChangelogURL string    `json:"changelog_url"`
}

// released is a version that came from a tag, a release candidate's
// included. A dev build's 0.0.0-dev is not.
var released = regexp.MustCompile(`^v\d+\.\d+\.\d+`)

// all is every authored release's notes, newest first. They are embedded, so
// they are read once.
var all = sync.OnceValue(func() []*Notes {
	entries, err := releases.FS.ReadDir(".")
	if err != nil {
		return nil
	}
	var out []*Notes
	for _, e := range entries {
		version, ok := strings.CutSuffix(e.Name(), ".md")
		if !ok || !released.MatchString(version) {
			continue
		}
		if n := For(version); n != nil {
			out = append(out, n)
		}
	}
	slices.SortFunc(out, func(a, b *Notes) int { return updater.CompareVersions(b.Version, a.Version) })
	return out
})

// History is the notes of every release up to running, newest first. Notes
// written ahead of their tag are left out; a dev build, which is no version
// at all, gets everything.
func History(running string) []*Notes {
	if !released.MatchString(running) {
		return slices.Clone(all())
	}
	var out []*Notes
	for _, n := range all() {
		if updater.CompareVersions(n.Version, running) <= 0 {
			out = append(out, n)
		}
	}
	return out
}

// PendingSince is what someone who last saw seen has not been shown now that
// running is installed, newest first (aria.fm-obkg). An update that passes
// over releases shows theirs too. Without a version in seen there is no
// telling what was missed, and running's own are shown.
func PendingSince(seen, running string) []*Notes {
	if !released.MatchString(running) {
		return nil
	}
	if !released.MatchString(seen) {
		if n := For(running); n != nil {
			return []*Notes{n}
		}
		return nil
	}
	var out []*Notes
	for _, n := range History(running) {
		if updater.CompareVersions(n.Version, seen) > 0 {
			out = append(out, n)
		}
	}
	return out
}

// For returns the authored notes for version ("v0.6.4"), or nil when
// none exist. Never errors: the modal stays silent for versions without
// notes rather than surfacing an empty or broken announcement.
func For(version string) *Notes {
	if !strings.HasPrefix(version, "v") {
		return nil
	}
	data, err := releases.FS.ReadFile(version + ".md")
	if err != nil {
		return nil
	}
	return parse(version, data)
}

// parse extracts the front-matter bullet list and date from a release-notes
// document. The front-matter block is a YAML map with a `whatsnew` list and
// the release's `date`, delimited by --- fences at the very top of the file;
// everything after the closing fence is the technical changelog and is
// ignored here.
func parse(version string, data []byte) *Notes {
	s := string(data)
	if !strings.HasPrefix(s, "---\n") {
		return nil
	}
	rest := s[len("---\n"):]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return nil
	}
	fm := rest[:end]

	var doc struct {
		Date     string   `yaml:"date"`
		WhatsNew []string `yaml:"whatsnew"`
	}
	if err := yaml.Unmarshal([]byte(fm), &doc); err != nil {
		return nil
	}
	var bullets []string
	for _, b := range doc.WhatsNew {
		if b = strings.TrimSpace(b); b != "" {
			bullets = append(bullets, b)
		}
	}
	if len(bullets) == 0 {
		return nil
	}
	// A date that doesn't parse costs the date, not the notes; the
	// authoring tests hold every release to one.
	date, _ := time.Parse(time.DateOnly, doc.Date)
	return &Notes{
		Version:      version,
		Date:         date,
		Bullets:      bullets,
		ChangelogURL: changelogBase + version,
	}
}
