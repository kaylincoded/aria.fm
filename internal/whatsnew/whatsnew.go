// Package whatsnew extracts the user-facing "What's New" bullets
// authored as YAML front-matter in docs/releases/<tag>.md (see
// docs/releases/README.md) and serves them to the frontend. The notes
// are embedded at build time via docs/releases — never read from disk —
// so packaged builds behave exactly like dev (aria.fm-7lx1).
//
// A version with no authored notes (missing file, no front-matter,
// malformed YAML, empty bullet list — including the 0.0.0-dev dev
// build) yields nil, and callers no-op silently rather than erroring.
package whatsnew

import (
	"strings"

	"gopkg.in/yaml.v3"

	"aria.fm/docs/releases"
)

// changelogBase is the public release page a modal's "full changelog"
// link points at. Matches the project URL scripts/release-notes.sh and
// internal/updater already hardcode.
const changelogBase = "https://gitlab.com/cmdly/aria.fm/-/releases/"

// Notes is the user-facing announcement for one version. Bullets are
// emoji-led, written for real users (no internal component names), 3-5
// entries by convention.
type Notes struct {
	Version      string   `json:"version"`
	Bullets      []string `json:"bullets"`
	ChangelogURL string   `json:"changelog_url"`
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

// parse extracts the front-matter bullet list from a release-notes
// document. The front-matter block is a YAML map with a single
// `whatsnew` list, delimited by --- fences at the very top of the file;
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
	return &Notes{
		Version:      version,
		Bullets:      bullets,
		ChangelogURL: changelogBase + version,
	}
}
