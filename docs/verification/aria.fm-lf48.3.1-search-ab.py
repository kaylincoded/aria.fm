import json, os, re, secrets, signal, socket, subprocess, sys, tempfile, time, urllib.request, statistics
S = sys.argv[1]
def port():
    s = socket.socket(); s.bind(("127.0.0.1", 0)); p = s.getsockname()[1]; s.close(); return p
def call(origin, cred, method, args):
    req = urllib.request.Request(f"{origin}/api/{method}", data=json.dumps(args).encode(),
        headers={"Content-Type": "application/json", "Authorization": "Bearer " + cred}, method="POST")
    t = time.perf_counter(); body = urllib.request.urlopen(req, timeout=60).read(); return (time.perf_counter() - t) * 1000, body
res = {"base": {"total": [], "spotify": []}, "head": {"total": [], "spotify": []}}
for rnd in range(6):
    order = ["base", "head"] if rnd % 2 == 0 else ["head", "base"]
    for b in order:
        d = tempfile.mkdtemp(dir=S); p = port(); origin = f"http://127.0.0.1:{p}"; cred = secrets.token_hex(32)
        env = dict(os.environ, XDG_CACHE_HOME=d+"/c", XDG_CONFIG_HOME=d+"/cfg", XDG_DATA_HOME=d+"/d",
                   ARIA_SERVER_ADDR=f"127.0.0.1:{p}", ARIA_API_CREDENTIAL=cred, PULSE_SINK="aria_nonexistent_sink")
        log = open(d + "/server.log", "w")
        proc = subprocess.Popen([f"{S}/{b}"], env=env, stdout=log, stderr=subprocess.STDOUT)
        try:
            for _ in range(80):
                try:
                    urllib.request.urlopen(origin + "/health", timeout=1); break
                except Exception: time.sleep(0.25)
            ms, body = call(origin, cred, "IsSignedIn", None)
            assert json.loads(body) is True, "not signed in"
            call(origin, cred, "Search", ["daft punk", ["track", "album", "artist", "playlist"], 20, 0])  # cold
            for i in range(10):
                ms, _ = call(origin, cred, "Search", ["daft punk", ["track", "album", "artist", "playlist"], 20, 0])
                res[b]["total"].append(ms)
            time.sleep(0.3)
        finally:
            proc.send_signal(signal.SIGTERM)
            try: proc.wait(10)
            except Exception: proc.kill()
            log.close()
        lines = [l for l in open(d + "/server.log") if "/v1/search" in l]
        durs = []
        for l in lines:
            m = re.search(r"\((\d+(?:\.\d+)?)(ms|s)\)", l)
            if m: durs.append(float(m.group(1)) * (1000 if m.group(2) == "s" else 1))
        res[b]["spotify"].extend(durs[1:11])  # the 10 warm calls
        print(b, rnd, "warm totals", [round(x) for x in res[b]["total"][-10:]], "spotify", [round(x) for x in durs[1:11]], flush=True)
for b in ("base", "head"):
    t, s = res[b]["total"], res[b]["spotify"]
    over = [a - c for a, c in zip(t, s)]
    print(f"{b}: n={len(t)} total median {statistics.median(t):.1f}  spotify median {statistics.median(s):.1f}  overhead median {statistics.median(over):.1f}  (spotify calls seen {len(s)})")
