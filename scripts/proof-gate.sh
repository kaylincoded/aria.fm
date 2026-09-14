#!/usr/bin/env bash
# proof-gate.sh — a PreToolUse hook that refuses to let an issue close
# without saying how it was checked.
#
# The audit found 44% of 219 closed issues carrying a bare "Closed", rising to
# 73% in the month it was written. The discipline is not drifting — it is the
# default. Nothing in bd enforces a reason: `bd close --reason` is optional,
# `bd lint`'s section requirements are hardcoded with no Verification section,
# and there is no close hook. This is that missing gate.
#
# It denies, on stderr with exit 2:
#   bd close            without one of Proof:/Verified:/WAIVED: in the reason
#   bd close --force    without WAIVED:  (the documented gate bypass)
#   bd update -s closed                  (a close path with no reason field)
#   bd sql UPDATE ... status='closed'    (raw SQL around the front door)
#   bd batch            when its input is a file or heredoc it cannot read
#
# It FAILS OPEN on its own errors. A broken gate that blocks every command
# costs more than the discipline it buys, and a hook that cannot parse its own
# input has no business having an opinion (aria.fm-08eb).

set -uo pipefail

deny() {
  printf '%s\n' "$*" >&2
  exit 2
}

# Anything unexpected here means the hook is wrong, not the command.
payload=$(cat 2>/dev/null) || exit 0
[ -n "$payload" ] || exit 0
command -v jq >/dev/null 2>&1 || exit 0

tool=$(printf '%s' "$payload" | jq -r '.tool_name // empty' 2>/dev/null) || exit 0
[ "$tool" = "Bash" ] || exit 0

cmd=$(printf '%s' "$payload" | jq -r '.tool_input.command // empty' 2>/dev/null) || exit 0
[ -n "$cmd" ] || exit 0

# Only inspect commands that actually INVOKE bd. Matching 'bd' after any
# whitespace also matches it inside a quoted string, which made
# `echo "remember to bd close it properly"` a denial — and a false deny costs
# a working session, which is more than this gate is worth. Require a command
# position: start of line, or after a separator.
printf '%s' "$cmd" | grep -qE '(^|[;&|(]|&&|\|\||[[:space:]]*$)[[:space:]]*bd[[:space:]]' ||
  printf '%s' "$cmd" | grep -qE '^[[:space:]]*bd[[:space:]]' || exit 0

STANDARD='Close reasons must carry one of:
  Proof: <what was run, and what it showed>
  Verified: <who or what checked it, from outside the system that produced it>
  WAIVED: <why no proof is possible here>

See "Standing constraints" in AGENTS.md. A gate that has only ever been green
cannot be told apart from one that cannot fail: show the check failing first,
and put both runs in the reason.'

