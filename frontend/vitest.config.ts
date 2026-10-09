import { defineConfig, mergeConfig } from "vitest/config";
import viteConfig from "./vite.config";

// Extends the real vite.config.ts so the unit tier resolves imports (the "@/"
// alias in particular) exactly the way the app build does (aria.fm-7vkz).
export default mergeConfig(
  viteConfig,
  defineConfig({
    test: {
      // "node", not a DOM environment: jsdom pulls in undici, which crashes on
      // the Node in CI's golang:1.26-trixie image (new CacheStorage). A spec
      // that needs a DOM should opt in per file with a
      // // @vitest-environment comment that runs on CI's Node.
      environment: "node",
      include: ["src/**/*.test.ts", "src/**/*.test.tsx"],
      // Make an empty or skipped suite fail loudly.
      passWithNoTests: false,
      reporters: ["default"],
    },
  }),
);
