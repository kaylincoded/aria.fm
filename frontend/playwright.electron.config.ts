import { defineConfig } from "@playwright/test";

// The Electron shell tier (aria.fm-6uaj). Kept apart from playwright.config.ts,
// whose web servers would race the shell's own sidecar for :34115. Single
// worker because that port is hardcoded, so two shells cannot run at once.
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
