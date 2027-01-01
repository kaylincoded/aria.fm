# Release notes

One file per tag, named exactly like the tag (`v0.6.4.md`). The release CI
job feeds it through `scripts/release-notes.sh` into the GitLab release
description. Write it **before cutting the tag**; if the file is missing,
CI falls back to the tag's README changelog entry as a single bullet.

Notes written ahead of a tag sit under the name the tag is expected to get,
and that name is a working title until the tag exists: everything that reads
these files looks for the exact tag, so a draft left under another number is
silently not used. Rename it when the tag is decided. To keep that a rename
and nothing more, a draft never states its own version (an asset is "the
AppImage on this page", not its file name).

Don't add a version heading (the release page title already carries it) or
a compare link (the script appends `**Full changelog:** prev...tag` itself).

Format — grouped sections, only the ones the release actually has, in this
order and vocabulary:

```markdown
### ✨ Features
### ⚡ Performance
### 🔒 Security
### 🖥 Platform
### 🐛 Fixes
### 💅 Polish
### 📦 Packaging
```

Each bullet leads with a **bold phrase**, then the detail in plain prose
with identifiers in `code` spans. Release-wide caveats (re-cut tags,
unsigned builds) go in a `>` blockquote at the end. `v0.6.4.md` is the
reference example; the README changelog entry stays the compact history —
write both.

## What's New front-matter

Optionally, start the file with a YAML front-matter block holding 3-5
user-facing bullets for the in-app What's New modal (aria.fm-7lx1):

```markdown
---
date: 2026-07-19
whatsnew:
  - "📻 Start a radio station from any track, album, artist, or playlist"
  - "🍏 Media keys and the Now Playing widget now work on macOS"
---
```

Each bullet leads with an emoji and describes what the user can now do or
what got better — no commit subjects, no internal component names. Someone
who doesn't know what spclient or a cdylib is should finish it knowing what
changed for them. Split a bullet at its first em-dash to give the modal a
claim/sub rhythm: the part before the dash renders as the row's larger,
lighter headline (next to the emoji) and the part after as the supporting
detail beneath it. The description is
shown starting with a capital whether or not it is written with one.

`date` is the day the release is tagged, shown beside its version in the
list of earlier releases (the modal's "Earlier releases" and Preferences ▸
What's new, aria.fm-obkg). That list shows each release's headlines without
their descriptions until one is clicked, so a headline has to say what
changed by itself: "Songs start faster", not "Improvements". A draft takes
the day it is expected, set right as the tag is cut.

The modal embeds these at build time via the
`docs/releases` Go package (`releases.go`) and no-ops silently for tags
without a block; `release-notes.sh` strips the block before publishing, so
it never appears on the GitLab release page.
