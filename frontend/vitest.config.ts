import { defineConfig, mergeConfig } from "vitest/config";
import viteConfig from "./vite.config";

// Extends the real vite.config.ts rather than restating it, so the unit tier
// resolves imports — the "@/" alias in particular — exactly the way the app
// build does. A test suite with its own resolution rules can pass against
// modules the app would never load (aria.fm-7vkz).
export default mergeConfig(
  viteConfig,
  defineConfig({
    test: {
      environment: "jsdom",
      include: ["src/**/*.test.ts", "src/**/*.test.tsx"],
      // A spec that is present but not executed is the failure mode this
      // project already has a gate for; make skipping loud here too.
      passWithNoTests: false,
      reporters: ["default"],
    },
  }),
);
