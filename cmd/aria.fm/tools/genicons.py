import re, os, sys, json
src = sys.argv[1]; L = sys.argv[2]; out = sys.argv[3]
names = set()
for root, _, files in os.walk(src):
    for f in files:
        if not f.endswith(('.ts', '.tsx')): continue
        t = open(os.path.join(root, f)).read()
        for m in re.finditer(r'import\s*\{([^}]*)\}\s*from\s*"lucide-react"', t, re.S):
            for part in m.group(1).split(','):
                part = part.strip()
                if not part or part.startswith('type '): continue
                names.add(part.split(' as ')[0].strip())
def kebab(n):
    n = n.removesuffix('Icon')
    s = re.sub(r'(?<=[a-z0-9])([A-Z])', r'-\1', n)
    s = re.sub(r'(?<=[A-Z])([A-Z][a-z])', r'-\1', s)
    s = re.sub(r'(?<=[A-Za-z])([0-9])', r'-\1', s)
    return s.lower()
aliases = {}
for f in os.listdir(L):
    if f.endswith('.mjs') and not f.endswith('.map'):
        aliases[f[:-4]] = f
body = {}
missing = []
for n in sorted(names):
    k = kebab(n)
    parts = k.split('-'); cands = [k, k.replace('-2', '2'), '-'.join(parts[1:] + parts[:1])]
    path = next((os.path.join(L, c + '.mjs') for c in cands if os.path.exists(os.path.join(L, c + '.mjs'))), None)
    if not path:
        missing.append((n, k)); continue
    t = open(path).read()
    t = open(os.path.realpath(path)).read()
    m = re.search(r'__iconNode = (\[.*?\]);', t, re.S)
    hops = 0
    while not m and hops < 3:
        ref = re.search(r"from '\./([\w-]+)\.mjs'", t) or re.search(r'from "\./([\w-]+)\.mjs"', t)
        if not ref: break
        t = open(os.path.join(L, ref.group(1) + '.mjs')).read()
        m = re.search(r'__iconNode = (\[.*?\]);', t, re.S); hops += 1
    if not m:
        missing.append((n, k, 'alias')); continue
    nodes = re.findall(r'\[\s*"(\w+)",\s*\{(.*?)\}\s*\]', m.group(1), re.S)
    els = []
    for tag, attrs in nodes:
        kv = re.findall(r'(\w+):\s*"([^"]*)"', attrs)
        els.append('<%s %s/>' % (tag, ' '.join('%s="%s"' % (a, v) for a, v in kv if a != 'key')))
    body[k] = ''.join(els)
with open(out, 'w') as o:
    o.write('// Code generated from lucide-react (ISC) by the frontend\'s imports; DO NOT EDIT.\n\npackage main\n\n')
    o.write('// lucideGen is every lucide glyph frontend/src imports, by kebab name.\nvar lucideGen = map[string]string{\n')
    for k in sorted(body):
        o.write('\t%s: `%s`,\n' % (json.dumps(k), body[k]))
    o.write('}\n')
print(len(body), 'icons; missing:', missing)
