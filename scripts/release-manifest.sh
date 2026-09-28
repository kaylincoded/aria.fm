#!/usr/bin/env bash
# release-manifest.sh — describe a release's artifacts, derived from what the
# registry actually holds.
#
# The updater's asset selection has broken twice from the same root: it
# substring-matches a platform name against link names nobody enforces at
# publish time (aria.fm-bwq on linux, then aria.fm-dsvh on macOS). Both times
# the failure was silent, because "no asset matched" and "no newer release"
# were the same answer.
#
# A manifest replaces the guess with a declaration. The generator reads
# package_files, classifies each name through an explicit table, and refuses
# to emit anything if a published file matches no rule — so an unrecognised
# artifact stops the release on the maintainer's machine instead of being
# silently unreachable on a user's (aria.fm-9lbw).
#
# Usage:
#   scripts/release-manifest.sh <tag>            # print the manifest
#   scripts/release-manifest.sh <tag> --check    # classify only; exit 1 on a gap
#   scripts/release-manifest.sh --self-test      # the table, offline
#
# Exit codes are distinguishable on purpose, because the caller needs to tell
# "this release does not exist yet" from "this release contains something I
# cannot describe" — they call for completely different actions:
#   0  fine
#   1  a published file matches no classification rule
#   2  bad usage, or a missing tool
#   3  no such release in the registry
#
# Signing and publishing it is sign-release.sh's job; this only describes.

set -uo pipefail
cd "$(dirname "$0")/.."

if [ "${1:-}" = "--self-test" ]; then SELFTEST=1; else SELFTEST=0; fi
TAG="${1:?usage: release-manifest.sh <tag> [--check] | --self-test}"
MODE="${2:-emit}"
PROJ="cmdly%2Faria.fm"
API="https://gitlab.com/api/v4/projects/${PROJ}"
DOWNLOADS="https://gitlab.com/cmdly/aria.fm/-/releases/${TAG}/downloads"

for tool in curl jq; do
  command -v "$tool" >/dev/null || { echo "missing required tool: $tool" >&2; exit 2; }
done

# classify maps a published filename to "os arch kind applyable".
#
# applyable=false is a positive statement, not an omission: it says the
# updater knows about this artifact and cannot apply it, which is what lets
# the app report "a newer release exists but this install cannot update
# itself" rather than "you are up to date".
#
# The dmgs are false because replacing an Apple-unsigned .app in place
# reintroduces the Gatekeeper failure macos-support-plan.md documents; the
# tarballs are false because renaming one over a running binary is not an
# apply strategy. Both become true when their story changes, and the
# conformance test in internal/updater notices when that happens.
classify() {
  case "$1" in
    aria-fm-setup-*.exe)          echo "windows amd64 installer true" ;;
    # ORDER MATTERS. The arm64 AppImage also matches the generic AppImage
    # pattern below, so it has to be tested first — reversed, every arm64
    # install would be handed the x86_64 build and told it was correct. The
    # self-test below pins this; it is not a style preference.
    aria.fm-*-arm64.AppImage)     echo "linux arm64 appimage true" ;;
    aria.fm-*.AppImage)           echo "linux amd64 appimage true" ;;
    aria-fm-*-linux-x86_64.tar.gz)  echo "linux amd64 tarball false" ;;
    aria-fm-*-linux-aarch64.tar.gz) echo "linux arm64 tarball false" ;;
    # Debian naming, not this project's: name_version_arch.deb with an
    # underscore and a Debian arch token, because that is what apt and
    # dpkg-scanpackages expect to parse. electron-builder produces exactly
    # these two — amd64 for x64 and arm64 for arm64 — which was read out of
    # getArtifactArchName in builder-util rather than assumed.
    #
    # applyable=false: the in-app updater cannot replace a dpkg-managed
    # install without fighting the package manager, the same reason the
    # tarball is false. apt is the update channel for these.
    aria-fm_*_amd64.deb)          echo "linux amd64 deb false" ;;
    aria-fm_*_arm64.deb)          echo "linux arm64 deb false" ;;
    # The zip of the .app is what an in-place macOS update applies
    # (aria.fm-qcdr): a dmg is read-only and mounting one to copy out of it is
    # not an atomic replace, so the dmg stays applyable=false and is the
    # download-and-drag artifact. ORDER MATTERS here too — the zip patterns
    # must precede nothing else, but keep them beside the dmgs so the pair is
    # obvious to whoever edits this next.
    aria-fm-*-mac-arm64.zip)      echo "darwin arm64 zip true" ;;
    aria-fm-*-mac-universal.zip)  echo "darwin universal zip true" ;;
    aria-fm-*-mac-arm64.dmg)      echo "darwin arm64 dmg false" ;;
    aria-fm-*-mac-universal.dmg)  echo "darwin universal dmg false" ;;
    *) return 1 ;;
  esac
}

