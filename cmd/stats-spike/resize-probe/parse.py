#!/usr/bin/env python3
"""Measure how the spike's buffers follow its window's size during resizes.

usage: parse.py LOG [HZ]     prints one JSON line of metrics

LOG is the spike's stderr with WAYLAND_DEBUG=1 (and, with the mygo fork,
MYGO_TRACE_RESIZE=1). HZ is the refresh the latencies are counted in frames of.
Everything is counted from the first resize step on (the window's mapping is
left out).

  configures                 xdg_toplevel.configure of a new size
  commits                    commits of the main surface with a buffer
  mismatched_commits         of those, ones whose buffer is not the size of the
                             configure acked last (what a compositor stretches)
  skipped_sizes              configures superseded before a commit had their size
  max/p50_latency_ms         configure -> first main commit of that size or a
                             later one (max_latency_frames: in frames of HZ)
  sub_commits                commits of subsurfaces with a buffer (GTK offload)
  sub_commits_during_resize  of those, between the first and last configure
  offload_content_ne_window  main commits while an offloaded buffer of another
                             size than the window's showed
  stale_texture_paints       GTK paints of the widget with a frame of another
                             size than the widget (trace)
  deferred                   GPU frames that drew nothing, every buffer held
  frame_ms_p50/p95           widget allocated -> main commit (client time)
"""
import json
import re
import sys

log = sys.argv[1]
hz = float(sys.argv[2]) if len(sys.argv) > 2 else 180
frame_ms = 1000 / hz
ts_re = re.compile(r'^\[(\d+):(\d+):(\d+\.\d+)\]')


def ts(line):
    m = ts_re.match(line)
    if not m:
        return None
    h, mi, s = m.groups()
    return (int(h) * 3600 + int(mi) * 60 + float(s)) * 1000


def pct(xs, p):
    xs = sorted(xs)
    return round(xs[min(int(len(xs) * p), len(xs) - 1)], 2) if xs else None


main = toplevel = xsurf = None
subs, sub_cached, params, bufs = set(), {}, {}, {}
attached, pending, viewports, vpdest = {}, {}, {}, {}
serial_size, last_conf, acked = {}, None, None
confs, commits, sub_commits, sub_vs_main = [], [], [], []
second_conf = [None]
snap = dict(n=0, stale=0)
pend_snap = None
deferred = 0
alloc_t, nalloc, proc_ms = None, 0, []

