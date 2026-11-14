#!/usr/bin/env python3
"""Parity check aria.fm-cb0f.4: every Route kind in frontend/src/types/ui.ts
is a page the native shell registers, or one App.tsx's renderDetail sends to
DetailPlaceholder, which the shell's page() falls back to as well.

    mkdir -p /tmp/aria-v0.8.2 && git archive v0.8.2 frontend | tar -x -C /tmp/aria-v0.8.2
    python3 tools/parity_routes.py /tmp/aria-v0.8.2/frontend/src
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

ui = (src / "types/ui.ts").read_text()
block = ui[ui.index("export type Route ="):ui.index(";\n", ui.index("export type Route ="))]
kinds = re.findall(r'kind: "([a-z]+)"', block)
app = (src / "App.tsx").read_text()
placeholder = set(re.findall(r'case "([a-z]+)":\s*(?=case "[a-z]+":\s*return <DetailPlaceholder|return <DetailPlaceholder)', app))
go = "".join(p.read_text() for p in here.glob("*.go") if not p.name.endswith("_test.go"))
pages = set(re.findall(r'registerPage\("([a-z]+)"', go))

bad = 0
for k in kinds:
    if k in pages:
        print(f"{k}: page")
    elif k in placeholder:
        print(f"{k}: DetailPlaceholder, in the TSX and natively")
    else:
        print(f"{k}: MISSING")
        bad += 1
print(f"{len(kinds)} route kinds, {bad} missing")
sys.exit(1 if bad else 0)
