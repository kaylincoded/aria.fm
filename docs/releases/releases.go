// Package releases embeds the authored per-tag release notes so the
// What's New modal can read them from a packaged binary. docs/ is never
// staged into release tarballs (scripts/package-electron.sh), so a runtime
// read would fail once shipped (aria.fm-7lx1). It lives under docs/ so the
// files stay where .gitlab-ci.yml and scripts/release-notes.sh expect them.
// Keep this package to the embed only.
package releases

import "embed"

// FS holds every docs/releases/*.md file, keyed by base name
// ("v0.6.4.md", "README.md").
//
//go:embed *.md
var FS embed.FS
