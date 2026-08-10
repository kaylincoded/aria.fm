#!/bin/sh
# release-notes.sh <tag> — emit the GitLab release description for <tag> on
# stdout. Runs inside the minimal release-cli image: POSIX sh, busybox wget,
# no curl/jq.
#
# Sources, in order:
#   1. docs/releases/<tag>.md — authored, sectioned notes (the normal path;
#      write this file before cutting the tag — see docs/releases/README.md)
#   2. the README changelog entry ("- **X.Y.Z** — ...") as a fallback
#   3. a plain "Automated release" line, so a release never fails on notes
#
# A "Full changelog" compare link against the previous release is appended
# when it can be resolved: at tag time /releases/permalink/latest is the
# release *before* this one (this script runs before release-cli create).
# On a job retry after the release exists, latest == this tag and the link
# is skipped rather than comparing the release to itself.
set -eu

TAG="$1"
VER="${TAG#v}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

if [ -f "${ROOT}/docs/releases/${TAG}.md" ]; then
  # Strip the YAML front-matter if present: the `whatsnew` bullet list
  # is authored for the in-app modal (aria.fm-7lx1) and doesn't belong
  # in the GitLab release body.
  awk 'NR==1 && $0=="---" {infm=1; next} infm && $0=="---" {infm=0; next} !infm' \
    "${ROOT}/docs/releases/${TAG}.md"
elif ENTRY="$(grep -m1 "^- \*\*${VER}\*\* — " "${ROOT}/README.md")"; then
  printf "### What's changed\n\n"
  printf '%s\n' "$ENTRY" | sed "s/^- \*\*${VER}\*\* — /- /"
else
  printf 'Automated release %s.\n' "$TAG"
fi

API="${CI_API_V4_URL:-https://gitlab.com/api/v4}/projects/${CI_PROJECT_ID:-cmdly%2Faria.fm}/releases/permalink/latest"
PROJECT_URL="${CI_PROJECT_URL:-https://gitlab.com/cmdly/aria.fm}"
JSON="$(wget -qO- "$API" 2>/dev/null || curl -sfL "$API" 2>/dev/null || true)"
PREV="$(printf '%s' "$JSON" | grep -o '"tag_name":"[^"]*"' | head -1 | cut -d'"' -f4 || true)"
if [ -n "$PREV" ] && [ "$PREV" != "$TAG" ]; then
  printf '\n---\n\n**Full changelog:** [%s...%s](%s/-/compare/%s...%s)\n' \
    "$PREV" "$TAG" "$PROJECT_URL" "$PREV" "$TAG"
fi
