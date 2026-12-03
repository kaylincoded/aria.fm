#!/usr/bin/env python3
"""Parity check aria.fm-cb0f.3: every lucide icon frontend/src imports has a
glyph in the native port and is named somewhere in its Go source.

    mkdir -p /tmp/aria-v0.8.2 && git archive v0.8.2 frontend | tar -x -C /tmp/aria-v0.8.2
    python3 tools/parity_icons.py /tmp/aria-v0.8.2/frontend/src

Prints the icons with no glyph and those never named in Go; exits 1 if any.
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

names = {}
for p in src.rglob("*.ts*"):
    if ".test." in p.name:
        continue
    for m in re.finditer(r'import\s*\{([^}]*)\}\s*from\s*"lucide-react"', p.read_text(), re.S):
        for part in m.group(1).split(","):
            part = part.strip()
            if not part or part.startswith("type "):
                continue
            name = part.split(" as ")[0].strip()
            if name not in ("LucideProps", "LucideIcon"):
                names.setdefault(name, set()).add(str(p.relative_to(src)))


def kebab(n):
    s = re.sub(r"(?<=[A-Za-z0-9])([A-Z])", r"-\1", n)
    s = re.sub(r"(?<=[A-Za-z])(\d)", r"-\1", s)
    return s.lower()


gen = set(re.findall(r'^\t"([a-z0-9-]+)":', (here / "icons_gen.go").read_text(), re.M))
hand = set(re.findall(r'"([a-z0-9-]+)":\s*`', (here / "icons.go").read_text()))
go = "".join(p.read_text() for p in here.glob("*.go")
             if not p.name.endswith("_test.go") and p.name != "icons_gen.go")

bad = 0
for name in sorted(names):
    k = kebab(name)
    where = ", ".join(sorted(names[name]))
    if k not in gen and k not in hand:
        print(f"no glyph: {name} ({k}) — {where}")
        bad += 1
    elif f'"{k}"' not in go:
        print(f"never named in Go: {name} ({k}) — {where}")
        bad += 1
print(f"{len(names)} icons, {bad} problems")
sys.exit(1 if bad else 0)
