'use strict';

// Pure helpers for reclaiming an orphaned aria-server that still holds the
// app's port after an unclean shutdown — e.g. the shell was SIGKILLed / OOM-
// killed / lost power and its child sidecar outlived it, leaving :34115 bound.
// The next launch's own sidecar then can't bind and dies, and the load guard
// (shell-guard.js) fails closed, bricking the app until the user manually kills
// the orphan. See main.js `reclaimOrphanSidecar()` for the orchestration.
//
// Security note (aria.fm-9d8): reclaiming is safe because the shell holds the
// single-instance lock, so any aria-server on our port is necessarily an orphan
// of ours — never a concurrent legitimate instance. We still only ever KILL a
// process whose executable is our sidecar binary, and we never RENDER a page
// from a process we didn't spawn (that stronger guarantee stays in shell-guard).
//
// These functions are pure — parsing kernel/tool output and deciding identity
// are where the bugs hide, so they are unit-tested without a live process.

// listeningInodesForPort parses the socket inodes of LISTEN sockets bound to
// `port` out of the contents of /proc/net/tcp (or /proc/net/tcp6) on Linux.
// Each line is one socket; the local address is "<hex ip>:<hex port>" and a
// listening socket has state 0A. The caller maps the returned inodes to PIDs by
// scanning /proc/<pid>/fd for "socket:[<inode>]" symlinks. Inodes are returned
// as strings so they compare directly against those link targets.
function listeningInodesForPort(procNetTcp, port) {
  const wantHexPort = port.toString(16).toUpperCase().padStart(4, '0');
  const inodes = [];
  const lines = procNetTcp.split('\n');
  for (let i = 1; i < lines.length; i++) {
    // header row is index 0
    const f = lines[i].trim().split(/\s+/);
    if (f.length < 10) continue;
    const state = f[3]; // 0A == TCP_LISTEN
    if (state !== '0A') continue;
    const hexPort = (f[1].split(':')[1] || '').toUpperCase();
    if (hexPort !== wantHexPort) continue;
    inodes.push(f[9]);
  }
  return inodes;
}

// exeIsOurSidecar decides whether an executable path refers to our sidecar
// binary. We match on the basename only, deliberately:
//   - a packaged AppImage mounts the sidecar under a per-run /tmp/.mount_*
//     path, so the absolute path differs every launch;
//   - a binary replaced on disk (e.g. by an update) reads back as
//     "<path> (deleted)".
// Basename identity is the bar for the KILL decision — a same-user process
// merely *named* aria-server already has code-exec as the user, and we never
// render a page from a process we didn't spawn regardless.
function exeIsOurSidecar(exePath, sidecarBasename) {
  if (!exePath) return false;
  const cleaned = exePath.replace(/ \(deleted\)$/, '');
  const base = cleaned.split('/').pop().split('\\').pop();
  return base === sidecarBasename;
}

// pidsFromLsof parses PIDs from `lsof -nP -iTCP:<port> -sTCP:LISTEN -t` output
// (one PID per line) — used on macOS, which has no /proc.
function pidsFromLsof(out) {
  return out
    .split('\n')
    .map((l) => Number(l.trim()))
    .filter((n) => Number.isInteger(n) && n > 0);
}

// pidsFromNetstat parses listening PIDs for `port` from Windows
// `netstat -ano -p tcp` output. Rows look like:
//   "  TCP    127.0.0.1:34115    0.0.0.0:0    LISTENING    1234"
function pidsFromNetstat(out, port) {
  const pids = new Set();
  for (const line of out.split('\n')) {
    const f = line.trim().split(/\s+/);
    if (f.length < 5 || f[0] !== 'TCP' || f[3] !== 'LISTENING') continue;
    if (!f[1].endsWith(`:${port}`)) continue;
    const pid = Number(f[4]);
    if (Number.isInteger(pid) && pid > 0) pids.add(pid);
  }
  return [...pids];
}

module.exports = { listeningInodesForPort, exeIsOurSidecar, pidsFromLsof, pidsFromNetstat };
