// Package releases embeds the authored per-tag release notes so the
// What's New modal can read them from a packaged binary. docs/ is never
// staged into release tarballs (scripts/package-electron.sh), so a
// runtime read would pass in dev and fail once shipped — go:embed makes
// the notes a compile-time dependency instead (aria.fm-7lx1).
//
// Unusual to have Go under docs/, but it needs no staging step and the
// files stay where .gitlab-ci.yml and scripts/release-notes.sh expect
// them. Keep this package minimal: embed only, no logic.
package releases

import "embed"

// FS holds every docs/releases/*.md file, keyed by base name
// ("v0.6.4.md", "README.md").
//
//go:embed *.md
var FS embed.FS