if [ "$SELFTEST" -eq 1 ]; then
  fail=0
  expect() { # name, want
    got="$(classify "$1" || echo "UNCLASSIFIED")"
    if [ "$got" = "$2" ]; then
      printf 'ok    %-42s %s\n' "$1" "$got"
    else
      printf 'FAIL  %-42s got %-32s want %s\n' "$1" "$got" "$2"; fail=1
    fi
  }
  # The names CI actually publishes (.gitlab-ci.yml).
  expect "aria-fm-setup-v9.9.9.exe"            "windows amd64 installer true"
  expect "aria.fm-9.9.9.AppImage"              "linux amd64 appimage true"
  # The ordering case: this also matches aria.fm-*.AppImage.
  expect "aria.fm-9.9.9-arm64.AppImage"        "linux arm64 appimage true"
  expect "aria-fm-v9.9.9-linux-x86_64.tar.gz"  "linux amd64 tarball false"
  expect "aria-fm-v9.9.9-linux-aarch64.tar.gz" "linux arm64 tarball false"
  # Underscores and a bare version, unlike every other artifact here.
  expect "aria-fm_9.9.9_amd64.deb"             "linux amd64 deb false"
  expect "aria-fm_9.9.9_arm64.deb"             "linux arm64 deb false"
  expect "aria-fm-v9.9.9-mac-arm64.dmg"        "darwin arm64 dmg false"
  expect "aria-fm-v9.9.9-mac-universal.dmg"    "darwin universal dmg false"
  expect "aria-fm-v9.9.9-mac-arm64.zip"        "darwin arm64 zip true"
  expect "aria-fm-v9.9.9-mac-universal.zip"    "darwin universal zip true"
  # Anything the table does not know must be refused, not guessed at.
  expect "aria.fm-9.9.9.flatpak"               "UNCLASSIFIED"
  expect "aria-fm-v9.9.9-freebsd-amd64.tar.gz" "UNCLASSIFIED"
  expect "README.md"                           "UNCLASSIFIED"
  echo
  [ "$fail" -eq 0 ] && echo "classification table ok" || echo "classification table BROKEN"
  exit "$fail"
fi

pkg_id=$(curl -fsSL "${API}/packages?package_type=generic&per_page=100" 2>/dev/null |
  jq -r --arg v "$TAG" '.[] | select(.version == $v) | .id' | head -1)
if [ -z "$pkg_id" ]; then
  echo "FAIL  nothing published under ${TAG} — cut the tag first." >&2
  exit 3
fi

mapfile -t files < <(curl -fsSL "${API}/packages/${pkg_id}/package_files?per_page=100" 2>/dev/null |
  jq -r '.[].file_name' | sort -u)
if [ "${#files[@]}" -eq 0 ]; then
  echo "FAIL  nothing published under ${TAG} — the package exists but is empty." >&2
  exit 3
fi

entries=()
unclassified=()
for f in "${files[@]}"; do
  # Signatures and the manifest describe other files; they are not artifacts.
  case "$f" in *.minisig|*-manifest.json) continue ;; esac

  if ! read -r os arch kind applyable < <(classify "$f"); then
    unclassified+=("$f")
    continue
  fi
  entries+=("$(jq -nc --arg name "$f" --arg os "$os" --arg arch "$arch" \
      --arg kind "$kind" --argjson applyable "$applyable" \
      --arg url "${DOWNLOADS}/${f}" --arg sig "${DOWNLOADS}/${f}.minisig" \
      '{name:$name, os:$os, arch:$arch, kind:$kind, applyable:$applyable, url:$url, sig:$sig}')")
done

if [ "${#unclassified[@]}" -gt 0 ]; then
  {
    echo "FAIL  ${#unclassified[@]} published file(s) match no classification rule:"
    printf '        %s\n' "${unclassified[@]}"
    echo
    echo "A file the manifest cannot describe is one the updater cannot reach."
    echo "Add a rule to classify() in scripts/release-manifest.sh — its os, arch,"
    echo "kind, and whether it is applyable."
  } >&2
  exit 1
fi

if [ "$MODE" = "--check" ]; then
  echo "ok: ${#entries[@]} artifact(s) classified for ${TAG}"
  for e in "${entries[@]}"; do
    printf '  %-42s %s/%s %s applyable=%s\n' \
      "$(jq -r .name <<<"$e")" "$(jq -r .os <<<"$e")" "$(jq -r .arch <<<"$e")" \
      "$(jq -r .kind <<<"$e")" "$(jq -r .applyable <<<"$e")"
  done
  exit 0
fi

printf '%s\n' "${entries[@]}" | jq -s --arg tag "$TAG" \
  --arg generated "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  '{schema: 1, tag: $tag, generated: $generated, artifacts: .}'
