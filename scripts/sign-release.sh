#!/usr/bin/env bash
# Signs a release's published artifacts with the offline minisign key and
# publishes the signatures beside them (aria.fm-rvu, aria.fm-bwq, aria.fm-95wk).
# Runs LOCALLY after the tag pipeline uploads — CI never holds the secret key,
# so a pipeline compromise cannot mint a signature the updater accepts.
#
# WHAT CHANGED, AND WHY IT MATTERS
#
# This used to carry a three-entry array commented "the exact names CI
# uploads". It drifted: at v0.7.3 the registry held seven artifacts and this
# signed three, leaving both dmgs and both linux tarballs unsigned. Worse, the
# old verification pass at the end iterated the SAME array, so it verified
# exactly what it had just signed and was structurally incapable of noticing
# the four it skipped. Contract C-5 names that failure mode directly: the asset
# list must be derived from what was actually uploaded, not from a
# hand-maintained array.
#
# So the list is read from the registry, every time, and never typed here.
#
# ORDER IS DELIBERATE. Classification runs first, before any signing: a
# release carrying a file no rule describes stops here, rather than being
# signed halfway and abandoned mid-way through a passphrase-prompt sequence.
#
# Usage:
#   scripts/sign-release.sh vX.Y.Z [seckey-path]
#   scripts/sign-release.sh vX.Y.Z --dry-run       # plan only; no key needed
#   scripts/sign-release.sh vX.Y.Z --force-resign  # re-sign what is already signed
#
# One-time setup:
#   pacman -S minisign
#   minisign -G -p aria-fm-release.pub -s ~/.config/aria.fm/aria-fm-release.key
#   # paste the key line (2nd line) of aria-fm-release.pub into
#   # internal/updater/verify.go updatePublicKey, commit, and back the secret
#   # key up somewhere offline.

set -uo pipefail
cd "$(dirname "$0")/.."

TAG="${1:?usage: sign-release.sh vX.Y.Z [seckey-path|--dry-run]}"
ARG2="${2:-}"
DRY=0
# NOT ~/.config/aria.fm — that is the Electron app's own userData directory on
# Linux (Cookies, Cache, Preferences, the sidecar log), so the release key used
# to sit inside a tree the app itself writes to and that clearing app data or
# reinstalling could plausibly take with it. Its own directory, which nothing
# but signing touches.
SECKEY="$HOME/.config/aria-fm-signing/aria-fm-release.key"
RESIGN=0
case "$ARG2" in
  --dry-run) DRY=1 ;;
  --force-resign) RESIGN=1 ;;
  "")        ;;
  *)         SECKEY="$ARG2" ;;
esac

PROJ="cmdly%2Faria.fm"
API="https://gitlab.com/api/v4/projects/${PROJ}"
PKG="${API}/packages/generic/aria-fm/${TAG}"
DOWNLOADS="https://gitlab.com/cmdly/aria.fm/-/releases/${TAG}/downloads"
MANIFEST="aria-fm-${TAG}-manifest.json"

for tool in curl jq minisign glab; do
  command -v "$tool" >/dev/null || { echo "missing required tool: $tool" >&2; exit 2; }
done
if [ "$DRY" -eq 0 ] && [ ! -f "$SECKEY" ]; then
  echo "secret key not found at ${SECKEY}" >&2
  # The key used to live in the app's userData directory. Say so rather than
  # just failing: on a machine that has not been migrated this is the whole
  # reason, and silently falling back would keep the key in the one place it
  # should not be.
  OLD="$HOME/.config/aria.fm/aria-fm-release.key"
  if [ -f "$OLD" ]; then
    echo "" >&2
    echo "It is still at the OLD path, inside the Electron app's profile:" >&2
    echo "  ${OLD}" >&2
    echo "Move it out — that directory is app data and is not a safe home for a" >&2
    echo "signing key:" >&2
    echo "  mkdir -p ~/.config/aria-fm-signing && chmod 700 ~/.config/aria-fm-signing" >&2
    echo "  mv ${OLD} ${SECKEY}" >&2
  fi
  exit 2
fi

# glab runs with GITLAB_TOKEN unset so it uses its stored cmdly OAuth login
# rather than a work-identity env token, which is 403 on this registry.
gl() { env -u GITLAB_TOKEN glab "$@"; }

say() { printf '%s\n' "$*"; }
plan() { [ "$DRY" -eq 1 ] && printf 'would: %s\n' "$*" || return 0; }

