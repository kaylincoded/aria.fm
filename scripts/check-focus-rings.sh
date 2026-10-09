#!/usr/bin/env bash
# Focus rings show only after real keyboard navigation (aria.fm-tylo).
#
# body[data-keyboard-nav] is set by Tab and cleared by any pointer activity
# (frontend/src/main.tsx), and every ring in globals.css is meant to sit
# behind it. Chromium's own :focus-visible is looser: a modifier held while a
# clicked control keeps focus (Super, on the way to a workspace switch) marks
# that control focus-visible when the window comes back. Any rule that draws
# an outline on :focus-visible without the flag then rings a mouse-focused
# control. This fails on such a rule; rules that set `outline: none` pass.
#
# Not a unit test: vitest cannot read globals.css (no @types/node for
# node:fs, and the Tailwind plugin empties a `?raw` import).
set -uo pipefail
css="${1:-frontend/src/globals.css}"
[ -f "$css" ] || { echo "check-focus-rings: no $css" >&2; exit 2; }

ungated=$(perl -0777 -ne '
  s{/\*.*?\*/}{}gs;    # comments name selectors in prose
  while (/([^{}]+)\{([^{}]*)\}/g) {
    my ($sel, $body) = ($1, $2);
    next unless $sel =~ /:focus-visible/ && $body =~ /outline\s*:/;
    next if $body =~ /outline\s*:\s*none/;
    for my $s (split /,/, $sel) {
      $s =~ s/^\s+|\s+$//g;
      print "$s\n" if $s =~ /:focus-visible/ && $s !~ /body\[data-keyboard-nav\]/;
    }
  }' "$css")

if [ -n "$ungated" ]; then
  echo "check-focus-rings: focus rings not behind body[data-keyboard-nav] in $css:" >&2
  printf '  %s\n' $ungated >&2
  echo "A mouse-focused control can turn :focus-visible (aria.fm-tylo); prefix the selector with body[data-keyboard-nav]." >&2
  exit 1
fi
echo "check-focus-rings: every :focus-visible outline is behind body[data-keyboard-nav]"
