#!/usr/bin/env bash
#
# netcut.sh — blackhole aria's Spotify traffic for a fixed window, then restore.
#
# Simulates losing connectivity WITHOUT taking the whole machine offline, so the
# UI's behaviour during an outage can be observed while the rest of the desktop
# (and whatever you're reading this in) keeps working.
#
# Two things get dropped:
#   tcp/4070          — librespot's access-point connection, i.e. the Connect
#                       session itself. Dropping only this is the interesting
#                       PARTIAL failure: session dead, Web API still answering.
#   443 to Spotify    — api / accounts / spclient / CDN hosts, resolved at run
#                       time. Adds the total-loss case on top.
#
# Egress only, in a table of its own (inet ariacut) so teardown is one delete
# and your existing ruleset is never touched. Cleanup runs on EVERY exit path
# including Ctrl-C and SIGTERM — a test tool that can strand your networking is
# worse than no test tool.
#
# Usage:
#   sudo scripts/netcut.sh [seconds] [ap|all]
#
# UNATTENDED USE. scripts/netcut.sudoers installs a root-owned copy at
# /usr/local/sbin/aria-netcut with a NOPASSWD rule, so an agent can run
#
#   sudo -n /usr/local/sbin/aria-netcut 20 ap
#
# and discharge contract C-3 without a human pulling a cable (aria.fm-n3vh).
# The rule deliberately does NOT point at this file: it lives in a writable
# checkout, so granting it passwordless root would make `git pull` a root
# shell. Re-run the install after editing this script.
#
#   sudo scripts/netcut.sh              # 30s, everything
#   sudo scripts/netcut.sh 60           # 60s, everything
#   sudo scripts/netcut.sh 20 ap        # 20s, session only (Web API stays up)
#
# aria.fm-jn1r
set -euo pipefail

TABLE="ariacut"
DURATION="${1:-30}"
MODE="${2:-all}"

# Hosts whose addresses get blocked on 443 in "all" mode. The access point is
# handled by port instead: its hostname is region-assigned at connect time
# (ap-guc3, ap-gue1, ...) so resolving one name would miss the one in use.
HOSTS=(
  api.spotify.com
  accounts.spotify.com
  spclient.wg.spotify.com
  guc3-spclient.spotify.com
  i.scdn.co
  audio-fa.scdn.co
)

die() { printf 'netcut: %s\n' "$1" >&2; exit 1; }

[[ "$DURATION" =~ ^[0-9]+$ ]] || die "duration must be a whole number of seconds, got '$DURATION'"
[[ "$MODE" == "ap" || "$MODE" == "all" ]] || die "mode must be 'ap' or 'all', got '$MODE'"
[[ $EUID -eq 0 ]] || die "needs root for nftables — rerun with sudo"
command -v nft >/dev/null || die "nft not found (install nftables)"

cleanup() {
  nft delete table inet "$TABLE" 2>/dev/null || true
  printf '\nnetcut: restored — Spotify traffic flowing again\n'
}
trap cleanup EXIT INT TERM

# A previous run that died hard (SIGKILL, power loss) would leave the table in
# place; starting from a clean slate makes this safe to re-run.
nft delete table inet "$TABLE" 2>/dev/null || true

nft add table inet "$TABLE"
nft add chain inet "$TABLE" out '{ type filter hook output priority 0 ; policy accept ; }'

# The access point. This alone kills the Connect session.
nft add rule inet "$TABLE" out tcp dport 4070 drop

blocked=0
if [[ "$MODE" == "all" ]]; then
  v4=() ; v6=()
  for host in "${HOSTS[@]}"; do
    # getent gives v4 and v6 in one shot and honours the system resolver.
    while read -r addr _; do
      case "$addr" in
        *:*) v6+=("$addr") ;;
        *)   v4+=("$addr") ;;
      esac
    done < <(getent ahosts "$host" 2>/dev/null | awk '{print $1}' | sort -u)
  done

  # Resolution itself needs the network. If it fails there is nothing to add —
  # say so rather than silently cutting less than advertised.
  if ((${#v4[@]})); then
    nft add rule inet "$TABLE" out ip daddr "{ $(IFS=,; echo "${v4[*]}") }" tcp dport 443 drop
    blocked=$((blocked + ${#v4[@]}))
  fi
  if ((${#v6[@]})); then
    nft add rule inet "$TABLE" out ip6 daddr "{ $(IFS=,; echo "${v6[*]}") }" tcp dport 443 drop
    blocked=$((blocked + ${#v6[@]}))
  fi
  ((blocked > 0)) || printf 'netcut: WARNING — resolved no Spotify addresses; only tcp/4070 is blocked\n' >&2
fi

if [[ "$MODE" == "ap" ]]; then
  printf 'netcut: session cut (tcp/4070) for %ss — Web API stays reachable\n' "$DURATION"
else
  printf 'netcut: cut for %ss — tcp/4070 plus %d Spotify addresses on 443\n' "$DURATION" "$blocked"
fi
printf 'netcut: Ctrl-C restores early\n'

for ((i = DURATION; i > 0; i--)); do
  printf '\rnetcut: %3ds remaining ' "$i"
  sleep 1
done
