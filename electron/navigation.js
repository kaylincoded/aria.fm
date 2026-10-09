'use strict';

// Where a link or navigation may go (aria.fm-hl3n.4). By default Electron
// opens a target="_blank" link as a new app window carrying the preload
// bridge, so a new-window request never creates one: https goes to the system
// browser, anything else is refused. The app window only shows the sidecar's
// own origin; navigation anywhere else is cancelled (https again goes to the
// system browser).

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
