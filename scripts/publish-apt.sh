#!/usr/bin/env bash
# publish-apt.sh — build the static apt repository served at https://aria.fm/apt
# from a PUBLISHED release's .deb artifacts.
#
# Like bump-aur.sh and publish-copr.sh, this runs LOCALLY after the tag
# pipeline, never in CI, for the same reason: the signing key stays off the
# runners. What it emits is a few kilobytes of metadata to commit into
# cmdly/aria.fm-site; the .deb bytes themselves are never copied anywhere.
#
# WHY NO POOL. A real apt repo keeps the packages under pool/ beside the
# metadata. Hosting ~200 MB of Electron per release on Pages — whose job
# artifacts are pinned to expire_in: never so the legal pages cannot go dark —
# would grow without bound. Instead the site redirects
#   /apt/pool/main/a/aria-fm/*  ->  the release downloads, 302
# and GitLab serves the bytes it already stores. apt follows redirects, so it
# never knows the difference. The redirect is a splat and needs no per-release
# edit, because /-/releases/permalink/latest/downloads/ resolves the VERSIONED
# filename too (checked: aria-fm_0.8.0_amd64.deb answers 200 through it), and
# the Packages file this script writes always names the current version.
#
# Usage:
#   scripts/publish-apt.sh <version> [--out DIR] [--gpg-key KEYID]
#
#   <version>     bare or v-prefixed, e.g. 0.8.0 or v0.8.0
#   --out DIR     where to write the tree (default: dist/apt)
#   --gpg-key ID  sign Release into InRelease + Release.gpg. Without it the
#                 tree is written unsigned and apt will refuse it — useful for
#                 inspecting the metadata, useless for publishing.
set -euo pipefail
cd "$(dirname "$0")/.."

VER_IN="${1:?usage: publish-apt.sh <version> [--out DIR] [--gpg-key KEYID]}"; shift
VER="${VER_IN#v}"; TAG="v${VER}"
OUT="dist/apt"; GPGKEY=""
while [ $# -gt 0 ]; do
  case "$1" in
    --out) OUT="${2:?--out needs a directory}"; shift 2 ;;
    --gpg-key) GPGKEY="${2:?--gpg-key needs a key id}"; shift 2 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done

for tool in curl minisign python3 gzip ar tar; do
  command -v "$tool" >/dev/null || { echo "missing required tool: $tool" >&2; exit 2; }
done

DOWNLOADS="https://gitlab.com/cmdly/aria.fm/-/releases/${TAG}/downloads"
PUBKEY="aria-fm-release.pub"
[ -f "$PUBKEY" ] || { echo "missing trust anchor ${PUBKEY}" >&2; exit 2; }

tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT

echo "==> fetching and verifying the published debs for ${TAG}"
ARCHES=(amd64 arm64)
for arch in "${ARCHES[@]}"; do
  f="aria-fm_${VER}_${arch}.deb"
  curl -fsSL -o "${tmp}/${f}"          "${DOWNLOADS}/${f}"        || { echo "no published ${f}" >&2; exit 1; }
  curl -fsSL -o "${tmp}/${f}.minisig"  "${DOWNLOADS}/${f}.minisig" || { echo "no signature for ${f} — sign the release first" >&2; exit 1; }
  # Verified against the project's own trust anchor before anything is written.
  # A repo built from an artifact nobody vouched for is worse than no repo.
  minisign -Vm "${tmp}/${f}" -x "${tmp}/${f}.minisig" -p "$PUBKEY" >/dev/null \
    || { echo "SIGNATURE FAILED for ${f}" >&2; exit 1; }
  echo "    ${f}  verified"
done

echo "==> building ${OUT}"
rm -rf "$OUT"
for arch in "${ARCHES[@]}"; do mkdir -p "${OUT}/dists/stable/main/binary-${arch}"; done

# The control member is .xz from fpm today; .gz is still legal, so handle both.
extract_control() {
  local deb="$1"
  if ar t "$deb" | grep -q '^control\.tar\.xz$'; then ar p "$deb" control.tar.xz | tar -xJ --to-stdout ./control
  elif ar t "$deb" | grep -q '^control\.tar\.gz$'; then ar p "$deb" control.tar.gz | tar -xz --to-stdout ./control
  else echo "unrecognised control member in ${deb}" >&2; return 1; fi
}

