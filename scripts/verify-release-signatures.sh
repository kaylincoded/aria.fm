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
# Needs curl, jq and minisign. No signing key: verifying is the half an agent
# can do (aria.fm-15wn). No credentials either — the project is public — but
# gitlab.com limits anonymous traffic per IP, and signing a release downloads
# enough to hit it (v0.9.0). ARIA_VERIFY_TOKEN, a token that can read the
# project, moves every request onto that account's limit (aria.fm-jtc9):
#
#   ARIA_VERIFY_TOKEN=$(env -u GITLAB_TOKEN glab config get token --host gitlab.com) \
#     scripts/verify-release-signatures.sh v0.9.0
#
# It changes how bytes are fetched, not what is checked: every file is still
# verified against the shipped key, and every advertised link must still lead
# to a file. With it, files come from the package API, because the
# release-page download route ignores tokens; without it, from the public
# release page, exactly as a user's browser gets them.
#
# Exit: 0 all verified, 1 something failed, 2 usage or setup, 3 rate limited
# (nothing was judged: re-run with ARIA_VERIFY_TOKEN, or after the reset).

set -uo pipefail
cd "$(dirname "$0")/.."

# --self-test is offline: can this script still read the trust anchor out of
# the source? That is the one failure mode here CI can catch.
if [ "${1:-}" = "--self-test" ]; then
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
GITLAB="${ARIA_VERIFY_GITLAB:-https://gitlab.com}"   # the tests point this at a fake
API="${GITLAB}/api/v4/projects/${PROJECT}"
TOKEN="${ARIA_VERIFY_TOKEN:-}"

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

HDRS=$(mktemp)
LIMITED="${HDRS}.limited"
trap 'rm -f "$KEYFILE" "$HDRS" "$LIMITED"' EXIT

# fetch <url> <out>: prints the HTTP status. The token goes along when set
# (curl drops it on a redirect to another host). A 429 ends the run: a rate
# limit says nothing about the release, so it must not reach a verdict. fetch
# runs in $(...), where exit only leaves the subshell, so it leaves a flag
# that stop_if_limited, called after every fetch, turns into exit 3.
fetch() {
  local code
  local auth=()
  [ -n "$TOKEN" ] && auth=(-H "Authorization: Bearer ${TOKEN}")
  code=$(curl -sS -L --max-time 120 "${auth[@]}" -D "$HDRS" -o "$2" -w '%{http_code}' "$1" 2>/dev/null)
  if [ "$code" = 429 ] && [ ! -e "$LIMITED" ]; then
    rate_limited "$1"
    : > "$LIMITED"
  fi
  printf '%s' "${code:-000}"
}

stop_if_limited() { [ -e "$LIMITED" ] && exit 3; return 0; }

rate_limited() {
  local reset name
  reset=$(grep -i '^ratelimit-resettime:' "$HDRS" | tail -1 | cut -d' ' -f2- | tr -d '\r')
  name=$(grep -i '^ratelimit-name:' "$HDRS" | tail -1 | cut -d' ' -f2- | tr -d '\r')
  {
    echo
    echo "RATE LIMITED  gitlab.com answered 429 (${name:-rate limit}) for"
    echo "              $1"
    echo "This says nothing about the release: nothing was judged."
    [ -n "$reset" ] && echo "The limit resets at ${reset}."
    if [ -z "$TOKEN" ]; then
      echo "Re-run with a token so requests count against your account, not this IP:"
      echo "  ARIA_VERIFY_TOKEN=\$(env -u GITLAB_TOKEN glab config get token --host gitlab.com) $0 ${TAG}"
    fi
  } >&2
}

# api <path>: an API GET's body on stdout, empty on any failure.
api() {
  local out code
  out=$(mktemp)
  code=$(fetch "${API}$1" "$out")
  [ "$code" = 200 ] && cat "$out"
  rm -f "$out"
}

echo "tag:      $TAG"
echo "key:      ${PUBKEY:0:16}…  (from internal/updater/verify.go)"
[ -n "$TOKEN" ] && echo "fetch:    package API, authenticated (ARIA_VERIFY_TOKEN)"

