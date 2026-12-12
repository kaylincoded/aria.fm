#!/usr/bin/env python3
"""Drive fast width resizes of the spike's window in a nested sway, over its IPC.

usage: drive.py SWAYSOCK STEP [HZ] [LOW] [HIGH] [CYCLES]

Each cycle narrows the window from HIGH to LOW px and widens it back, STEP px
per resize, one resize every 1/HZ s. With TILED=1 the window shares a row with
another and its width is set as a tiled container's (GTK offloads its frames
only there); otherwise it floats.
"""
import json
import os
import socket
import struct
import sys
import time

sock, step = sys.argv[1], int(sys.argv[2])
hz = float(sys.argv[3]) if len(sys.argv) > 3 else 180
low = int(sys.argv[4]) if len(sys.argv) > 4 else 1000
high = int(sys.argv[5]) if len(sys.argv) > 5 else 1600
cycles = int(sys.argv[6]) if len(sys.argv) > 6 else 2
tiled = os.environ.get("TILED") == "1"
app_id = os.environ.get("APP_ID", "stats-spike")
HEIGHT = 800

s = socket.socket(socket.AF_UNIX)
s.connect(sock)


def cmd(c, kind=0):
    b = c.encode()
    s.sendall(b"i3-ipc" + struct.pack("<II", len(b), kind) + b)
    hdr = b""
    while len(hdr) < 14:
        hdr += s.recv(14 - len(hdr))
    n, _ = struct.unpack("<II", hdr[6:])
    d = b""
    while len(d) < n:
        d += s.recv(n - len(d))
    return json.loads(d)


def resize(w):
    if tiled:
        return cmd(f"[app_id={app_id}] resize set width {w} px")
    return cmd(f"[app_id={app_id}] resize set {w} {HEIGHT}")


period = 1 / hz
resize(high)
time.sleep(0.5)
t = time.monotonic()
for _ in range(cycles):
    for w in list(range(high, low - 1, -step)) + list(range(low, high + 1, step)):
        resize(w)
        t += period
        d = t - time.monotonic()
        if d > 0:
            time.sleep(d)
time.sleep(0.6)
