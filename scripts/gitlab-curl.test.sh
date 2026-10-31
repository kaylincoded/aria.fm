#!/usr/bin/env bash
# gitlab-curl.test.sh — what credential gitlab_curl sends, and that a refusal
# falls back to anonymous (aria.fm-a4dg). Runs against a local server that
# records the auth header of every request; touches no network.
set -uo pipefail
cd "$(dirname "$0")/.." || exit 2

WORK="$(mktemp -d)"
trap 'kill "$SRV" 2>/dev/null; rm -rf "$WORK"' EXIT
LOG="$WORK/seen"

# /ok answers 200 to anyone; /deny refuses any credential with 403, as
# GitLab refuses a job token another project does not allow.
cat > "$WORK/srv.py" <<'PY'
import http.server, sys
log = sys.argv[1]
class H(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        bearer = (self.headers.get("Authorization") or "").removeprefix("Bearer ")
        auth = bearer and "bearer:" + bearer \
            or self.headers.get("JOB-TOKEN") and "job:" + self.headers["JOB-TOKEN"] or "anon"
        open(log, "a").write(self.path + " " + auth + "\n")
        if self.path == "/deny" and auth != "anon":
            self.send_response(403); self.end_headers(); return
        self.send_response(200); self.end_headers(); self.wfile.write(b"body")
    def log_message(self, *a): pass
s = http.server.HTTPServer(("127.0.0.1", 0), H)
print(s.server_address[1], flush=True)
s.serve_forever()
PY
exec 3< <(python3 "$WORK/srv.py" "$LOG")
SRV=$!
read -r PORT <&3
URL="http://127.0.0.1:${PORT}"

pass=0 fail=0
# check DESC WANT-LOG ENV... -- PATH : run gitlab_curl in a clean shell with
# ENV, then compare the requests the server saw.
check() {
  local desc="$1" want="$2"; shift 2
  local path="${*: -1}"; set -- "${@:1:$#-2}"
  : > "$LOG"
  env -i PATH="$PATH" HOME="$WORK" "$@" bash -c '. scripts/gitlab-curl.sh; gitlab_curl -fsS -o /dev/null "$0"' "${URL}${path}"
  local got; got="$(tr '\n' '|' < "$LOG")"
  if [ "$got" = "$want" ]; then
    printf 'ok    %s\n' "$desc"; pass=$((pass + 1))
  else
    printf 'FAIL  %s: saw %s, want %s\n' "$desc" "$got" "$want"; fail=$((fail + 1))
  fi
}

# HOME is a scratch dir, so glab (if installed) has no stored login here.
check "an explicit token is sent"           "/ok bearer:t1|"            ARIA_GITLAB_TOKEN=t1 -- /ok
check "a CI job token is sent as JOB-TOKEN" "/ok job:j1|"                CI_JOB_TOKEN=j1 -- /ok
check "the explicit token wins over CI's"   "/ok bearer:t1|"            ARIA_GITLAB_TOKEN=t1 CI_JOB_TOKEN=j1 -- /ok
check "GITLAB_TOKEN is never used"          "/ok anon|"                  GITLAB_TOKEN=work -- /ok
check "ARIA_GITLAB_ANON=1 sends nothing"    "/ok anon|"                  ARIA_GITLAB_ANON=1 ARIA_GITLAB_TOKEN=t1 -- /ok
check "a refused credential falls back"     "/deny job:j1|/deny anon|"   CI_JOB_TOKEN=j1 -- /deny
check "no credential: one anonymous try"    "/deny anon|"                X=1 -- /deny

# The token must not be on curl's command line, where ps shows it.
: > "$LOG"
env -i PATH="$PATH" HOME="$WORK" ARIA_GITLAB_TOKEN=s3cret-token bash -c '
  . scripts/gitlab-curl.sh
  curl() { printf "%s\n" "$*" > "'"$WORK"'/argv"; command curl "$@"; }
  gitlab_curl -fsS -o /dev/null "$0"' "${URL}/ok"
if grep -q s3cret-token "$WORK/argv"; then
  echo "FAIL  the token is in curl's argv"; fail=$((fail + 1))
else
  echo "ok    the token stays out of argv"; pass=$((pass + 1))
fi

echo
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]
