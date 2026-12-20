#!/usr/bin/env bash
# verify-release-signatures.sh — prove every published artifact is signed, by
# asking the registry what it actually holds.
#
# Shares no list with sign-release.sh (contract C-5): it enumerates the
# registry's package_files, fetches each artifact and its .minisig, and
# verifies against the key compiled into the updater. One line per file.
#
# Usage:  scripts/verify-release-signatures.sh <tag>        # e.g. v0.7.3
#         scripts/verify-release-signatures.sh <tag> --list # names only, no download
#
# Needs curl, jq and minisign. No credentials needed — the project is public —
# though every request uses one when it is at hand, to stay off GitLab's
# anonymous rate limit (scripts/gitlab-curl.sh, aria.fm-a4dg). Nothing here
# is sent anonymously on purpose (aria.fm-r13l). No signing key: verifying is
# the half an agent can do (aria.fm-15wn).

set -uo pipefail
cd "$(dirname "$0")/.." || exit 2
# Reads from gitlab.com authenticate when they can (aria.fm-a4dg).
. scripts/gitlab-curl.sh

# check_links RELEASE_JSON TAG BASE FILES — does every link the release
# advertises lead to a file the registry holds? FILES is the registry's file
# list, one per line. Prints a line per link and returns how many are dead.
#
# A link is followed the way GitLab follows it, from the release's own link
# records: /-/releases/<tag>/downloads/<path> answers with the url of the
# link whose path that is, and an alias link's url is another downloads path.
# The chain must end at a file in this tag's generic package. Answering from
# the records, not by clicking, is what keeps the check off the network: it
# once downloaded every link in full, anonymously, and GitLab's limit on
# anonymous traffic turned each sweep into a wall of 429s (aria.fm-r13l).
check_links() {
  local rel="$1" tag="$2" base="$3" files="$4"
  local dl="/-/releases/${tag}/downloads/"
  local -A to=()
  local direct url name path hops dead=0
  while IFS=$'\t' read -r direct url name; do
    [ -n "$direct" ] || continue
    to["${direct#*"$dl"}"]="$url"
  done < <(printf '%s' "$rel" | jq -r '.assets.links[] | "\(.direct_asset_url)\t\(.url)\t\(.name)"')

  while IFS=$'\t' read -r direct url name; do
    [ -n "$direct" ] || continue
    hops=0
    while :; do
      if [ "${url#"$base/"}" != "$url" ]; then
        path="${url#"$base/"}"
        if printf '%s\n' "$files" | grep -qxF "$path"; then
          printf 'PASS  %-46s link resolves to %s\n' "$name" "$path"
        else
          printf 'FAIL  %-46s link points at %s, which is not published\n' "$name" "$path"
          dead=$((dead + 1))
        fi
        break
      fi
      if [ "${url#*"$dl"}" != "$url" ] && [ "$hops" -lt 5 ]; then
        path="${url#*"$dl"}"
        if [ -z "${to[$path]+x}" ]; then
          printf 'FAIL  %-46s link points at downloads/%s, which no link is\n' "$name" "$path"
          dead=$((dead + 1))
          break
        fi
        url="${to[$path]}"
        hops=$((hops + 1))
        continue
      fi
      if [ "$hops" -ge 5 ]; then
        printf 'FAIL  %-46s link goes round in circles\n' "$name"
      else
        printf 'FAIL  %-46s link leads outside the %s package: %s\n' "$name" "$tag" "$url"
      fi
      dead=$((dead + 1))
      break
    done
  done < <(printf '%s' "$rel" | jq -r '.assets.links[] | "\(.direct_asset_url)\t\(.url)\t\(.name)"')
  return "$dead"
}

