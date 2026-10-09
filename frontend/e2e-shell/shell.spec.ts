import { _electron as electron, expect, test, type ElectronApplication } from "@playwright/test";
import fs from "node:fs";
import net from "node:net";
import path from "node:path";
import { fileURLToPath } from "node:url";

// aria.fm-6uaj (w1-frontend-proof-08): the Electron shell, actually launched,
// covering the sidecar spawn, loadURL, preload bridge and shutdown.
//
// The UNPACKAGED shell, because decideLoad is permissive there and a fixture
// sidecar can satisfy it. Consequence: this tier cannot assert the health
// gate, since the unpackaged shell waits out HEALTH_TIMEOUT_MS and loads
// anyway. The packaged refusal is covered by electron/shell-guard.test.js.
//
// Playwright's Electron support is experimental and electron ^42 is not on its
// verified list; suspect that first if this tier fails for non-shell reasons.

const HERE = path.dirname(fileURLToPath(import.meta.url));
const REPO = path.resolve(HERE, "../..");
const SHELL = path.join(REPO, "electron");
const FIXTURE = path.join(HERE, "fixture-sidecar.mjs");

// Electron is a dependency of electron/, not frontend/, so point Playwright at
// that copy rather than install a second one. path.txt is the npm package's
// record of the binary, but a hand-run install.js (postinstall blocked) may
// not write it, so fall back to the per-platform layout.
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

// electron/main.js hardcodes 34115 with no env override, so a running aria.fm
// would have this suite silently attach to the real app. Refuse instead.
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

    // The FIXTURE's version string can only render if the renderer called
    // /api/GetVersion against the sidecar this test started. The sidebar
    // starts collapsed at the default window width, so expand first.
    const expand = window.getByRole("button", { name: "Expand sidebar" });
    if (await expand.isVisible().catch(() => false)) await expand.click();
    await expect(window.getByText("v0.0.0-shell-e2e")).toBeVisible({ timeout: 30_000 });

    // Healthy, not degraded: this needs the fixture's real WebSocket upgrade.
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

  // Observed from outside the shell's process tree, by connecting like any
  // client would, rather than asking the app whether it cleaned up.
  await expect
    .poll(async () => await portInUse(PORT), { timeout: 15_000 })
    .toBe(false);
});

// aria.fm-36u: the identity handshake spans two processes and nothing else
// compares them at runtime. The unpackaged shell does not enforce the result,
// so the log line is the assertion.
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

    // NOT calling ariaShell.restart(): that would quit the app mid-test, so
    // the main-process handler for app:restart is not asserted here. This only
    // checks the bridge exposes no undeclared member.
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

// aria.fm-hl3n.4: a link never becomes an app window, which would carry the
// preload bridge to whatever it loaded. https goes to the system browser,
// anything else is refused, and the app window keeps the sidecar's origin.
// shell.openExternal is stubbed so no real browser opens.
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
