#!/usr/bin/env bash
# verify-release-signatures.test.sh — the sweep against a fake GitLab
# (aria.fm-jtc9).
#
# v0.9.0: the closing sweep of sign-release tripped gitlab.com's per-IP limit
# on anonymous traffic. Every request came back 429, the sweep called that
# "unsigned" and "a 404", and publish-aur/publish-copr, which gate on it,
# were blocked until the limit reset. The cases that matter:
#
#   - with ARIA_VERIFY_TOKEN, a release behind an anonymous 429 still verifies,
#     because nothing is fetched anonymously;
#   - the token changes how bytes are fetched, never what is checked: a
#     tampered artifact and a dead advertised link still fail;
#   - without a token, a 429 is reported as a rate limit (its own exit code),
#     never as unsigned or missing files.
#
# Each case runs the real script in a scratch copy of the repo layout whose
# trust anchor is a throwaway minisign key, against a local HTTP server that
# answers like the GitLab routes the script uses.

set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
ROOT="$PWD"
for tool in curl jq minisign python3; do
  command -v "$tool" >/dev/null || { echo "missing required tool: $tool" >&2; exit 2; }
done

TAG=v9.9.9
TOKEN=fixture-token
pass=0; fail=0
TMP=$(mktemp -d)
SERVER_PID=
trap '[ -n "$SERVER_PID" ] && kill "$SERVER_PID" 2>/dev/null; rm -rf "$TMP"' EXIT INT TERM

# A throwaway signing key, and a repo copy that trusts it.
minisign -G -W -p "$TMP/key.pub" -s "$TMP/key.sec" >/dev/null 2>&1 ||
  { echo "error: minisign -G failed" >&2; exit 1; }
PUB=$(sed -n 2p "$TMP/key.pub")
REPO="$TMP/repo"
mkdir -p "$REPO/scripts" "$REPO/internal/updater"
cp "$ROOT/scripts/verify-release-signatures.sh" "$REPO/scripts/"
printf 'package updater\n\nconst updatePublicKey = "%s"\n' "$PUB" > "$REPO/internal/updater/verify.go"

