import { defineConfig, devices } from "@playwright/test";

// Drives the REAL built bundle from frontend/dist, served by vite preview —
// not a dev server with HMR and un-minified modules. The thing under test
// should be the thing that ships (aria.fm-ld52).
export default defineConfig({
  testDir: "./e2e",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: 0,
  workers: process.env.CI ? 1 : undefined,
  // JUnit alongside the HTML report in CI: GitLab reads it into the MR
  // widget, so a failure names itself on the merge request instead of only
  // inside a job log nobody opens (aria.fm-m79r).
  reporter: process.env.CI
    ? [["list"], ["html", { open: "never" }], ["junit", { outputFile: "junit.xml" }]]
    : [["list"]],
  use: {
    baseURL: "http://127.0.0.1:4321",
    trace: "retain-on-failure",
    video: "retain-on-failure",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: [
    {
      // The local binary, not `bunx vite` — bunx resolves through a cache that
      // behaves differently in a clean container, and the failure mode is a
      // silent 60s timeout. --host pins the interface Playwright polls rather
      // than trusting how "localhost" resolves in the runner.
      command: "./node_modules/.bin/vite preview --port 4321 --strictPort --host 127.0.0.1",
      url: "http://127.0.0.1:4321",
      reuseExistingServer: !process.env.CI,
      timeout: 120_000,
      // Without these the server's own error is swallowed and all anyone sees
      // is "Timed out waiting 60000ms", which names the symptom and nothing else.
      stdout: "pipe",
      stderr: "pipe",
    },
    {
      // A real aria-server, because the CSP nonce exists nowhere else: vite
      // preview serves index.html verbatim, placeholder and all, and serves no
      // policy at all. Built by the caller — `go build -o build/bin/aria-server
      // ./cmd/aria-server` — so a missing binary fails loudly here rather than
      // turning the nonce spec into a skip. A spec that skips in CI reports
      // without executing, which is the thing this project has a gate against.
      command: "./build/bin/aria-server",
      // From the repo root: a dev build resolves frontend/dist relative to its
      // working directory, and Playwright would otherwise start it in
      // frontend/, where that path does not exist.
      cwd: "..",
      env: { ARIA_SERVER_ADDR: "127.0.0.1:34230" },
      url: "http://127.0.0.1:34230/health",
      reuseExistingServer: !process.env.CI,
      timeout: 60_000,
      stdout: "pipe",
      stderr: "pipe",
    },
  ],
});
