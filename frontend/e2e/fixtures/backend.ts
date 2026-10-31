import type { Page, Route } from "@playwright/test";

// The fixture backend. Every POST /api/<Method> the app makes is answered from
// here, and /ws is a mocked socket — so a scenario needs no Go process, no
// Spotify account, and no network.
//
// This tier proves the renderer given these frames, not that Go sends them;
// the frontend/Go seam is checked by name in cmd/aria-server's surface tests.
// Nothing here may be described as satisfying contract C-1 (aria.fm-ld52).

export type ApiHandlers = Record<string, unknown | ((args: unknown[]) => unknown)>;

export interface FixtureLog {
  /** Every /api method the page called, in order. */
  calls: string[];
  /** Any request that left localhost. Must stay empty. */
  offHost: string[];
}

/** The state a signed-in app expects from its mount-time reads. */
export const signedInDefaults: ApiHandlers = {
  GetVersion: "0.0.0-e2e",
  IsSignedIn: true,
  GetSessionState: { state: "connected", attempt: 0, next_retry_ms: 0 },
  // These two are shaped after pkg/types, not guessed: a fixture whose field
  // names miss reads as a working panel with nothing in it (aria.fm-0sks).
  GetCacheStats: {
    enabled: true,
    used_bytes: 0,
    file_count: 0,
    limit_bytes: 8 * 1024 * 1024 * 1024,
    path: "/tmp/aria-e2e/cache",
    // parts is not optional in pkg/types.CacheStats (aria.fm-5eld).
    parts: [
      { name: "audio", used_bytes: 0, file_count: 0, limit_bytes: 8 * 1024 * 1024 * 1024 },
      { name: "images", used_bytes: 0, file_count: 0, limit_bytes: 256 * 1024 * 1024 },
      { name: "metadata", used_bytes: 0, file_count: 0, limit_bytes: 0 },
    ],
  },
  GetSettings: {
    cache: { audio_limit_bytes: 8 * 1024 * 1024 * 1024 },
    // "" means follow the Spotify account; the union is "" | "off" | "on".
    playback: { autoplay: "" },
    update: { auto_check: false, whats_new_auto_show: true },
    ui: { hotkey_hints: "hold" },
  },
  // A self-updating install on stable (aria.fm-pekr.3).
  GetUpdateChannel: "stable",
  GetInstallSource: { manager: "", package: "", channel: "stable", other_package: "", switch_command: "" },
  PendingWhatsNew: null,
  GetPlaybackState: null,
  GetQueue: null,
};

/**
 * The API credential this harness hands the page (aria.fm-hl3n.6). The
 * fixture refuses calls without it, as the server does, so every spec also
 * proves the UI sends it.
 */
export const FIXTURE_CREDENTIAL = "e2e0".repeat(16);

export async function installBackend(
  page: Page,
  handlers: ApiHandlers = {},
): Promise<FixtureLog> {
  const merged: ApiHandlers = { ...signedInDefaults, ...handlers };
  const log: FixtureLog = { calls: [], offHost: [] };

  // Seed the credential where the #credential= link stores it, before any
  // page script runs. Not a fake window.ariaShell: its presence switches other
  // behavior (zoom, restart) and would change what these specs exercise.
  await page.addInitScript((cred) => {
    try {
      sessionStorage.setItem("aria.fm.apiCredential", cred);
    } catch {
      /* storage blocked: the spec will see the credential screen and fail */
    }
  }, FIXTURE_CREDENTIAL);

  // Anything not on localhost is a call escaping the harness: record and
  // refuse it so the suite never depends on the internet.
  await page.route("**/*", async (route: Route) => {
    const url = new URL(route.request().url());
    if (url.hostname !== "127.0.0.1" && url.hostname !== "localhost") {
      log.offHost.push(url.toString());
      return route.abort();
    }
    return route.fallback();
  });

  await page.route("**/api/*", async (route: Route) => {
    const name = new URL(route.request().url()).pathname.split("/").pop() ?? "";
    log.calls.push(name);

    // Like the real server: no credential, no answer.
    if (route.request().headers()["authorization"] !== `Bearer ${FIXTURE_CREDENTIAL}`) {
      return route.fulfill({
        status: 401,
        contentType: "application/json",
        body: JSON.stringify({ error: `fixture: ${name} called without the api credential`, code: "api_credential" }),
      });
    }

    if (!(name in merged)) {
      // Answering 200 with null would let a scenario pass over a hole in the
      // fixture.
      return route.fulfill({
        status: 501,
        contentType: "application/json",
        body: JSON.stringify({ error: `fixture has no handler for ${name}` }),
      });
    }

    const entry = merged[name];
    let args: unknown[] = [];
    try {
      args = JSON.parse(route.request().postData() ?? "[]");
    } catch {
      /* a method with no args */
    }
    const value = typeof entry === "function" ? (entry as (a: unknown[]) => unknown)(args) : entry;

    return route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify(value ?? null),
    });
  });

  return log;
}

/** A handle for pushing events at the page the way the Go hub would. */
export interface SocketHandle {
  emit(event: string, data: unknown): Promise<void>;
  close(): Promise<void>;
}

export async function installSocket(page: Page): Promise<SocketHandle> {
  let server: { send(data: string): void; close(): void } | null = null;

  await page.routeWebSocket("**/ws", (ws) => {
    server = {
      send: (d: string) => ws.send(d),
      close: () => ws.close(),
    };
    // The app subscribes lazily on first Events.On, and never sends anything
    // the backend must answer, so there is nothing to reply to here.
  });

  const waitForSocket = async () => {
    for (let i = 0; i < 60 && !server; i++) {
      await page.waitForTimeout(50);
    }
    if (!server) throw new Error("the page never opened /ws");
  };

  return {
    async emit(event, data) {
      await waitForSocket();
      // The wire shape is { event, data } — see lib/wsEvents.ts.
      server!.send(JSON.stringify({ event, data }));
    },
    async close() {
      await waitForSocket();
      server!.close();
    },
  };
}
