#!/usr/bin/env bash
# copr-mr.test.sh — scripts/copr-mr.sh against a fake glab that plays GitLab's
# side of the version-bump MR (aria.fm-7shq). Offline; runs in CI.
#
# The fake answers like the real API did for v0.10.0: until the MR has a
# pipeline, a merge request of either kind is refused with 405.
set -uo pipefail
cd "$(dirname "$0")/.." || exit 2

work="$(mktemp -d)"; trap 'rm -rf "$work"' EXIT

cat > "$work/glab" <<'FAKE'
#!/usr/bin/env bash
# fake glab: `api [--method PUT] PATH`. State lives in $FAKE_DIR.
#   pipeline_after  GETs of the MR before head_pipeline appears (default 0)
#   pipeline        its status once it does (default running)
#   state           opened | merged (default opened)
#   refuse          1: every merge PUT answers 405
#   open            JSON for the open-MR list (default [])
d="$FAKE_DIR"; [ "$1" = api ] || exit 2; shift
method=GET; [ "${1:-}" = --method ] && { method="$2"; shift 2; }
path="$1"
r() { cat "$d/$1" 2>/dev/null || printf '%s' "$2"; }
echo "$method $path" >> "$d/calls"
case "$method $path" in
  "GET "*"merge_requests?"*) r open '[]' ;;
  "GET "*"/merge_requests/"*)
    n=$(( $(r gets 0) + 1 )); echo "$n" > "$d/gets"
    pipe=null
    [ "$n" -gt "$(r pipeline_after 0)" ] && pipe="{\"status\":\"$(r pipeline running)\"}"
    printf '{"iid":7,"sha":"abc123","state":"%s","merge_when_pipeline_succeeds":%s,"head_pipeline":%s}' \
      "$(r state opened)" "$(r auto false)" "$pipe" ;;
  "PUT "*"/merge")
    if [ "$(r refuse 0)" = 1 ] || [ "$(r pipeline_after 0)" -ge "$(r gets 0)" ]; then
      echo '{"message":"405 Method Not Allowed"}'; exit 1
    fi
    echo '{"state":"merged"}' ;;
  "PUT "*"merge_when_pipeline_succeeds=true")
    if [ "$(r refuse 0)" = 1 ] || [ "$(r pipeline_after 0)" -ge "$(r gets 0)" ]; then
      echo '{"message":"405 Method Not Allowed"}'; exit 1
    fi
    echo '{"state":"opened","merge_when_pipeline_succeeds":true}' ;;
  *) echo "fake glab: unexpected $method $path" >&2; exit 2 ;;
esac
FAKE
chmod +x "$work/glab"

GLAB_BIN="$work/glab"
COPR_MR_PROJECT="x%2Fy"
COPR_MR_WEB="https://gitlab.example/x/y"
COPR_MR_POLL=0
. scripts/copr-mr.sh

fails=0
# run NAME WANT_RC FUNC ARGS... with the fake's state set from KEY=VALUE pairs
# in $SETUP; WANT_PUT is the PUT the fake must have seen ("" = none).
run() {
  local name="$1" want="$2" want_put="$3"; shift 3
  export FAKE_DIR="$work/$name"; mkdir -p "$FAKE_DIR"
  local kv; for kv in $SETUP; do printf '%s' "${kv#*=}" > "$FAKE_DIR/${kv%%=*}"; done
  local out rc
  out="$("$@" 2>&1)"; rc=$?
  local put; put="$(grep '^PUT' "$FAKE_DIR/calls" 2>/dev/null | sed 's|.*/merge|/merge|' | tail -1)"
  if [ "$rc" -ne "$want" ] || [ "$put" != "$want_put" ]; then
    echo "FAIL  $name: rc=$rc (want $want), last PUT '${put}' (want '${want_put}')"
    printf '      %s\n' "$out"
    fails=$((fails + 1))
  else
    echo "ok    $name"
  fi
}

SETUP="pipeline_after=3" run "pipeline-attaches-late" 0 "/merge?merge_when_pipeline_succeeds=true" copr_auto_merge 7
SETUP="pipeline=success" run "pipeline-already-passed" 0 "/merge" copr_auto_merge 7
SETUP="state=merged" run "already-merged" 0 "" copr_auto_merge 7
SETUP="auto=true" run "already-set-to-merge" 0 "" copr_auto_merge 7
SETUP="pipeline=failed" run "pipeline-failed" 1 "" copr_auto_merge 7
SETUP="refuse=1" run "gitlab-refuses" 1 "/merge?merge_when_pipeline_succeeds=true" copr_auto_merge 7
COPR_MR_PIPELINE_WAIT=0 SETUP="pipeline_after=99" run "no-pipeline-ever" 1 "" copr_auto_merge 7

# copr_mr_open: the open MR's iid, nothing when there is none.
export FAKE_DIR="$work/open"; mkdir -p "$FAKE_DIR"
echo '[{"iid":20}]' > "$FAKE_DIR/open"
got="$(copr_mr_open chore/packaging-rpm-9.9.9)"
if [ "$got" = 20 ]; then echo "ok    open-mr-found"; else echo "FAIL  open-mr-found: got '$got'"; fails=$((fails + 1)); fi
echo '[]' > "$FAKE_DIR/open"
got="$(copr_mr_open chore/packaging-rpm-9.9.9)"
if [ -z "$got" ]; then echo "ok    no-open-mr"; else echo "FAIL  no-open-mr: got '$got'"; fails=$((fails + 1)); fi

[ "$fails" -eq 0 ] || { echo "$fails case(s) failed"; exit 1; }