# --self-test is offline: can this script still read the trust anchor out of
# the source, and does the link check still tell a dead link from a live one?
# Those are the failure modes here CI can catch.
if [ "${1:-}" = "--self-test" ]; then
  B="https://gitlab.com/api/v4/projects/x/packages/generic/aria-fm/v9.9.9"
  W="https://gitlab.com/x/-/releases/v9.9.9/downloads"
  fixture=$(jq -n --arg b "$B" --arg w "$W" '{assets:{links:[
    {name:"direct",  direct_asset_url:"\($w)/a.tar.gz",  url:"\($b)/a.tar.gz"},
    {name:"alias",   direct_asset_url:"\($w)/a-latest",  url:"\($w)/a.tar.gz"},
    {name:"dead",    direct_asset_url:"\($w)/m.dmg",     url:"\($b)/m.dmg"},
    {name:"nowhere", direct_asset_url:"\($w)/n",         url:"\($w)/missing"},
    {name:"outside", direct_asset_url:"\($w)/o",         url:"https://example.com/o"},
    {name:"loop",    direct_asset_url:"\($w)/l",         url:"\($w)/l"}]}}')
  out=$(check_links "$fixture" v9.9.9 "$B" "a.tar.gz")
  got=$?
  want="PASS direct
PASS alias
FAIL dead
FAIL nowhere
FAIL outside
FAIL loop"
  if [ "$got" -ne 4 ] || [ "$(printf '%s\n' "$out" | awk '{print $1, $2}')" != "$want" ]; then
    echo "FAIL  link check misjudged the fixture (returned $got, want 4):" >&2
    printf '%s\n' "$out" >&2
    exit 1
  fi
  echo "ok    link check tells 2 live links from 4 dead ones"

  key=$(grep -oP '(const|var) updatePublicKey = "\K[^"]+' internal/updater/verify.go)
  if [ -z "$key" ]; then
    echo "FAIL  cannot read updatePublicKey from internal/updater/verify.go" >&2
    echo "      the declaration changed shape and the grep no longer matches" >&2
    exit 1
  fi
  if [ "${#key}" -lt 40 ]; then
    echo "FAIL  updatePublicKey looks truncated: ${key}" >&2
    exit 1
  fi
  echo "ok    trust anchor readable (${key:0:16}…)"
  exit 0
fi

TAG="${1:-}"
MODE="${2:-verify}"
if [ -z "$TAG" ]; then
  echo "usage: $0 <tag> [--list] | --self-test" >&2
  exit 2
fi

PROJECT="cmdly%2Faria.fm"
API="https://gitlab.com/api/v4/projects/${PROJECT}"

for tool in curl jq minisign; do
  command -v "$tool" >/dev/null || { echo "missing required tool: $tool" >&2; exit 2; }
done

# The shipped binary's trust anchor, read from source rather than retyped: a
# sweep against a different key proves nothing. Matches const or var (a test
# needs it to be a var); --self-test above guards this grep in CI.
PUBKEY=$(grep -oP '(const|var) updatePublicKey = "\K[^"]+' internal/updater/verify.go)
if [ -z "$PUBKEY" ]; then
  echo "could not read updatePublicKey from internal/updater/verify.go" >&2
  exit 2
fi
KEYFILE=$(mktemp); trap 'rm -f "$KEYFILE"' EXIT
printf 'untrusted comment: aria.fm update key\n%s\n' "$PUBKEY" > "$KEYFILE"

echo "tag:      $TAG"
echo "key:      ${PUBKEY:0:16}…  (from internal/updater/verify.go)"

# Find the generic-package id for this tag, then list its files.
PKG_ID=$(gitlab_curl -fsSL "${API}/packages?package_type=generic&per_page=100" 2>/dev/null |
  jq -r --arg v "$TAG" '.[] | select(.version == $v) | .id' | head -1)
if [ -z "$PKG_ID" ]; then
  echo "no generic package found for $TAG" >&2
  exit 1
fi

mapfile -t ALL < <(gitlab_curl -fsSL "${API}/packages/${PKG_ID}/package_files?per_page=100" 2>/dev/null |
  jq -r '.[].file_name' | sort -u)
if [ "${#ALL[@]}" -eq 0 ]; then
  echo "registry listed no files for $TAG" >&2
  exit 1
fi

# Artifacts are everything that is not itself a signature.
ARTIFACTS=(); SIGS=()
for f in "${ALL[@]}"; do
  case "$f" in
    *.minisig) SIGS+=("$f") ;;
    *)         ARTIFACTS+=("$f") ;;
  esac
done

echo "registry: ${#ARTIFACTS[@]} artifact(s), ${#SIGS[@]} signature(s)"
echo

