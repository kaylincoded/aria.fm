#!/usr/bin/env python3
"""Parity check aria.fm-cb0f.2: the user-visible copy of frontend/src —
JSX text, title / aria-label / placeholder / alt attributes, and the first
argument of toast pushes — is in the native port's Go source.

    mkdir -p /tmp/aria-v0.8.2 && git archive v0.8.2 frontend | tar -x -C /tmp/aria-v0.8.2
    python3 tools/parity_copy.py /tmp/aria-v0.8.2/frontend/src [--all]

A string the Go builds by concatenation won't be found whole, so each miss
is checked by hand; tools/parity_copy_ok.txt lists the ones that were, with
where the Go has them. Exits 1 on an unreviewed miss.
"""
import pathlib
import re
import sys

src = pathlib.Path(sys.argv[1]) if len(sys.argv) > 1 else None
if src is None or not any(src.rglob("*.tsx")):
    # Read against nothing, the checks find nothing to miss and pass: say so.
    sys.exit(f"{sys.argv[0]}: {src or 'no path given'}: no .tsx files. The TSX is not in this tree;\n"
             "it is frontend/src at tag v0.8.2:\n"
             "    mkdir -p /tmp/aria-v0.8.2 && git archive v0.8.2 frontend | tar -x -C /tmp/aria-v0.8.2\n"
             f"    python3 {sys.argv[0]} /tmp/aria-v0.8.2/frontend/src")
here = pathlib.Path(__file__).resolve().parent.parent
ok_file = here / "tools/parity_copy_ok.txt"

def norm(s):
    s = re.sub(r"\s+", " ", s).strip()
    return s.replace("&apos;", "'").replace("&quot;", '"').replace("&amp;", "&").replace("&rsquo;", "’").replace("&hellip;", "…").replace("&middot;", "·")

found = {}
for p in sorted(src.rglob("*.tsx")):
    if ".test." in p.name:
        continue
    text = p.read_text()
    rel = str(p.relative_to(src))
    # JSX text between tags, with no braces in it.
    for m in re.finditer(r">([^<>{}]*[A-Za-z][^<>{}]*)<", text):
        s = norm(m.group(1))
        # Text between a > and a < that is code, not copy: a ternary's
        # branches, a comment, a generic.
        if len(s) > 1 and not re.search(r"[(){}=&|;]|//|/\*|^[,:]|\s\?\s|\b(Promise|ListSnapshot|Map)\b", s):
            found.setdefault(s, set()).add(rel)
    for m in re.finditer(r'\b(?:title|aria-label|placeholder|alt|label)=["]([^"{}]*[A-Za-z][^"{}]*)["]', text):
        found.setdefault(norm(m.group(1)), set()).add(rel)
    for m in re.finditer(r'\b(?:toast(?:\.push|Sticky)?|push|pushSticky|cb\.toast)\(\s*"([^"]+)"', text):
        found.setdefault(norm(m.group(1)), set()).add(rel)

go = "\n".join(p.read_text() for p in here.glob("*.go") if not p.name.endswith("_test.go"))
# "…" + "…" across lines reads as the one string it builds.
go = re.sub(r'"\s*\+\s*"', "", go)
go_norm = norm(go.replace("\\u2026", "…"))
reviewed = {}
if ok_file.exists():
    for line in ok_file.read_text().splitlines():
        if line.strip() and not line.startswith("#"):
            k, _, why = line.partition("\t")
            reviewed[k] = why

misses = 0
for s in sorted(found):
    if s in go_norm:
        continue
    if s in reviewed:
        if "--all" in sys.argv:
            print(f"reviewed: {s!r} — {reviewed[s]}")
        continue
    print(f"missing: {s!r} — {', '.join(sorted(found[s]))}")
    misses += 1
print(f"{len(found)} strings, {misses} unreviewed misses")
sys.exit(1 if misses else 0)
