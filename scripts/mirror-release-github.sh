#!/usr/bin/env bash
# Copies GitLab releases of cmdly/aria.fm to the read-only GitHub mirror
# (aria.fm-hzgs). Git mirroring carries the tags but not the releases, so this
# copies each release's notes and every one of its files, byte for byte: each
# .minisig still verifies against aria-fm-release.pub.
#
# Safe to run again: a release that exists is kept, and a file GitHub already
# has at the same size is skipped, so an interrupted run picks up where it was.
#
#   scripts/mirror-release-github.sh v0.10.0            one or more releases
#   scripts/mirror-release-github.sh --all              every release, oldest first
#   scripts/mirror-release-github.sh --dry-run --all    say what it would do
#
# Needs curl, python3 and gh signed in to an account that can write to the
# mirror (ARIA_GITHUB_MIRROR, default kaylincoded/aria.fm). The GitLab API is
# read anonymously, as the project and its releases are public, but GitLab
# blocks an IP for an hour once its anonymous requests pass a limit, which one
# release fits under and --all does not. For --all, set ARIA_GITLAB_TOKEN to a
# read_api token: `ssh git@gitlab.com personal_access_token <name> read_api 1`.
set -euo pipefail

GITHUB_REPO="${ARIA_GITHUB_MIRROR:-kaylincoded/aria.fm}"
API="https://gitlab.com/api/v4/projects/cmdly%2Faria.fm"
# On disk, not /tmp: a release is about 200 MB and /tmp can be a small tmpfs.
WORK="${XDG_CACHE_HOME:-$HOME/.cache}/aria.fm/release-mirror"

DRY=0
ALL=0
mkdir -p "$WORK"
TAGS=()
for arg in "$@"; do
  case "$arg" in
    --dry-run) DRY=1 ;;
    --all) ALL=1 ;;
    -h | --help) sed -n '2,16p' "$0"; exit 0 ;;
    -*) echo "mirror-release-github: unknown option $arg" >&2; exit 2 ;;
    *) TAGS+=("$arg") ;;
  esac
done
if [[ $ALL == 0 && ${#TAGS[@]} == 0 ]]; then
  echo "usage: $0 [--dry-run] (--all | <tag>...)" >&2
  exit 2
fi

# Every GitLab request goes through gl: the token when one is set, and a 429
# waited out when GitLab asks for five minutes or less (its per-user package
# limit); a longer wait (the anonymous per-IP block is an hour) stops the run
# and says so, rather than sleeping through it. Run again to resume.
# The token goes in a header file, not on curl's command line, where any
# local process list would show it. Requests are paced (ARIA_GITLAB_PACE
# seconds, default 1) to stay under GitLab's burst limit.
GL_AUTH=()
GL_HEADERS="$WORK/gl.headers"
if [[ -n ${ARIA_GITLAB_TOKEN:-} ]]; then
  (umask 077 && printf 'PRIVATE-TOKEN: %s\n' "$ARIA_GITLAB_TOKEN" >"$WORK/gl.auth")
  GL_AUTH=(-H "@$WORK/gl.auth")
fi
trap 'rm -f "$WORK/gl.auth"' EXIT
gl() {
  local try code wait
  for try in 1 2 3 4 5 6 7 8 9 10; do
    sleep "${ARIA_GITLAB_PACE:-1}"
    code=$(curl -sSL "${GL_AUTH[@]}" -D "$GL_HEADERS" -w '%{http_code}' "$@") || {
      echo "mirror-release-github: request failed: ${*: -1}" >&2
      exit 1
    }
    code=${code: -3}
    case "$code" in
      2??) return 0 ;;
      429)
        wait=$(tr -d '\r' <"$GL_HEADERS" | awk 'tolower($1)=="retry-after:"{n=$2} END{print n+0}')
        if ((wait > 300)); then
          echo "mirror-release-github: GitLab rate limit, retry after ${wait}s ($(tr -d '\r' <"$GL_HEADERS" | awk 'tolower($1)=="ratelimit-name:"{print $2}')) from ${*: -1}; run again later" >&2
          exit 1
        fi
        echo "mirror-release-github: GitLab rate limit, waiting ${wait}s (try $try)" >&2
        sleep "$((wait > 0 ? wait : 30))"
        ;;
      *)
        echo "mirror-release-github: HTTP $code from ${*: -1}" >&2
        exit 1
        ;;
    esac
  done
  echo "mirror-release-github: still rate-limited after 10 tries: ${*: -1}" >&2
  exit 1
}

json() { python3 -c "import json,sys; d=json.load(sys.stdin); $1"; }

