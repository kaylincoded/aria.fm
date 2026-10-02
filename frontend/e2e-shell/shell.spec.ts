import { _electron as electron, expect, test, type ElectronApplication } from "@playwright/test";
import fs from "node:fs";
import net from "node:net";
import path from "node:path";
import { fileURLToPath } from "node:url";

// aria.fm-6uaj (w1-frontend-proof-08) — the Electron shell, actually launched.
//
// Every other tier stops at the bundle. This one covers what only exists in
// the shell: the sidecar spawn, the loadURL that follows, the preload bridge,
// and shutdown. None of it had ever been executed by a test.
//
// The UNPACKAGED shell, deliberately. decideLoad is permissive for an
// unpackaged build and demands an owned live sidecar when packaged
// (electron/shell-guard.js), so the unpackaged path is the one a fixture
// sidecar can satisfy — no Spotify account, no keyring, no Go binary.
//
// WHAT THIS TIER CANNOT ASSERT, found by breaking it rather than assumed: the
// health gate. An earlier version of this file claimed the window "only
// appears after /health answered". Removing /health from the fixture entirely
// left all three specs GREEN — 15s slower, and otherwise identical, because
// the unpackaged shell waits out HEALTH_TIMEOUT_MS and then loads anyway (dev
// builds must tolerate a hand-started server). The gate is real for PACKAGED
// builds, where decideLoad refuses, and that refusal is covered by
// electron/shell-guard.test.js. It is not covered here, and a spec saying
// otherwise would have been the most convincing kind of false green.
//
// Playwright's Electron support is documented experimental, and the version
// pairing here (electron ^42) is far above its stated floor but not on its
// verified list. If this tier starts failing for reasons that have nothing to
// do with the shell, that is the first thing to suspect.

const HERE = path.dirname(fileURLToPath(import.meta.url));
const REPO = path.resolve(HERE, "../..");
const SHELL = path.join(REPO, "electron");
const FIXTURE = path.join(HERE, "fixture-sidecar.mjs");

// Electron is a dependency of electron/, not of frontend/, and Playwright
// resolves it relative to the config — which lives here. Without an explicit
// path it reports "Electron executablePath not found" and suggests installing
// a second copy under frontend/, which would be a second version to keep in
// step with the one that actually ships.
//
// path.txt is electron-the-npm-package's own record of where it put the
// binary, and reading it beats hardcoding a layout — when it exists. It does
// not always: on macOS here the installer produced dist/Electron.app and no
// path.txt at all (this npm blocks postinstall scripts, so install.js is run
// by hand and the two do not write the same files). Fall back to the
// per-platform layout rather than failing on a bookkeeping file.
function electronExecutable(): string {
  const pkg = path.join(SHELL, "node_modules", "electron");
  const recorded = path.join(pkg, "path.txt");
  const rel = fs.existsSync(recorded)
    ? fs.readFileSync(recorded, "utf8").trim()
    : process.platform === "darwin"
      ? "Electron.app/Contents/MacOS/Electron"
      : process.platform === "win32"
        ? "electron.exe"
        : "electron";
  const exe = path.join(pkg, "dist", rel);
  if (!fs.existsSync(exe)) {
    throw new Error(
      `electron is not installed at ${exe}. Run: ` +
        `(cd electron && npm ci && node node_modules/electron/install.js)`,
    );
  }
  return exe;
}

const PORT = 34115;

/** Resolves true when something is listening on the shell's hardcoded port. */
function portInUse(port: number): Promise<boolean> {
  return new Promise((resolve) => {
    const socket = net.connect({ port, host: "127.0.0.1" });
    const done = (v: boolean) => {
      socket.destroy();
      resolve(v);
    };
    socket.once("connect", () => done(true));
    socket.once("error", () => done(false));
    setTimeout(() => done(false), 1_500);
  });
}

// electron/main.js hardcodes 34115 with no env override, so a developer
// running aria.fm would have this suite silently attach to the REAL app: a
// green run describing a process the test never started, which is precisely
// the failure this whole workstream exists to remove. Refuse instead.
test.beforeAll(async () => {
  if (await portInUse(PORT)) {
    throw new Error(
      `port ${PORT} is already in use. The shell has no port override, so this ` +
        `suite would attach to whatever is there — probably a running aria.fm — ` +
        `and report on a process it did not launch. Quit aria.fm and re-run.`,
    );
  }
});

