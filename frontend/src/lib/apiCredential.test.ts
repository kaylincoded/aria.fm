import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { apiCredential, resetApiCredentialForTests } from "./apiCredential";
import { rpc } from "./rpc";

const CRED = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef";

type ShellWindow = { ariaShell?: { apiCredential?: () => Promise<string | null> } };

// Unit tests run in Node with no DOM on purpose (see vitest.config.ts: jsdom
// crashes on CI's Node). apiCredential touches exactly window.location,
// history.replaceState and sessionStorage, so those are faked here.
function installFakeBrowser(): void {
  const loc = new URL("http://127.0.0.1:34115/");
  const store = new Map<string, string>();
  const location = {
    get hash() { return loc.hash; },
    get pathname() { return loc.pathname; },
    get search() { return loc.search; },
    get href() { return loc.href; },
  };
  const history = {
    state: null as unknown,
    replaceState(_state: unknown, _title: string, url: string) {
      const next = new URL(url, loc);
      loc.pathname = next.pathname;
      loc.search = next.search;
      loc.hash = next.hash;
    },
  };
  vi.stubGlobal("window", { location });
  vi.stubGlobal("history", history);
  vi.stubGlobal("sessionStorage", {
    getItem: (k: string) => store.get(k) ?? null,
    setItem: (k: string, v: string) => void store.set(k, v),
    clear: () => store.clear(),
  });
}

beforeEach(() => {
  installFakeBrowser();
  resetApiCredentialForTests();
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("apiCredential (aria.fm-hl3n.6)", () => {
  it("asks the Electron shell when there is one", async () => {
    (window as unknown as ShellWindow).ariaShell = { apiCredential: async () => CRED };
    expect(await apiCredential()).toBe(CRED);
  });

  it("gets nothing when the shell refuses this frame", async () => {
    (window as unknown as ShellWindow).ariaShell = { apiCredential: async () => null };
    expect(await apiCredential()).toBe("");
  });

  it("reads the fragment, strips it from the address bar, keeps other fragment params", async () => {
    history.replaceState(null, "", `/library?x=1#credential=${CRED}&tab=albums`);
    expect(await apiCredential()).toBe(CRED);
    expect(window.location.hash).toBe("#tab=albums");
    expect(window.location.search).toBe("?x=1");
    expect(window.location.href).not.toContain(CRED);
  });

  it("survives a reload through sessionStorage", async () => {
    history.replaceState(null, "", `/#credential=${CRED}`);
    await apiCredential();
    resetApiCredentialForTests(); // a reload: module state is gone, the fragment too
    expect(window.location.hash).toBe("");
    expect(await apiCredential()).toBe(CRED);
  });

  it("is empty when nothing provides one", async () => {
    expect(await apiCredential()).toBe("");
  });
});

describe("rpc sends the credential and names a 401", () => {
  it("attaches the bearer token", async () => {
    (window as unknown as ShellWindow).ariaShell = { apiCredential: async () => CRED };
    const fetchMock = vi.fn(async () => new Response(JSON.stringify("ok"), { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);
    await rpc("GetVersion");
    const init = (fetchMock.mock.calls[0] as unknown as [string, RequestInit])[1];
    expect((init.headers as Record<string, string>).Authorization).toBe(`Bearer ${CRED}`);
  });

  it("explains a missing credential instead of a bare status", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response("{}", { status: 401 })));
    await expect(rpc("GetVersion")).rejects.toThrow(/no credential/i);
  });

  it("explains a rejected credential", async () => {
    (window as unknown as ShellWindow).ariaShell = { apiCredential: async () => CRED };
    vi.stubGlobal("fetch", vi.fn(async () => new Response("{}", { status: 401 })));
    await expect(rpc("GetVersion")).rejects.toThrow(/didn't accept/i);
  });
});
