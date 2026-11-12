#!/usr/bin/env python3
"""Parity check aria.fm-cb0f.4: every Route kind in frontend/src/types/ui.ts
is a page the native shell registers, or one App.tsx's renderDetail sends to
DetailPlaceholder, which the shell's page() falls back to as well.

    python3 tools/parity_routes.py ../../frontend/src
"""
import pathlib
import re
import sys

src = pathlib.Path(sys.argv[1] if len(sys.argv) > 1 else "../../frontend/src")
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
