# shellcheck shell=bash
# gitlab-curl.sh — source me. Defines gitlab_curl: curl, authenticated to
# gitlab.com when a credential is at hand (aria.fm-a4dg).
#
# Everything here reads a public project, so anonymous requests work, but
# GitLab limits anonymous traffic per IP: one day of local CI, packaging and
# signing on 2026-10-31 got this machine a 45-minute 429 twice, which hung
# the pre-push hook for an hour and blocked the owner's own browser. An
# authenticated request does not count against that limit.
#
# The credential, first found wins:
#   ARIA_GITLAB_TOKEN   a token given explicitly (and the hook for tests)
#   CI_JOB_TOKEN        in CI, sent as JOB-TOKEN
#   glab's stored login for gitlab.com, the cmdly identity. Never
#                       $GITLAB_TOKEN: on this machine that is the work
#                       identity, and it silently overrides glab's own.
# ARIA_GITLAB_ANON=1 skips all three.
#
# A token goes as "Authorization: Bearer", which GitLab takes for a personal
# access token and an OAuth one alike; glab's login is OAuth, and in the
# PRIVATE-TOKEN header an OAuth token is not recognized, so the request counts
# as anonymous after all.
#
# The token reaches curl through a file descriptor, never argv, so it does not
# show in ps. A request refused with the credential (a job token not allowed
# into another project, an expired token) is retried anonymously, so
# authenticating can only help.
#
# Every request to gitlab.com goes through this, link checks included: an
# anonymous link check is what the rate limit punishes (aria.fm-r13l).

_gitlab_auth=""
if [ "${ARIA_GITLAB_ANON:-0}" != "1" ]; then
  if [ -n "${ARIA_GITLAB_TOKEN:-}" ]; then
    _gitlab_auth="Authorization: Bearer ${ARIA_GITLAB_TOKEN}"
  elif [ -n "${CI_JOB_TOKEN:-}" ]; then
    _gitlab_auth="JOB-TOKEN: ${CI_JOB_TOKEN}"
  elif command -v glab >/dev/null 2>&1; then
    _gitlab_tok="$(env -u GITLAB_TOKEN glab config get token --host gitlab.com 2>/dev/null || true)"
    [ -n "$_gitlab_tok" ] && _gitlab_auth="Authorization: Bearer ${_gitlab_tok}"
    unset _gitlab_tok
  fi
fi

# gitlab_curl ARGS... — curl ARGS, with the credential when there is one.
# Pass -f (or --fail) for the anonymous retry to happen on a refusal: curl
# reports an HTTP error as exit 22 only then.
gitlab_curl() {
  if [ -n "$_gitlab_auth" ]; then
    local rc=0
    curl -H @<(printf '%s\n' "$_gitlab_auth") "$@" || rc=$?
    [ "$rc" -ne 22 ] && return "$rc"
  fi
  curl "$@"
}
