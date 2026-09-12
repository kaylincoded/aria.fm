#!/usr/bin/env bash
# ci-local.sh — run the real CI job here, in the real CI image.
#
# Two pushes in a row went red on this project for the same reason: a gate
# that passed on this machine and failed in the container. The coverage floors
# were seeded on go1.27.1 while CI runs go1.26.8, and jsdom crashed on the Node
# that golang:1.26-trixie ships. Neither was visible locally, and both cost a
# red pipeline on main.
#
# gitlab-ci-local parses .gitlab-ci.yml itself and runs the job in the image
# the file names, so it cannot drift from what GitLab does. It is not GitLab —
# service containers, cross-stage artifacts and runner config can differ — but
# the check job is one container running one script, and that it reproduces
# faithfully.
#
# Usage:  scripts/ci-local.sh            # the check job
#         scripts/ci-local.sh --list     # what jobs exist
#         scripts/ci-local.sh <job>      # some other job
#
# Requires docker. First run pulls golang:1.26-trixie (~1 GB) and takes a few
# minutes; later runs reuse it.

set -uo pipefail
cd "$(dirname "$0")/.."

if ! docker info >/dev/null 2>&1; then
  echo "docker is not reachable — this needs a working docker daemon." >&2
  exit 2
fi

JOB="${1:-check}"
if [ "$JOB" = "--list" ]; then
  exec bunx gitlab-ci-local --list
fi

echo "running '$JOB' in the image .gitlab-ci.yml names..."
bunx gitlab-ci-local "$JOB"
status=$?

if [ "$status" -ne 0 ]; then
  cat >&2 <<'MSG'

The job failed here, which means it would have failed in CI. That is the
point: fix it before pushing rather than after.

If it passes here and still fails on GitLab, the difference is something
gitlab-ci-local does not model — check runner tags, service containers, and
CI-only variables before assuming the job is flaky.
MSG
fi
exit "$status"