# ---- 1. classification gate, before anything is signed -------------------
say "==> classifying ${TAG}'s published artifacts"
scripts/release-manifest.sh "$TAG" --check
case "$?" in
  0) ;;
  3)
    # release-manifest.sh already said it, and said it with the detail. One
    # fact, one line — restating it here is how the same failure ended up
    # reported three times, in two different voices, one of which named the
    # wrong cause.
    exit 3
    ;;
  1)
    # release-manifest.sh named the files and said what to do about them.
    # This adds the one fact it does not know: that nothing was signed.
    echo >&2
    echo "Nothing was signed." >&2
    exit 1
    ;;
  *)
    echo >&2
    echo "Could not classify ${TAG}'s artifacts (missing tool, or bad usage)." >&2
    exit 2
    ;;
esac

# ---- 2. what the registry actually holds ---------------------------------
pkg_id=$(curl -fsSL "${API}/packages?package_type=generic&per_page=100" 2>/dev/null |
  jq -r --arg v "$TAG" '.[] | select(.version == $v) | .id' | head -1)
[ -n "$pkg_id" ] || { echo "no generic package found for ${TAG}" >&2; exit 1; }

mapfile -t artifacts < <(curl -fsSL "${API}/packages/${pkg_id}/package_files?per_page=100" 2>/dev/null |
  jq -r '.[].file_name' | grep -v '\.minisig$' | grep -v -- '-manifest\.json$' | sort -u)
[ "${#artifacts[@]}" -gt 0 ] || { echo "registry listed no artifacts for ${TAG}" >&2; exit 1; }
say "==> ${#artifacts[@]} artifact(s) to check"

tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT

# The key the shipped binary embeds, read from source rather than retyped:
# a signature checked against a different key proves nothing about what users
# can install.
pubkey="$(sed -n 's/^\(const\|var\) updatePublicKey = "\([^"]*\)".*/\2/p' internal/updater/verify.go)"
[ -n "$pubkey" ] || { echo "could not read updatePublicKey from internal/updater/verify.go" >&2; exit 2; }

# Signatures already published, for the skip check above.
mapfile -t SIGS < <(curl -fsSL "${API}/packages/${pkg_id}/package_files?per_page=100" 2>/dev/null |
  jq -r '.[].file_name' | grep '\.minisig$' | sort -u)

# publish_link creates a release asset link, skipping one that already exists
# so a re-run after a partial failure is safe.
publish_link() { # name, url, filepath
  if gl api "projects/${PROJ}/releases/${TAG}/assets/links" 2>/dev/null |
     jq -e --arg n "$1" 'any(.[]; .name == $n)' >/dev/null; then
    say "    link ${1} already exists, skipping"
    return 0
  fi
  if ! gl api --method POST "projects/${PROJ}/releases/${TAG}/assets/links" \
       -f "name=$1" -f "url=$2" -f "filepath=$3" -f "link_type=other" >/dev/null; then
    # Previously this printed glab's raw map[] and carried on, so four failed
    # alias links looked like noise in the middle of a successful run.
    echo "FAIL  could not link ${1} -> ${2}" >&2
    return 1
  fi
}

# already_signed reports whether a published, verifying signature exists for
# an artifact, so a re-run does not ask for the passphrase again.
#
# This matters because re-running is the normal flow, not an exception: the
# mac dmgs are built by hand after the tag pipeline, so every release is
# signed in two passes. Without this the second pass re-downloaded ~1 GiB and
# asked for the passphrase seven times to sign two new files.
already_signed() { # filename
  local a="$1"
  printf '%s\n' "${SIGS[@]}" | grep -qxF "${a}.minisig" || return 1
  curl -fsSL -o "${tmp}/chk-${a}.minisig" "${PKG}/${a}.minisig" 2>/dev/null || return 1
  curl -fsSL -o "${tmp}/chk-${a}" "${PKG}/${a}" 2>/dev/null || return 1
  local ok=1
  minisign -V -P "$pubkey" -m "${tmp}/chk-${a}" -x "${tmp}/chk-${a}.minisig" >/dev/null 2>&1 && ok=0
  rm -f "${tmp}/chk-${a}" "${tmp}/chk-${a}.minisig"
  return "$ok"
}

sign_and_publish() { # filename
  local a="$1"
  if [ "$RESIGN" -eq 0 ] && already_signed "$a"; then
    say "==> ${a} already signed and verifying, skipping"
    return 0
  fi
  say "==> signing ${a} (passphrase prompt follows)"
  if [ "$DRY" -eq 1 ]; then
    plan "download ${PKG}/${a}, minisign -S, upload ${a}.minisig, link it"
    return 0
  fi
  # Sign the exact bytes that were published, never a local rebuild.
  curl -fsSL -o "${tmp}/${a}" "${PKG}/${a}" || { echo "download failed: ${a}" >&2; return 1; }
  minisign -S -s "$SECKEY" -m "${tmp}/${a}" -t "aria.fm ${TAG}" || return 1
  gl api --method PUT --input "${tmp}/${a}.minisig" \
    "projects/${PROJ}/packages/generic/aria-fm/${TAG}/${a}.minisig" >/dev/null || return 1
  publish_link "${a}.minisig" "${PKG}/${a}.minisig" "/${a}.minisig"
  say "    published ${a}.minisig"
}

for a in "${artifacts[@]}"; do
  sign_and_publish "$a" || { echo "FAILED on ${a}" >&2; exit 1; }
done

# ---- 3. alias links need signatures too ----------------------------------
# The API returns alias links BEFORE the versioned ones, and any name-based
# asset selection returns the first match — so an alias is what a widened
# matcher would pick, and its .minisig has to resolve. The same signature
# bytes work: minisign's trusted comment carries the tag and no filename, so
# a signature is over content, not over a name (verified against v0.7.3).
say "==> linking signatures for the version-less alias paths"
alias_failed=0
while read -r alias_target alias_path; do
  [ -n "$alias_target" ] || continue
  case " ${artifacts[*]} " in *" $alias_target "*) ;; *) continue ;; esac
  if [ "$DRY" -eq 1 ]; then
    plan "link ${alias_path}.minisig -> the signature for ${alias_target}"
    continue
  fi
  # The DOWNLOADS url, not the registry one the versioned link already used:
  # GitLab rejects two asset links sharing a url ("Url has already been
  # taken"), and the first run of this failed on exactly that for every
  # alias. Both strings resolve to the same object, so the signature is
  # reachable under either name.
  publish_link "${alias_path}.minisig" "${DOWNLOADS}/${alias_target}.minisig" "/${alias_path}.minisig" || alias_failed=1
