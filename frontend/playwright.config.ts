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
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }]] : [["list"]],
  use: {
    baseURL: "http://127.0.0.1:4321",
    trace: "retain-on-failure",
    video: "retain-on-failure",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: {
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
});
