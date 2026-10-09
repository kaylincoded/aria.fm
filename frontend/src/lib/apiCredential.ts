// The per-launch API credential (aria.fm-hl3n.6). Every /api call carries it
// as a bearer token and the event socket offers it as a subprotocol; without
// it, any local process could drive the app.
//
// Where it comes from:
//   - Electron shell: window.ariaShell.apiCredential() over IPC, answered only
//     for frames on the sidecar's own origin.
//   - A browser against a hand-started server: the #credential=… fragment of
//     the URL the server prints. Fragments never reach a server, so it stays
//     out of access logs. It's moved into sessionStorage and stripped from the
//     address bar on first read, so a reload works and a screenshot doesn't
//     leak it.
//
// Never fetched over HTTP: anything the server serves, any local process
// could fetch too.

const STORAGE_KEY = "aria.fm.apiCredential";
const FRAGMENT_KEY = "credential";

/** The subprotocol the server selects; mirrors internal/apicred.Protocol. */
export const WS_PROTOCOL = "aria.fm.v1";
/** Prefix of the subprotocol carrying the credential (apicred.ProtocolPrefix). */
export const WS_CREDENTIAL_PREFIX = "aria.fm.credential.";

interface CredentialShell {
  apiCredential?: () => Promise<string | null>;
}

let cached: Promise<string> | null = null;

/** The credential, or "" when this page has no way to learn it. */
export function apiCredential(): Promise<string> {
  cached ??= resolve();
  return cached;
}

/** Test seam: forget the cached value. */
export function resetApiCredentialForTests(): void {
  cached = null;
}

async function resolve(): Promise<string> {
  const shell = (window as unknown as { ariaShell?: CredentialShell }).ariaShell;
  if (shell?.apiCredential) {
    try {
      return (await shell.apiCredential()) ?? "";
    } catch {
      return "";
    }
  }
  return fromFragment() ?? fromSession() ?? "";
}

function fromFragment(): string | null {
  const hash = window.location.hash.replace(/^#/, "");
  if (!hash) return null;
  const params = new URLSearchParams(hash);
  const value = params.get(FRAGMENT_KEY);
  if (!value) return null;
  params.delete(FRAGMENT_KEY);
  const rest = params.toString();
  try {
    sessionStorage.setItem(STORAGE_KEY, value);
  } catch {
    // Storage blocked: the credential still works for this page load.
  }
  history.replaceState(
    history.state,
    "",
    window.location.pathname + window.location.search + (rest ? `#${rest}` : ""),
  );
  return value;
}

function fromSession(): string | null {
  try {
    return sessionStorage.getItem(STORAGE_KEY);
  } catch {
    return null;
  }
}

// A credential link pasted into an open tab only changes the fragment, which
// doesn't reload, and this page has already settled on "no credential".
// Store the new one and reload.
if (typeof window !== "undefined" && typeof window.addEventListener === "function") {
  window.addEventListener("hashchange", () => {
    if (new URLSearchParams(window.location.hash.replace(/^#/, "")).has(FRAGMENT_KEY)) {
      fromFragment();
      window.location.reload();
    }
  });
}