for arch in "${ARCHES[@]}"; do
  f="aria-fm_${VER}_${arch}.deb"
  extract_control "${tmp}/${f}" > "${tmp}/control-${arch}"
  python3 - "${tmp}/control-${arch}" "${tmp}/${f}" "pool/main/a/aria-fm/${f}" \
    > "${OUT}/dists/stable/main/binary-${arch}/Packages" <<'PY'
import hashlib, os, sys
control, deb, filename = sys.argv[1], sys.argv[2], sys.argv[3]
body = open(control, encoding="utf-8").read().rstrip("\n")
data = open(deb, "rb").read()
# Filename/Size/hashes are what turn a control file into a Packages stanza:
# they are how apt finds the .deb and how it knows it got the right bytes.
print(body)
print(f"Filename: {filename}")
print(f"Size: {len(data)}")
print(f"MD5sum: {hashlib.md5(data).hexdigest()}")
print(f"SHA1: {hashlib.sha1(data).hexdigest()}")
print(f"SHA256: {hashlib.sha256(data).hexdigest()}")
print()
PY
  # -n so the gzip carries no mtime: byte-identical output for identical input,
  # which keeps a regenerated tree from showing a spurious diff.
  gzip -9 -n -c "${OUT}/dists/stable/main/binary-${arch}/Packages" \
    > "${OUT}/dists/stable/main/binary-${arch}/Packages.gz"
  echo "    binary-${arch}/Packages"
done

python3 - "${OUT}/dists/stable" "${ARCHES[*]}" > "${OUT}/dists/stable/Release" <<'PY'
import hashlib, os, sys, email.utils
root, arches = sys.argv[1], sys.argv[2].split()
files = []
for arch in arches:
    for name in (f"main/binary-{arch}/Packages", f"main/binary-{arch}/Packages.gz"):
        p = os.path.join(root, name)
        files.append((name, open(p, "rb").read()))
print("Origin: aria.fm")
print("Label: aria.fm")
print("Suite: stable")
print("Codename: stable")
print(f"Architectures: {' '.join(arches)}")
print("Components: main")
# RFC 2822 in UTC. apt rejects a Release whose Date it cannot parse.
print(f"Date: {email.utils.formatdate(usegmt=True)}")
print("Description: aria.fm - native Spotify desktop client")
# Every index apt might fetch has to be listed under every hash it might check,
# or it refuses the repo as inconsistent.
for label, fn in (("MD5Sum", hashlib.md5), ("SHA1", hashlib.sha1), ("SHA256", hashlib.sha256)):
    print(f"{label}:")
    for name, blob in files:
        print(f" {fn(blob).hexdigest()} {len(blob)} {name}")
PY
echo "    dists/stable/Release"

if [ -n "$GPGKEY" ]; then
  echo "==> signing Release with ${GPGKEY}"
  gpg --batch --yes --default-key "$GPGKEY" --clearsign \
      -o "${OUT}/dists/stable/InRelease" "${OUT}/dists/stable/Release"
  gpg --batch --yes --default-key "$GPGKEY" -abs \
      -o "${OUT}/dists/stable/Release.gpg" "${OUT}/dists/stable/Release"
  gpg --batch --yes --export --armor "$GPGKEY" > "${OUT}/key.asc"
  # A deb822 .sources with the key inline, which is what the site tells people
  # to fetch. It collapses setup from three commands to two — no
  # /etc/apt/keyrings step, no gpg --dearmor — and was checked to work on
  # bookworm, trixie, Ubuntu 22.04 and 24.04. The classic two-file recipe is
  # still in the README for anything older than apt 2.4.
  python3 - "${OUT}/key.asc" > "${OUT}/aria-fm.sources" <<'INNER'
import sys
key = open(sys.argv[1], encoding="utf-8").read().rstrip("\n").split("\n")
# deb822 continuation: every line of the armoured key gets one leading space,
# and a blank line becomes " ." or the stanza is read as having ended there.
body = "\n".join(" " + (l if l.strip() else ".") for l in key)
print("Types: deb")
print("URIs: https://aria.fm/apt")
print("Suites: stable")
print("Components: main")
print("Signed-By:")
print(body)
INNER
  echo "    InRelease, Release.gpg, key.asc, aria-fm.sources"
else
  echo "!!  NO --gpg-key GIVEN. The tree is unsigned and apt will refuse it."
  echo "!!  Inspect it, then re-run with --gpg-key to publish."
fi

echo
echo "==> done: ${OUT}"
echo "    Copy dists/ (and key.asc) into cmdly/aria.fm-site under apt/, commit, and"
echo "    let Pages deploy. The pool/ path is served by the _redirects rule there."
