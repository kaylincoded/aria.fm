#!/usr/bin/env bash
# ci-local.sh — run the real CI job here, in the real CI image.
#
# Catches gates that pass on this machine but fail in the CI container (the
# Go versions differ). gitlab-ci-local runs the job in the image
# .gitlab-ci.yml names; service containers, cross-stage artifacts and runner
# config can still differ, but the check job is one container and one script.
#
# Usage:  scripts/ci-local.sh            # the check job
#         scripts/ci-local.sh --list     # what jobs exist
#         scripts/ci-local.sh <job>      # some other job
#
# The container gets 8 GB of memory and no swap, as the runner's do: a job that
# wants more fails here instead of taking the desktop's (aria.fm-s5bz).
#
# Requires docker, and bun: gitlab-ci-local runs through bunx, a dev tool
# here, not part of the app's build. First run pulls golang:1.27-trixie
# (~1 GB) and takes a few minutes; later runs reuse it.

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
# gitlab-ci-local has no memory option, so the docker it finds first adds one
# to each container it creates.
shim=$(mktemp -d)
trap 'rm -rf "${shim:?}"' EXIT
cat > "$shim/docker" <<SHIM
#!/bin/sh
case \$1 in
  create|run) c=\$1; shift; exec "$(command -v docker)" "\$c" --memory 8g --memory-swap 8g "\$@" ;;
esac
exec "$(command -v docker)" "\$@"
SHIM
chmod +x "$shim/docker"
PATH="$shim:$PATH" bunx gitlab-ci-local "$JOB"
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
