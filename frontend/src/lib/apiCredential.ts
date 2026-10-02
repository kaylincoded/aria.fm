// The per-launch API credential (aria.fm-hl3n.6). Every /api call carries it
// as a bearer token and the event socket offers it as a subprotocol; the
// server refuses anything without it, because otherwise any local process
// could drive the app.
//
// Where it comes from:
//   - In the Electron shell: window.ariaShell.apiCredential(), over IPC. The
//     shell only answers frames on the sidecar's own origin.
//   - In a browser against a hand-started server: the #credential=… fragment
//     of the URL the server prints on startup. Fragments never reach a server,
//     so the value doesn't land in any access log. It's moved into
//     sessionStorage and stripped from the address bar on first read, so a
//     reload keeps working and a screenshot doesn't leak it.
//
// It's never fetched over HTTP: anything the server would serve, any local
// process could fetch too.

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

// A credential link pasted into a tab that's already open only changes the
// fragment, which doesn't reload the page — and by then this page has
// settled on "no credential". Store the new one and reload, so the app
// starts from the same path a fresh load takes.
if (typeof window !== "undefined" && typeof window.addEventListener === "function") {
  window.addEventListener("hashchange", () => {
    if (new URLSearchParams(window.location.hash.replace(/^#/, "")).has(FRAGMENT_KEY)) {
      fromFragment();
      window.location.reload();
    }
  });
}
