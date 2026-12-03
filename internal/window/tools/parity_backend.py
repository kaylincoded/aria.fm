#!/usr/bin/env python3
"""Parity check aria.fm-cb0f.5: every backend method the frontend calls
(backend.X( outside lib/backend.ts) is called by the native port on its
Backend, and every event topic the frontend subscribes to (On("topic") /
Events.On) is handled by the native emitter.

    mkdir -p /tmp/aria-v0.8.2 && git archive v0.8.2 frontend | tar -x -C /tmp/aria-v0.8.2
    python3 tools/parity_backend.py /tmp/aria-v0.8.2/frontend/src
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

ts_calls, ts_events = {}, {}
for p in src.rglob("*.ts*"):
    if ".test." in p.name or p.name in ("backend.ts", "rpc.ts", "wsEvents.ts"):
        continue
    text = p.read_text()
    for m in re.finditer(r"\bbackend\.([A-Z][A-Za-z]+)\(", text):
        ts_calls.setdefault(m.group(1), set()).add(str(p.relative_to(src)))
    for m in re.finditer(r"""\bOn\(\s*["']([a-z][a-z:_-]+)["']""", text):
        ts_events.setdefault(m.group(1), set()).add(str(p.relative_to(src)))

go = "".join(p.read_text() for p in here.glob("*.go")
             if not p.name.endswith("_test.go") and not p.name.startswith("fixture"))
go_calls = set(re.findall(r"\b(?:b|bk|s\.b|e\.a|a)\.([A-Z][A-Za-z]+)\b", go))
go_events = set(re.findall(r'case\s+((?:"[a-z][a-z:_-]+",?\s*)+):', go))
go_events = {e for group in go_events for e in re.findall(r'"([^"]+)"', group)}

# Known, recorded differences: printed, not counted.
KNOWN = {
    "GetAlbums": "entityCache batches hover warms; native warms one album at a time (PARITY.md, entityCache.ts)",
}

bad = 0
for name in sorted(ts_calls):
    if name in KNOWN and name not in go_calls:
        print(f"known: {name} — {KNOWN[name]}")
        continue
    if name not in go_calls:
        print(f"call not ported: {name} — {', '.join(sorted(ts_calls[name]))}")
        bad += 1
for name in sorted(ts_events):
    if name not in go_events:
        print(f"event not handled: {name} — {', '.join(sorted(ts_events[name]))}")
        bad += 1
print(f"{len(ts_calls)} backend calls, {len(ts_events)} event topics, {bad} missing")
sys.exit(1 if bad else 0)