for line in open(log, errors='replace'):
    t = ts(line)
    if t is None:
        continue
    if ' MYGO ' in line:
        msg = line.split(' MYGO ', 1)[1].strip()
        if msg.startswith('snapshot widget'):
            if pend_snap:
                snap['stale'] += pend_snap[0] != pend_snap[1]
            m = re.match(r'snapshot widget (\d+)x(\d+) texture (\d+)x(\d+)', msg)
            snap['n'] += 1
            pend_snap = [(int(m[1]), int(m[2])), (int(m[3]), int(m[4]))]
        elif msg.startswith('snapshot-draw end') and pend_snap:
            m = re.search(r'(\d+)x(\d+)', msg)
            pend_snap[1] = (int(m[1]), int(m[2]))
        elif msg.startswith('allocate'):
            nalloc += 1
            alloc_t = t if nalloc > 1 else None
        elif msg.startswith('deferred'):
            deferred += 1
        continue
    if main is None:
        m = re.search(r'get_xdg_surface\(new id xdg_surface#(\d+), wl_surface#(\d+)\)', line)
        if m:
            xsurf, main = m[1], m[2]
        continue
    m = re.search(r'get_toplevel\(new id xdg_toplevel#(\d+)\)', line)
    if m:
        toplevel = m[1]
    m = re.search(r'get_subsurface\(new id wl_subsurface#\d+, wl_surface#(\d+), wl_surface#\d+\)', line)
    if m:
        subs.add(m[1])
    m = re.search(r'get_viewport\(new id wp_viewport#(\d+), wl_surface#(\d+)\)', line)
    if m:
        viewports[m[1]] = m[2]
    m = re.search(r'wp_viewport#(\d+)\.set_destination\((-?\d+), (-?\d+)\)', line)
    if m and m[1] in viewports:
        vpdest[viewports[m[1]]] = (int(m[2]), int(m[3]))
    m = (re.search(r'create_immed\(new id wl_buffer#(\d+), (\d+), (\d+),', line) or
         re.search(r'create_buffer\(new id wl_buffer#(\d+), \d+, (\d+), (\d+),', line))
    if m:
        bufs[m[1]] = (int(m[2]), int(m[3]))
    m = re.search(r'-> zwp_linux_buffer_params_v1#(\d+)\.create\((\d+), (\d+),', line)
    if m:
        params[m[1]] = (int(m[2]), int(m[3]))
    m = re.search(r'zwp_linux_buffer_params_v1#(\d+)\.created\(new id wl_buffer#(\d+)\)', line)
    if m and m[1] in params:
        bufs[m[2]] = params[m[1]]
    m = re.search(r'-> wl_surface#(\d+)\.attach\((?:wl_buffer#(\d+)|nil)', line)
    if m:
        pending[m[1]] = bufs.get(m[2]) if m[2] else None
    if toplevel:
        m = re.search(r'xdg_toplevel#%s\.configure\((\d+), (\d+)' % toplevel, line)
        if m:
            last_conf = (int(m[1]), int(m[2]))
    m = re.search(r'xdg_surface#%s\.configure\((\d+)\)' % xsurf, line)
    if m and '->' not in line and last_conf:
        serial_size[m[1]] = last_conf
        if last_conf != (0, 0) and (not confs or confs[-1][1] != last_conf):
            confs.append((t, last_conf))
            if len(confs) == 2:
                second_conf[0] = t
    m = re.search(r'-> xdg_surface#%s\.ack_configure\((\d+)\)' % xsurf, line)
    if m and serial_size.get(m[1], (0, 0)) != (0, 0):
        acked = serial_size[m[1]]
    m = re.search(r'-> wl_surface#(\d+)\.commit\(\)', line)
    if m:
        s = m[1]
        if s in pending:
            attached[s] = pending.pop(s)
        if s in subs:
            sub_cached[s] = attached.get(s)
            if attached.get(s):
                sub_commits.append((t, s, attached[s], vpdest.get(s)))
        if s == main and alloc_t is not None:
            proc_ms.append(t - alloc_t)
            alloc_t = None
        if s == main and attached.get(s) and acked:
            commits.append((t, attached[s], acked))
            if second_conf[0] is not None and t >= second_conf[0]:
                for sb in sub_cached.values():
                    if sb and sb != attached[s]:
                        sub_vs_main.append((t, sb, attached[s]))
if pend_snap:
    snap['stale'] += pend_snap[0] != pend_snap[1]

start = confs[1][0] if len(confs) > 1 else 0
end = confs[-1][0] if confs else 0
lat, skipped = [], 0
for i, (tc, size) in enumerate(confs):
    if tc < start:
        continue
    later = {sz for _, sz in confs[i:]}
    nxt = confs[i + 1][0] if i + 1 < len(confs) else float('inf')
    hit = next((c for c in commits if c[0] >= tc and c[1] in later), None)
    exact = next((c for c in commits if c[0] >= tc and c[1] == size), None)
    if exact is None or exact[0] > nxt:
        skipped += 1
    if hit:
        lat.append(hit[0] - tc)

print(json.dumps(dict(
    configures=len([c for c in confs if c[0] >= start]),
    commits=len([c for c in commits if c[0] >= start]),
    mismatched_commits=len([c for c in commits if c[0] >= start and c[1] != c[2]]),
    skipped_sizes=skipped,
    max_latency_ms=round(max(lat), 2) if lat else None,
    max_latency_frames=round(max(lat) / frame_ms, 2) if lat else None,
    p50_latency_ms=pct(lat, .5),
    sub_commits=len(sub_commits),
    sub_commits_during_resize=len([c for c in sub_commits if start <= c[0] <= end]),
    offload_content_ne_window=len(sub_vs_main),
    stale_texture_paints=snap['stale'],
    snapshots=snap['n'],
    deferred=deferred,
    frame_ms_p50=pct(proc_ms, .5),
    frame_ms_p95=pct(proc_ms, .95),
)))
