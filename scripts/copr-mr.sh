# shellcheck shell=bash
# copr-mr.sh — source me. The merge-request half of publish-copr.sh: find the
# version-bump MR, and have it merge into main once its pipeline passes
# (aria.fm-7shq).
#
# v0.10.0 showed the two ways this goes wrong:
#   - Asking GitLab to merge "when the pipeline succeeds" the moment the MR is
#     created answers 405: the MR has no pipeline attached yet. The immediate
#     merge tried next answers 405 too, because main only takes a merge whose
#     pipeline passed. So copr_auto_merge waits for the pipeline to exist.
#   - A re-run before the MR merged bumped again, into a new commit the open
#     MR's branch refused (non-fast-forward). copr_mr_open finds that MR so the
#     caller waits on it instead.
#
# Needs GLAB_BIN (the glab binary), COPR_MR_PROJECT (url-encoded project
# path) and COPR_MR_WEB (the project's web URL, for messages). glab runs
# without GITLAB_TOKEN, which on this machine is another account's token and
# overrides glab's own login.

COPR_MR_PIPELINE_WAIT="${COPR_MR_PIPELINE_WAIT:-300}"   # seconds
COPR_MR_POLL="${COPR_MR_POLL:-5}"

_copr_api() { env -u GITLAB_TOKEN "$GLAB_BIN" api "$@"; }

# copr_mr_open BRANCH — the iid of the open MR from BRANCH into main, or
# nothing.
copr_mr_open() {
  _copr_api "projects/${COPR_MR_PROJECT}/merge_requests?state=opened&target_branch=main&source_branch=$1" 2>/dev/null |
    jq -r '.[0].iid // empty'
}

# copr_mr_sha IID — the MR's head commit.
copr_mr_sha() {
  _copr_api "projects/${COPR_MR_PROJECT}/merge_requests/$1" 2>/dev/null | jq -r '.sha // empty'
}

# copr_auto_merge IID — returns 0 once the MR is merged or set to merge when
# its pipeline passes; otherwise says why on stderr and returns 1.
copr_auto_merge() {
  local iid="$1" mr state pipe auto waited=0 out
  local url="${COPR_MR_WEB}/-/merge_requests/${iid}"
  while :; do
    mr="$(_copr_api "projects/${COPR_MR_PROJECT}/merge_requests/${iid}" 2>/dev/null)" || mr=""
    state="$(printf '%s' "$mr" | jq -r '.state // empty' 2>/dev/null)"
    pipe="$(printf '%s' "$mr" | jq -r '.head_pipeline.status // empty' 2>/dev/null)"
    auto="$(printf '%s' "$mr" | jq -r '.merge_when_pipeline_succeeds // false' 2>/dev/null)"
    [ "$state" = "merged" ] && return 0
    [ "$auto" = "true" ] && return 0
    [ -n "$pipe" ] && break
    if [ "$waited" -ge "$COPR_MR_PIPELINE_WAIT" ]; then
      echo "MR !${iid} has no pipeline after ${waited}s, so it cannot be set to merge." >&2
      echo "  ${url}" >&2
      return 1
    fi
    sleep "$COPR_MR_POLL"; waited=$((waited + COPR_MR_POLL))
  done

  case "$pipe" in
    failed|canceled)
      echo "MR !${iid}'s pipeline ${pipe}; fix it, then re-run this script." >&2
      echo "  ${url}" >&2
      return 1 ;;
    success)
      # Too late to wait for: merge it now.
      out="$(_copr_api --method PUT "projects/${COPR_MR_PROJECT}/merge_requests/${iid}/merge" 2>&1)" || true ;;
    *)
      out="$(_copr_api --method PUT "projects/${COPR_MR_PROJECT}/merge_requests/${iid}/merge?merge_when_pipeline_succeeds=true" 2>&1)" || true ;;
  esac
  if printf '%s' "$out" | jq -e '.state == "merged" or .merge_when_pipeline_succeeds == true' >/dev/null 2>&1; then
    return 0
  fi
  echo "GitLab would not merge MR !${iid} (pipeline ${pipe}):" >&2
  printf '  %s\n' "$out" >&2
  echo "Merge it by hand once its pipeline is green, then re-run this script." >&2
  echo "  ${url}" >&2
  return 1
}