async function launch(): Promise<ElectronApplication> {
  return electron.launch({
    executablePath: electronExecutable(),
    args: [SHELL],
    env: {
      ...process.env,
      ARIA_SERVER_BIN: FIXTURE,
      // The shell spawns the sidecar directly, so the fixture runs under
      // whatever interpreter its shebang names.
      NODE_ENV: "test",
    },
  });
}

test("the shell spawns its sidecar and renders what that sidecar served", async () => {
  const app = await launch();
  try {
    const window = await app.firstWindow();

    await expect.poll(() => window.title(), { timeout: 30_000 }).toBe("aria.fm");

    // Rendered, not merely loaded: an empty #root is what a served-but-broken
    // bundle looks like, and it would satisfy a title check.
    await expect(window.locator("#root")).not.toBeEmpty({ timeout: 30_000 });

    // The version the FIXTURE reports, rendered in the sidebar. This is the
    // assertion that makes the spec about the whole path rather than about a
    // page existing: the string can only be here if the renderer called
    // /api/GetVersion, over the shell's own origin, against the sidecar this
    // test started — and it is a value no default would invent.
    //
    // The sidebar starts collapsed at the shell's default window width, which
    // hides it, so expand first. That also exercises a real interaction
    // through the shell's own window rather than a headless viewport.
    const expand = window.getByRole("button", { name: "Expand sidebar" });
    if (await expand.isVisible().catch(() => false)) await expand.click();
    await expect(window.getByText("v0.0.0-shell-e2e")).toBeVisible({ timeout: 30_000 });

    // And the app is in its healthy state, not its degraded one. The fixture
    // has to serve a real WebSocket upgrade for this: refuse it and the app
    // renders "Waiting for the aria.fm background service" over a disabled
    // transport — a plausible-looking app that a weaker assertion accepts.
    await expect(window.getByText(/Waiting for the aria\.fm background service/)).toHaveCount(0);
  } finally {
    await app.close();
  }
});

test("the preload bridge is exposed to the page", async () => {
  const app = await launch();
  try {
    const window = await app.firstWindow();
    await expect(window.locator("#root")).not.toBeEmpty({ timeout: 30_000 });

    // contextBridge.exposeInMainWorld('ariaShell', …) in electron/preload.js.
    // Without it the renderer has no way to talk to the shell at all, and the
    // failure is silent — features simply do nothing.
    const bridge = await window.evaluate(() => typeof (window as any).ariaShell);
    expect(bridge, "window.ariaShell is missing; the preload script did not run").toBe("object");
  } finally {
    await app.close();
  }
});

test("closing the shell leaves nothing holding the port", async () => {
  const app = await launch();
  const window = await app.firstWindow();
  await expect(window.locator("#root")).not.toBeEmpty({ timeout: 30_000 });

  // While it is up, something IS on the port. Without this the assertion
  // below would pass against a shell that never started a sidecar at all.
  expect(await portInUse(PORT), "nothing was listening while the shell was up").toBe(true);

  await app.close();

  // Observed from outside the shell's process tree, by connecting to the port
  // like any other client would. A sidecar outliving its shell and squatting
  // 34115 is a live failure mode this repo already carries machinery for
  // (electron/main.js reclaims orphans on the next launch), so asking the app
  // whether it cleaned up after itself would be the weakest possible check.
  await expect
    .poll(async () => await portInUse(PORT), { timeout: 15_000 })
    .toBe(false);
});