# Every release tag, oldest first, across pages.
all_tags() {
  local page=1 out
  while :; do
    gl -o "$WORK/page.json" "$API/releases?per_page=100&page=$page"
    out=$(json 'print("\n".join(r["tag_name"] for r in d))' <"$WORK/page.json")
    [[ -z $out ]] && break
    printf '%s\n' "$out"
    page=$((page + 1))
  done | tac
}

if [[ $ALL == 1 ]]; then
  mapfile -t TAGS < <(all_tags)
fi
# GitLab lists releases newest first (by released_at); that one is GitHub's Latest.
gl -o "$WORK/latest.json" "$API/releases?per_page=1"
latest=$(json 'print(d[0]["tag_name"])' <"$WORK/latest.json")

for tag in "${TAGS[@]}"; do
  gl -o "$WORK/release.json" "$API/releases/$tag"
  rel=$(cat "$WORK/release.json")
  name=$(json 'print(d["name"] or d["tag_name"])' <<<"$rel")
  page=$(json 'print(d["_links"]["self"])' <<<"$rel")
  notes="$WORK/$tag.notes.md"
  {
    printf '> Copied from the official release on GitLab: %s\n' "$page"
    printf '> The files are identical to GitLab'"'"'s, so each `.minisig` verifies against `aria-fm-release.pub` in this repository.\n\n'
    json 'print(d["description"] or "")' <<<"$rel"
  } >"$notes"

  if gh release view "$tag" -R "$GITHUB_REPO" >/dev/null 2>&1; then
    echo "$tag: release exists"
  elif [[ $DRY == 1 ]]; then
    echo "$tag: would create release \"$name\""
  else
    is_latest=false
    [[ $tag == "$latest" ]] && is_latest=true
    gh release create "$tag" -R "$GITHUB_REPO" --verify-tag --title "$name" \
      --notes-file "$notes" --latest="$is_latest" >/dev/null
    echo "$tag: created release \"$name\""
  fi

  # name<TAB>size of what GitHub has, to skip files already copied.
  have=""
  if [[ $DRY == 0 ]]; then
    have=$(gh release view "$tag" -R "$GITHUB_REPO" --json assets --jq '.assets[] | "\(.name)\t\(.size)"')
  fi

  # A link's name is its direct_asset_url's, and a "latest alias" link shares
  # its file with the versioned one: both have the same url, the package API's,
  # which is also the one that honors the token (direct_asset_url goes through
  # GitLab's web routes, which do not). The links come sorted by url, so a file
  # is downloaded once and given each of its names. A size is asked for only
  # when GitHub already has a file of that name.
  src=""
  while IFS=$'\t' read -r url file; do
    if grep -q "^$(printf '%s' "$file" | sed 's/[.[\*^$]/\\&/g')"$'\t' <<<"$have"; then
      gl -I -o /dev/null "$url"
      size=$(tr -d '\r' <"$GL_HEADERS" | awk 'tolower($1)=="content-length:"{n=$2} END{print n}')
      grep -qxF "$file"$'\t'"$size" <<<"$have" && continue
    fi
    if [[ $DRY == 1 ]]; then
      echo "$tag: would copy $file"
      continue
    fi
    if [[ $url != "$src" ]]; then
      rm -rf "$WORK/src" "$WORK/up"
      mkdir -p "$WORK/src" "$WORK/up"
      gl -o "$WORK/src/file" "$url"
      size=$(tr -d '\r' <"$GL_HEADERS" | awk 'tolower($1)=="content-length:"{n=$2} END{print n}')
      got=$(stat -c %s "$WORK/src/file")
      if [[ -n $size && $got != "$size" ]]; then
        echo "mirror-release-github: $tag/$file downloaded $got bytes, GitLab says $size" >&2
        exit 1
      fi
      src=$url
    fi
    ln -f "$WORK/src/file" "$WORK/up/$file"
    gh release upload "$tag" -R "$GITHUB_REPO" --clobber "$WORK/up/$file" >/dev/null
    rm -f "$WORK/up/$file"
    echo "$tag: copied $file ($(stat -c %s "$WORK/src/file") bytes)"
  done < <(json '
import os
links = d["assets"]["links"]
# From v0.7.6 on, a "latest alias" link url is a web route
# (/-/releases/<tag>/downloads/<file>), which ignores the token and counts
# against the anonymous per-IP limit. It names the same file as a package
# link, so fetch the bytes from that one (aria.fm-hzgs).
pkg = {os.path.basename(a["url"]): a["url"] for a in links if "/packages/" in a["url"]}
rows = []
for a in links:
    url = a["url"]
    if "/-/releases/" in url:
        url = pkg.get(os.path.basename(url), url)
    rows.append((url, os.path.basename(a["direct_asset_url"] or a["url"])))
for url, name in sorted(rows):
    print(url + "\t" + name)
' <<<"$rel")
  rm -rf "$WORK/src" "$WORK/up"

  rm -f "$notes"
done
