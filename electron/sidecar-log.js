'use strict';

// Sidecar output capture (aria.fm-zj0k).
//
// The Go sidecar used to be spawned with stdio 'inherit'. When aria-shell is
// launched from a desktop entry (systemd --user / uwsm), fds 1 and 2 point at
// /dev/null — so the sidecar's Go panic, its aria.fm-2ve stop diagnostics and
// the librespot cdylib's env_logger output all went nowhere. Two sidecar deaths
// (2026-08-18, 2026-08-19) were therefore unroot-causable: no coredump (a Go
// panic doesn't dump core), no journal, no file.
//
// This module owns a rotated log file the shell tees the sidecar's piped
// stdout/stderr into, plus a ring buffer of the most recent lines so an
// unexpected exit can be reported with the output that preceded it.
//
// Rotation mirrors cmd/aria-server/logging_windows.go: one .1 generation,
// rotated at open only, so on-disk logs cap at roughly 2x maxBytes.
//
// Note on Windows: the release sidecar redirects its own std handles to
// %LOCALAPPDATA%\aria.fm\logs\aria-server.log at startup (setupLogging), so the
// pipe there only carries whatever is written before that redirect. On Linux and
// macOS this file is the only record of sidecar output.

const fs = require('node:fs');
const path = require('node:path');

/** Rotate-at-open threshold, matching the Go side's rotateAtBytes. */
const DEFAULT_MAX_BYTES = 10 << 20;

/** How many trailing output lines to keep for crash reports. */
const DEFAULT_TAIL_LINES = 80;

/**
 * Rotate `file` to `file.1` if it already exceeds `maxBytes`. Best-effort: a
 * failure here must never stop the sidecar from starting, so callers get a
 * boolean rather than an exception.
 *
 * @returns {boolean} true if a rotation happened.
 */
function rotateIfLarge(file, maxBytes) {
  try {
    const st = fs.statSync(file);
    if (st.size <= maxBytes) return false;
  } catch {
    return false; // no file yet (or unreadable) — nothing to rotate
  }
  try {
    fs.rmSync(`${file}.1`, { force: true });
    fs.renameSync(file, `${file}.1`);
    return true;
  } catch {
    return false;
  }
}

/**
 * Split a chunk into whole lines, carrying an unterminated trailing fragment
 * over to the next call. Returns the completed lines and the new remainder.
 *
 * @param {string} carry  leftover fragment from the previous chunk
 * @param {string} chunk  newly arrived text
 * @returns {{lines: string[], carry: string}}
 */
function splitLines(carry, chunk) {
  const parts = (carry + chunk).split(/\r?\n/);
  // The last element is either '' (chunk ended on a newline) or a fragment.
  const rest = parts.pop() ?? '';
  return { lines: parts, carry: rest };
}

/**
 * Open the sidecar log.
 *
 * @param {object} opts
 * @param {string} opts.dir           directory to write into (created if absent)
 * @param {string} [opts.name]        log filename
 * @param {number} [opts.maxBytes]    rotate-at-open threshold
 * @param {number} [opts.tailLines]   ring-buffer depth
 * @param {() => Date} [opts.clock]   injectable clock (tests)
 * @returns {{
 *   file: string,
 *   write: (text: string) => void,
 *   note: (text: string) => void,
 *   tail: () => string,
 *   close: () => void,
 * } | null} null if the log could not be opened (caller carries on unlogged).
 */
function openSidecarLog(opts) {
  const {
    dir,
    name = 'aria-sidecar.log',
    maxBytes = DEFAULT_MAX_BYTES,
    tailLines = DEFAULT_TAIL_LINES,
    clock = () => new Date(),
  } = opts;

  const file = path.join(dir, name);
  let fd;
  try {
    fs.mkdirSync(dir, { recursive: true });
    rotateIfLarge(file, maxBytes);
    fd = fs.openSync(file, 'a');
  } catch {
    return null;
  }

  /** @type {string[]} most recent output lines, oldest first. */
  const ring = [];
  let carry = '';

  // Synchronous appends, deliberately. The lines that matter most are the last
  // ones before a crash, and a buffered stream can lose those; sidecar output is
  // a handful of lines a minute, so the cost is irrelevant.
  const append = (text) => {
    try {
      fs.writeSync(fd, text);
    } catch {
      // A full disk or closed fd must not take the shell down with it.
    }
  };

  return {
    file,

    /** Record raw sidecar output verbatim, and remember its lines. */
    write(text) {
      append(text);
      const split = splitLines(carry, text);
      carry = split.carry;
      for (const line of split.lines) {
        ring.push(line);
        if (ring.length > tailLines) ring.shift();
      }
    },

    /** Record a timestamped line from the shell itself (lifecycle events). */
    note(text) {
      append(`\n[aria-shell ${clock().toISOString()}] ${text}\n`);
    },

    /** The most recent output lines, plus any unterminated fragment. */
    tail() {
      const lines = carry ? [...ring, carry] : ring;
      return lines.join('\n');
    },

    close() {
      try {
        fs.closeSync(fd);
      } catch {
        // Closing twice, or after the fd went away, is not worth reporting.
      }
    },
  };
}

module.exports = {
  DEFAULT_MAX_BYTES,
  DEFAULT_TAIL_LINES,
  openSidecarLog,
  rotateIfLarge,
  splitLines,
};