# Heredoc bodies are data, not commands. A commit message that *describes*
# `bd update -s closed` is not a close, and blocking one is a false deny — this
# gate denied its own commit that way before this strip existed. Detect the
# uninspectable-batch case first (below, on the raw string), then analyse the
# command with heredoc bodies removed.
scan=$(printf '%s' "$cmd" | awk '
  /<<-?'"'"'?[A-Za-z_][A-Za-z0-9_]*'"'"'?/ && !inheredoc {
    line = $0
    if (match(line, /<<-?'"'"'?[A-Za-z_][A-Za-z0-9_]*'"'"'?/)) {
      marker = substr(line, RSTART, RLENGTH)
      gsub(/^<<-?'"'"'?/, "", marker); gsub(/'"'"'$/, "", marker)
      inheredoc = 1
      print substr(line, 1, RSTART - 1)
      next
    }
  }
  inheredoc { if ($0 == marker) { inheredoc = 0 }; next }
  { print }
')
[ -n "$scan" ] || scan="$cmd"

# ---- bd update -s closed / --status closed -------------------------------
# No reason field exists on this path at all, so it cannot carry proof.
if printf '%s' "$scan" | grep -qE '(^|[;&|(])[[:space:]]*bd[[:space:]]+update\b' &&
   printf '%s' "$scan" | grep -qE '(-s|--status)[[:space:]=]+closed\b'; then
  deny "Blocked: 'bd update --status closed' closes an issue with no reason field.

Use 'bd close <id> -r \"...\"' instead.

$STANDARD"
fi

# ---- raw SQL ---------------------------------------------------------------
if printf '%s' "$scan" | grep -qE '(^|[;&|(])[[:space:]]*bd[[:space:]]+sql\b' &&
   printf '%s' "$scan" | grep -iqE "update[[:space:]]+issues|status[[:space:]]*=[[:space:]]*'closed'"; then
  deny "Blocked: closing an issue by raw SQL goes around every check.

Use 'bd close <id> -r \"...\"'.

$STANDARD"
fi

# ---- bd batch --------------------------------------------------------------
# The grammar accepts 'close <id> [reason...]' from stdin or -f/--file. A hook
# reading the shell string sees the invocation, never the heredoc it consumes,
# so an uninspectable batch is refused rather than waved through.
if printf '%s' "$cmd" | grep -qE '\bbd\s+batch\b'; then
  if printf '%s' "$cmd" | grep -qE '(-f|--file)\s' || printf '%s' "$cmd" | grep -q '<<'; then
    deny "Blocked: 'bd batch' reading from a file or heredoc cannot be inspected for close reasons.

Run the closes as individual 'bd close <id> -r \"...\"' commands, or pass a
batch that contains no close operations.

$STANDARD"
  fi
  # An inline batch IS readable, so read it: its grammar is 'close <id>
  # [reason...]', which never contains the string 'bd close'.
  if printf '%s' "$cmd" | grep -qE '\bclose[[:space:]]+[a-zA-Z0-9._-]+' &&
     ! printf '%s' "$cmd" | grep -qE 'Proof:|Verified:|WAIVED:'; then
    deny "Blocked: this batch closes an issue with no proof token.

$STANDARD"
  fi
fi

# ---- bd close --------------------------------------------------------------
if printf '%s' "$scan" | grep -qE '(^|[;&|(])[[:space:]]*bd[[:space:]]+close\b'; then

  has_token=0
  printf '%s' "$scan" | grep -qE 'Proof:|Verified:|WAIVED:' && has_token=1

  # --force is how an unsatisfied gate is overridden. That is legitimate, and
  # it is exactly the moment a reason matters most.
  #
  # Scanned with quoted text removed, not across the raw command. The reason
  # is prose, and prose contains flags: a close whose reason mentioned
  # `visudo -c -f` was refused as a forced close, because the pattern matched
  # inside the very text that was supposed to justify it (aria.fm-n3vh).
  #
  # Quotes are the seam rather than the position of --reason, because a flag
  # can follow the reason as easily as precede it: `bd close x -r "..." -f` is
  # a forced close, and stripping everything after --reason would have waved
  # it through. What is inside quotes is the author's words; what is outside
  # is an argument to bd.
  # Newlines are folded first, because sed is LINE-based: a quoted string
  # spanning several lines is invisible to it, so every line of a multi-line
  # close reason was scanned as if unquoted. A reason mentioning
  # `git fetch --tags --force` was refused as a forced close, found while
  # closing aria.fm-yo64. Multi-line reasons are the normal shape here, so
  # this was the common case rather than the edge one.
  flags=$(printf '%s' "$scan" | tr '\n' '\001' | sed -E 's/"[^"]*"/""/g; s/'"'"'[^'"'"']*'"'"'/'"'"''"'"'/g' | tr '\001' '\n')
  if printf '%s' "$flags" | grep -qE '(^|[[:space:]])(-f|--force)([[:space:]]|$)'; then
    if ! printf '%s' "$scan" | grep -q 'WAIVED:'; then
      deny "Blocked: 'bd close --force' overrides an unsatisfied gate.

A gate exists because someone wrote down a test that had not been run. Forcing
past it needs 'WAIVED: <reason>' in the close reason, which is counted and
greppable — not a silent bypass.

$STANDARD"
    fi
    exit 0
  fi

  if [ "$has_token" -eq 0 ]; then
    deny "Blocked: this close carries no proof token.

$STANDARD"
  fi
fi

exit 0