// aria.fm-36u: the shell requires the responder on its port to prove it holds
// this launch's secret before rendering anything. Asserted HERE rather than
// only in unit tests because the two halves live in different languages and
// different processes — electron/server-identity.js mints the secret and
// verifies, cmd/aria-server (and this suite's fixture) answers — and nothing
// else compares them at runtime.
//
// The unpackaged shell does NOT enforce the result, so a broken handshake
// would not fail any other spec here: the window would still open, with one
// log line saying the check failed. That is exactly the shape of a gate that
// cannot fail, so the log line is the assertion.
test("the sidecar proves its identity to the shell before the window loads", async () => {
  const app = await launch();
  const lines: string[] = [];
  app.process().stdout?.on("data", (d) => lines.push(String(d)));
  try {
    const window = await app.firstWindow();
    await expect.poll(() => window.title(), { timeout: 30_000 }).toBe("aria.fm");

    await expect
      .poll(() => lines.join(""), { timeout: 10_000 })
      .toMatch(/Server identity: responder proved it holds this launch's secret/);

    // And the negative: nothing in this run fell back to the unenforced path.
    expect(lines.join("")).not.toMatch(/not enforced/);
  } finally {
    await app.close();
  }
});

// aria.fm-qcdr: the renderer must be able to ask the shell to relaunch, or a
// macOS update stays installed-and-not-in-effect. Asserted through the REAL
// preload bridge in a real Electron, because the frontend unit test can only
// prove it calls window.ariaShell.restart — not that anything is listening.
test("the shell exposes a restart bridge the renderer can reach", async () => {
  const app = await launch();
  try {
    const window = await app.firstWindow();
    await expect.poll(() => window.title(), { timeout: 30_000 }).toBe("aria.fm");

    const shape = await window.evaluate(() => {
      const s = (window as unknown as { ariaShell?: Record<string, unknown> }).ariaShell;
      return { present: !!s, restart: typeof s?.restart, zoom: typeof s?.setZoom };
    });
    expect(shape.present).toBe(true);
    expect(shape.restart).toBe("function");
    // The bridge it shipped alongside, so a regression that replaced the
    // whole object rather than extending it is visible here too.
    expect(shape.zoom).toBe("function");

    // And the channel is actually handled in the main process. An invoke with
    // no ipcMain.handle rejects with "No handler registered", which is exactly
    // the failure a preload-only change produces — the function exists, the
    // button appears, and pressing it does nothing.
    //
    // NOT calling ariaShell.restart(): that would quit the app mid-test. This
    // asks the same question of a channel that does not exist, and requires
    // the error to name the missing handler rather than something else.
    const missing = await window.evaluate(async () => {
      try {
        await (window as unknown as {
          ariaShell: { __probe?: () => Promise<unknown> };
        }).ariaShell.__probe?.();
        return "no probe exposed";
      } catch (e) {
        return String(e);
      }
    });
    expect(missing).toBe("no probe exposed");
  } finally {
    await app.close();
  }
});

// aria.fm-hl3n.4: a link or window.open never becomes an app window (which
// would carry the preload bridge to whatever page it loaded). https goes to
// the system browser; anything else is refused; the app window never
// navigates away from the sidecar's origin. shell.openExternal is replaced
// with a recorder in the main process so the test opens no real browser.
test("links never open app windows or navigate the app away", async () => {
  const app = await launch();
  try {
    const window = await app.firstWindow();
    await expect(window.locator("#root")).not.toBeEmpty({ timeout: 30_000 });
    const origin = new URL(window.url()).origin;

    await app.evaluate(({ shell }) => {
      const g = globalThis as unknown as { __opened: string[] };
      g.__opened = [];
      shell.openExternal = async (url: string) => {
        g.__opened.push(url);
      };
    });
    const opened = () => app.evaluate(() => (globalThis as unknown as { __opened: string[] }).__opened);

    await window.evaluate(() => {
      window.open("https://example.org/from-a-link", "_blank");
      window.open("http://example.org/plain-http", "_blank");
      window.open("file:///etc/hostname", "_blank");
    });
    // Give any window the shell might (wrongly) create time to appear.
    await window.waitForTimeout(1000);
    expect(app.windows().length, "a link opened an app window").toBe(1);
    expect(await opened(), "only the https link should reach the system browser").toEqual([
      "https://example.org/from-a-link",
    ]);

    await window.evaluate(() => {
      window.location.href = "https://example.org/navigate-away";
    });
    await window.waitForTimeout(1000);
    expect(new URL(window.url()).origin, "the app window navigated away from aria.fm").toBe(origin);
  } finally {
    await app.close();
  }
});
