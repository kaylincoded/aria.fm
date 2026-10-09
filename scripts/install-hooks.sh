#!/usr/bin/env bash
# install-hooks.sh — point git at the repo's tracked hooks.
#
# Hooks are not shared by cloning; core.hooksPath is per-clone config. Run this
# once after cloning.
#
# beads would set core.hooksPath to .beads/hooks and chains to nothing else,
# so .githooks/pre-push runs `bd hooks run pre-push` itself.

set -euo pipefail
cd "$(dirname "$0")/.."

current=$(git config --get core.hooksPath || echo "")
git config core.hooksPath .githooks
echo "core.hooksPath: ${current:-(default)} -> .githooks"
echo
echo "Installed:"
for h in .githooks/*; do
  [ -x "$h" ] && echo "  $(basename "$h")"
done
echo
echo "The pre-push hook runs the CI check job in the CI image before a push"
echo "that touches code. Skip it deliberately with SKIP_CI_LOCAL=1 git push."
