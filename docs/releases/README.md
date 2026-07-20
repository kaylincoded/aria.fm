# Release notes

One file per tag, named exactly like the tag (`v0.6.4.md`). The release CI
job feeds it through `scripts/release-notes.sh` into the GitLab release
description. Write it **before cutting the tag**; if the file is missing,
CI falls back to the tag's README changelog entry as a single bullet.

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