# The registry: two signed artifacts.
REG="$TMP/registry"
mkdir -p "$REG"
printf 'linux tarball bytes\n' > "$REG/aria-fm-$TAG-linux-x86_64.tar.gz"
printf 'windows installer bytes\n' > "$REG/aria-fm-setup-$TAG.exe"
for f in "$REG"/*; do
  minisign -S -s "$TMP/key.sec" -t "aria.fm $TAG" -m "$f" -x "$f.minisig" >/dev/null 2>&1 </dev/null
done

# The fake GitLab. MODE=limited answers 429 to every request without the
# token, and always on the release-page download route, which on gitlab.com
# ignores tokens. MODE=open serves everything to anyone. DEAD names a file
# the release advertises but the registry does not hold.
cat > "$TMP/server.py" <<'PY'
import http.server, json, os, sys, urllib.parse
REG, TAG, TOKEN, MODE, PORTFILE = sys.argv[1:6]
DEAD = os.environ.get("DEAD", "")
LOG = os.path.join(os.path.dirname(PORTFILE), "requests.log")
PROJ = "/api/v4/projects/cmdly%2Faria.fm"
ALIAS = "/cmdly/aria.fm/-/releases/permalink/latest/downloads/aria-fm-linux-x86_64.tar.gz"
class H(http.server.BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def send(self, code, body=b"", ctype="application/json", headers=()):
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        for k, v in headers: self.send_header(k, v)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers(); self.wfile.write(body)
    def limited(self):
        self.send(429, b"Retry later\n", "text/plain", [
            ("Retry-After", "2616"),
            ("RateLimit-Name", "unauthenticated_traffic_per_ip"),
            ("RateLimit-ResetTime", "Sun, 15 Nov 2026 09:00:00 GMT")])
    def do_GET(self):
        authed = self.headers.get("Authorization") == "Bearer " + TOKEN
        p = self.path
        with open(LOG, "a") as f: f.write(("auth " if authed else "anon ") + p + "\n")
        web = p.startswith("/cmdly/aria.fm/-/releases/")  # the permalink too
        if MODE == "limited" and (web or not authed):
            return self.limited()
        base = "http://" + self.headers["Host"]
        files = sorted(os.listdir(REG))
        if p.startswith(PROJ + "/packages?"):
            return self.send(200, json.dumps([{"id": 1, "name": "aria-fm", "version": TAG}]).encode())
        if p.startswith(PROJ + "/packages/1/package_files"):
            return self.send(200, json.dumps([{"file_name": f} for f in files]).encode())
        if p == PROJ + "/releases/" + TAG:
            names = [f for f in files if not f.endswith(".minisig")] + ([DEAD] if DEAD else [])
            links = [{"name": n,
                      "url": base + PROJ + "/packages/generic/aria-fm/" + TAG + "/" + n,
                      "direct_asset_url": base + "/cmdly/aria.fm/-/releases/" + TAG + "/downloads/" + n}
                     for n in names]
            # An alias, as CI publishes them: its url is the release-page
            # route of the versioned link above, not the package API.
            tarball = "aria-fm-" + TAG + "-linux-x86_64.tar.gz"
            links.append({"name": "tarball (latest alias)",
                          "url": base + "/cmdly/aria.fm/-/releases/" + TAG + "/downloads/" + tarball,
                          "direct_asset_url": base + ALIAS})
            return self.send(200, json.dumps({"assets": {"links": links}}).encode())
        if p == ALIAS:
            p = "/cmdly/aria.fm/-/releases/" + TAG + "/downloads/aria-fm-" + TAG + "-linux-x86_64.tar.gz"
        for prefix in (PROJ + "/packages/generic/aria-fm/" + TAG + "/",
                       "/cmdly/aria.fm/-/releases/" + TAG + "/downloads/"):
            if p.startswith(prefix):
                name = urllib.parse.unquote(p[len(prefix):])
                path = os.path.join(REG, name)
                if "/" not in name and os.path.isfile(path):
                    with open(path, "rb") as f:
                        return self.send(200, f.read(), "application/octet-stream")
                return self.send(404, b"not found\n", "text/plain")
        self.send(404, b"no route\n", "text/plain")
srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H)
with open(PORTFILE, "w") as f: f.write(str(srv.server_address[1]))
srv.serve_forever()
PY

# serve <mode> [DEAD=name]: (re)start the fake GitLab; sets $BASE.
serve() {
  [ -n "$SERVER_PID" ] && kill "$SERVER_PID" 2>/dev/null && wait "$SERVER_PID" 2>/dev/null
  rm -f "$TMP/port" "$TMP/requests.log"
  DEAD="${2:-}" python3 "$TMP/server.py" "$REG" "$TAG" "$TOKEN" "$1" "$TMP/port" &
  SERVER_PID=$!
  for _ in $(seq 50); do [ -s "$TMP/port" ] && break; sleep 0.1; done
  BASE="http://127.0.0.1:$(cat "$TMP/port")"
}

# run [token]: the sweep; output in $OUT, exit in $RC.
run() {
  OUT=$(ARIA_VERIFY_GITLAB="$BASE" ARIA_VERIFY_TOKEN="${1:-}" bash "$REPO/scripts/verify-release-signatures.sh" "$TAG" 2>&1)
  RC=$?
}

check() { # check <name> <0 = holds> <detail>
  if [ "$2" -eq 0 ]; then
    pass=$((pass + 1)); echo "ok   $1"
  else
    fail=$((fail + 1)); echo "FAIL $1"; echo "     $3"; printf '%s\n' "$OUT" | sed 's/^/     | /'
  fi
}
has() { printf '%s\n' "$OUT" | grep -qiF -- "$1"; }

# 1. The v0.9.0 case: anonymous traffic is limited, the token gets through.
serve limited
run "$TOKEN"
check "token: a release behind an anonymous 429 verifies" "$([ "$RC" -eq 0 ] && has '2 passed, 0 failed'; echo $?)" "rc=$RC"
anon=$(grep -c '^anon ' "$TMP/requests.log" 2>/dev/null)
check "token: nothing is fetched anonymously" "$([ "${anon:-0}" -eq 0 ]; echo $?)" "$anon anonymous request(s): $(grep '^anon ' "$TMP/requests.log" | head -3 | tr '\n' ' ')"

# 2. Without a token the same limit is a rate limit, not unsigned files.
run ""
check "no token: a 429 exits 3, the rate-limit status" "$([ "$RC" -eq 3 ]; echo $?)" "rc=$RC"
check "no token: says rate limit and when it resets" "$(has 'rate limit' && has '09:00:00'; echo $?)" "no rate-limit line with the reset time"
check "no token: no unsigned or 404 verdict" "$(! has 'sign-release.sh' && ! has '404' && ! has 'not downloadable'; echo $?)" "blamed signing or a missing file for a 429"

# 3. The token does not soften the check: a tampered artifact still fails.
cp "$REG/aria-fm-setup-$TAG.exe" "$TMP/exe.orig"
printf 'tampered' >> "$REG/aria-fm-setup-$TAG.exe"
run "$TOKEN"
check "token: a tampered artifact fails" "$([ "$RC" -eq 1 ] && has 'did not verify'; echo $?)" "rc=$RC"
cp "$TMP/exe.orig" "$REG/aria-fm-setup-$TAG.exe"

# 4. Nor the link check: an advertised file the registry lacks fails.
serve limited "aria-fm-$TAG-mac-arm64.dmg"
run "$TOKEN"
check "token: a dead advertised link fails" "$([ "$RC" -eq 1 ] && has "aria-fm-$TAG-mac-arm64.dmg" && has 'returns 404'; echo $?)" "rc=$RC"

# 5. Without a token on an open server, nothing changed: the public routes.
serve open
run ""
check "no token: an open release verifies as before" "$([ "$RC" -eq 0 ] && has '2 passed, 0 failed'; echo $?)" "rc=$RC"
check "no token: links checked on the public release route" "$(grep -q '^anon /cmdly/aria.fm/-/releases/' "$TMP/requests.log"; echo $?)" "never fetched the public download route"

echo
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]