# Find the generic package for this tag, then list its files. A failure inside
# api's subshell cannot exit this script, so probe once here first: a rate
# limit has to stop the run, not read as "no package".
probe=$(mktemp)
[ "$(fetch "${API}/packages?package_type=generic&per_page=100" "$probe")" = 200 ] || true
stop_if_limited
PKG=$(jq -r --arg v "$TAG" '.[]? | select(.version == $v) | "\(.id) \(.name)"' "$probe" 2>/dev/null | head -1)
rm -f "$probe"
PKG_ID=${PKG%% *}; PKG_NAME=${PKG#* }
if [ -z "$PKG" ]; then
  echo "no generic package found for $TAG" >&2
  exit 1
fi

mapfile -t ALL < <(api "/packages/${PKG_ID}/package_files?per_page=100" |
  jq -r '.[].file_name' | sort -u)
stop_if_limited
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

# Where bytes come from: the public release page, or with a token the package
# API it redirects to (the release-page route ignores tokens).
WEB="${GITLAB}/cmdly/aria.fm/-/releases/${TAG}/downloads"
PKGAPI="${API}/packages/generic/${PKG_NAME}/${TAG}"
if [ -n "$TOKEN" ]; then BASE="$PKGAPI"; else BASE="$WEB"; fi
WORK=$(mktemp -d); trap 'rm -f "$KEYFILE" "$HDRS" "$LIMITED"; rm -rf "$WORK"' EXIT

pass=0; fail=0
for f in "${ARTIFACTS[@]}"; do
  sig="${f}.minisig"

  if ! printf '%s\n' "${SIGS[@]}" | grep -qxF "$sig"; then
    printf 'FAIL  %-46s no %s published\n' "$f" "$sig"
    fail=$((fail + 1))
    continue
  fi

  code=$(fetch "${BASE}/${sig}" "$WORK/$sig"); stop_if_limited
  if [ "$code" != 200 ]; then
    printf 'FAIL  %-46s signature listed but not downloadable (HTTP %s)\n' "$f" "$code"
    fail=$((fail + 1))
    continue
  fi
  code=$(fetch "${BASE}/${f}" "$WORK/$f"); stop_if_limited
  if [ "$code" != 200 ]; then
    printf 'FAIL  %-46s artifact not downloadable (HTTP %s)\n' "$f" "$code"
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
#
# Without a token each link is followed from its public address, as a click
# would. With one, the release-page hop is resolved from the release's own
# link table (a link's url may be another link's release-page address, as the
# "latest" aliases are) until it reaches the package API, which is fetched.
echo
echo "checking every advertised link resolves..."
dead=0
release=$(mktemp)
[ "$(fetch "${API}/releases/${TAG}" "$release")" = 200 ] || : > "$release"
stop_if_limited
# Tab-separated with the URL first: link names contain spaces.
while IFS=$'\t' read -r url name; do
  [ -n "$url" ] || continue
  code=$(fetch "$url" /dev/null); stop_if_limited
  case "$code" in
    200) printf 'PASS  %-46s link resolves\n' "$name" ;;
    *)   printf 'FAIL  %-46s link returns %s\n' "$name" "$code"; dead=$((dead + 1)) ;;
  esac
done < <(jq -r --arg web "$WEB/" --arg pkg "$PKGAPI/" --arg token "$TOKEN" '
  .assets.links as $links
  | ($links | map({key: .direct_asset_url, value: .url}) | from_entries) as $hop
  # follow release-page addresses through the table; one that names no link
  # falls back to the package file of the same name
  | def resolve($n):
      if $n <= 0 or (startswith($web) | not) then .
      elif $hop[.] != null and $hop[.] != . then $hop[.] | resolve($n - 1)
      else $pkg + ltrimstr($web)
      end;
  $links[]
  | (if $token == "" then .direct_asset_url else (.url | resolve(5)) end) as $u
  | "\($u)\t\(.name)"' "$release" 2>/dev/null)
rm -f "$release"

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