done < <(gl api "projects/${PROJ}/releases/${TAG}" 2>/dev/null |
  jq -r '.assets.links[] | select(.name | test("alias")) |
         "\(.url | split("/") | last) \(.direct_asset_url | split("/") | last)"')

# ---- 4. the manifest, generated then signed ------------------------------
# Generated AFTER signing so every sig URL it names already resolves.
say "==> generating and signing ${MANIFEST}"
if [ "$DRY" -eq 1 ]; then
  scripts/release-manifest.sh "$TAG" > "${tmp}/${MANIFEST}" &&
    say "    manifest would describe $(jq '.artifacts|length' "${tmp}/${MANIFEST}") artifact(s), $(jq '[.artifacts[]|select(.applyable)]|length' "${tmp}/${MANIFEST}") applyable"
  plan "upload + sign + link ${MANIFEST}"
else
  scripts/release-manifest.sh "$TAG" > "${tmp}/${MANIFEST}" || exit 1
  gl api --method PUT --input "${tmp}/${MANIFEST}" \
    "projects/${PROJ}/packages/generic/aria-fm/${TAG}/${MANIFEST}" >/dev/null || exit 1
  publish_link "${MANIFEST}" "${PKG}/${MANIFEST}" "/${MANIFEST}"

  minisign -S -s "$SECKEY" -m "${tmp}/${MANIFEST}" -t "aria.fm ${TAG}" || exit 1
  gl api --method PUT --input "${tmp}/${MANIFEST}.minisig" \
    "projects/${PROJ}/packages/generic/aria-fm/${TAG}/${MANIFEST}.minisig" >/dev/null || exit 1
  publish_link "${MANIFEST}.minisig" "${PKG}/${MANIFEST}.minisig" "/${MANIFEST}.minisig"
  say "    published ${MANIFEST} and its signature"
fi

# ---- 5. verify, from outside this script ---------------------------------
# Deliberately NOT a loop over the list above. That is what the old version
# did, and verifying what you just signed cannot detect what you skipped.
# verify-release-signatures.sh re-enumerates the registry independently and
# checks every published artifact against the key the updater embeds.
if [ "$DRY" -eq 1 ]; then
  say
  say "dry run: nothing was signed, uploaded or linked."
  say "Run without --dry-run to sign. Afterwards, verify with:"
  say "  scripts/verify-release-signatures.sh ${TAG}"
  exit 0
fi

say "==> verifying every published artifact, independently"
if scripts/verify-release-signatures.sh "$TAG"; then
  say
  say "${TAG} is fully signed."
else
  echo >&2
  echo "The independent sweep found unsigned or unverifiable artifacts." >&2
  echo "That is the check that matters — do not announce this release." >&2
  exit 1
fi