# --list only checks that a .minisig was published, but still exits nonzero on
# a missing one so it can gate. Not a substitute for the full sweep: a
# .minisig that does not verify looks "signed" here.
if [ "$MODE" = "--list" ]; then
  unsigned=0
  for f in "${ARTIFACTS[@]}"; do
    if printf '%s\n' "${SIGS[@]}" | grep -qxF "${f}.minisig"; then
      printf '  signed    %s\n' "$f"
    else
      printf '  UNSIGNED  %s\n' "$f"
      unsigned=$((unsigned + 1))
    fi
  done
  if [ "$unsigned" -gt 0 ]; then
    echo
    echo "${unsigned} artifact(s) have no published signature." >&2
    exit 1
  fi
  exit 0
fi

# The bytes come from the registry's API, the files every release link
# redirects to. Not from the /-/releases/…/downloads web route: GitLab web
# routes take no API token, so there the credential is refused and the
# download counts as anonymous, rate limit and all (aria.fm-a4dg). Whether
# those links resolve for a user is the link check's question, below.
BASE="${API}/packages/generic/aria-fm/${TAG}"
WORK=$(mktemp -d); trap 'rm -f "$KEYFILE"; rm -rf "$WORK"' EXIT

pass=0; fail=0
for f in "${ARTIFACTS[@]}"; do
  sig="${f}.minisig"

  if ! printf '%s\n' "${SIGS[@]}" | grep -qxF "$sig"; then
    printf 'FAIL  %-46s no %s published\n' "$f" "$sig"
    fail=$((fail + 1))
    continue
  fi

  if ! gitlab_curl -fsSL -o "$WORK/$sig" "${BASE}/${sig}" 2>/dev/null; then
    printf 'FAIL  %-46s signature listed but not downloadable\n' "$f"
    fail=$((fail + 1))
    continue
  fi
  if ! gitlab_curl -fsSL -o "$WORK/$f" "${BASE}/${f}" 2>/dev/null; then
    printf 'FAIL  %-46s artifact not downloadable\n' "$f"
    fail=$((fail + 1))
    continue
  fi

  if out=$(minisign -V -p "$KEYFILE" -x "$WORK/$sig" -m "$WORK/$f" 2>&1); then
    trusted=$(printf '%s' "$out" | grep -i 'trusted comment' | sed 's/.*: //')
    printf 'PASS  %-46s %s\n' "$f" "${trusted:-verified}"
    pass=$((pass + 1))
  else
    printf 'FAIL  %-46s signature did not verify against the shipped key\n' "$f"
    fail=$((fail + 1))
  fi
  rm -f "$WORK/$f" "$WORK/$sig"
done

# Every link the release ADVERTISES must also resolve. CI pre-creates the mac
# dmg links, and package_files only lists what exists, so a "fully signed"
# release can still offer dead links.
echo
echo "checking every advertised link resolves..."
if ! REL=$(gitlab_curl -fsSL "${API}/releases/${TAG}" 2>/dev/null) || [ -z "$REL" ]; then
  echo "FAIL  could not read the ${TAG} release from the API"
  fail=$((fail + 1))
  dead=0
else
  check_links "$REL" "$TAG" "$BASE" "$(printf '%s\n' "${ALL[@]}")"
  dead=$?
fi

if [ "$dead" -gt 0 ]; then
  echo
  echo "${dead} advertised link(s) do not resolve — someone clicking them on the"
  echo "release page gets a 404."
  echo
  echo "For the mac dmgs this is expected until they are built: CI pre-creates"
  echo "their links and the dmgs are built by hand on the mac and uploaded"
  echo "afterwards. Build and upload them, then re-run this. For anything else,"
  echo "the release is offering a download it does not have."
  fail=$((fail + dead))
fi
echo
echo "$pass passed, $fail failed, of ${#ARTIFACTS[@]} published artifact(s)"
if [ "$fail" -gt 0 ]; then
  echo
  echo "An unsigned published artifact is one a user can download and nothing"
  echo "can vouch for. Signing needs the offline key, so run:"
  echo "  scripts/sign-release.sh ${TAG}"
  echo
  echo "If the missing ones are the mac dmgs, they are built by hand on the mac"
  echo "and uploaded first — signing cannot reach what is not published yet."
fi
exit $(( fail > 0 ? 1 : 0 ))
