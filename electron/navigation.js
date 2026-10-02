'use strict';

// Where a link or navigation may go (aria.fm-hl3n.4).
//
// The app window runs aria.fm's own UI with the preload bridge attached.
// Without a policy, Electron turns a target="_blank" link or window.open into
// a NEW app window carrying that same preload, pointed at whatever URL the
// link named — and in-window navigation can replace the UI with a remote page.
// Provider content (share links, homepages) makes such links routine, so:
//
//   - A request for a new window never creates one. An https URL is handed to
//     the system browser; anything else is refused.
//   - The app window only ever shows the sidecar's own origin. Navigation or a
//     redirect anywhere else is cancelled (an https target goes to the system
//     browser instead, so a plain link still works).

/** What to do with a URL a page asked to open in a new window. */
function newWindowDecision(rawUrl) {
  return isExternalHttps(rawUrl) ? 'open-external' : 'deny';
}

/** Whether the app window may navigate to rawUrl (same origin only). */
function mayNavigate(rawUrl, serverOrigin) {
  const target = parse(rawUrl);
  const server = parse(serverOrigin);
  return Boolean(target && server && target.origin === server.origin);
}

/** https, a host name, no credentials: safe to give to the system browser. */
function isExternalHttps(rawUrl) {
  const u = parse(rawUrl);
  if (!u || u.protocol !== 'https:' || u.username || u.password) return false;
  const host = u.hostname.toLowerCase();
  if (!host || host === 'localhost' || host.endsWith('.localhost')) return false;
  // An IP literal (IPv4, or bracketed IPv6) isn't a public site a listener
  // meant to visit; refuse it rather than open it.
  if (/^\d{1,3}(\.\d{1,3}){3}$/.test(host) || host.startsWith('[')) return false;
  return true;
}

function parse(raw) {
  if (typeof raw !== 'string' || raw === '') return null;
  try {
    return new URL(raw);
  } catch {
    return null;
  }
}

module.exports = { newWindowDecision, mayNavigate, isExternalHttps };
