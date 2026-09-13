import { defineConfig } from "@playwright/test";

// The Electron shell tier, in its own config (aria.fm-6uaj).
//
// Separate from playwright.config.ts because that one starts two web servers
// every run — vite preview and a real aria-server — and this tier needs
// neither: the shell spawns its own fixture sidecar on the port it hardcodes.
// Sharing a config would mean a browser-tier server racing the shell for
// :34115 and a spec failing for a reason that has nothing to do with Electron.
//
// Serial, single worker: the shell's port is hardcoded, so two shells cannot
// run at once. That is a property of the app, not a choice here.
export default defineConfig({
  testDir: "./e2e-shell",
  fullyParallel: false,
  workers: 1,
  forbidOnly: !!process.env.CI,
  retries: 0,
  // Electron launch plus a health gate is slower than a page load; the
  // per-assertion timeouts in the spec are what actually bound a hang.
  timeout: 90_000,
  reporter: process.env.CI
    ? [["list"], ["junit", { outputFile: "junit-shell.xml" }]]
    : [["list"]],
  use: {
    trace: "retain-on-failure",
  },
});
