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
      // "node", not a DOM environment. The pure lib modules under test do not
      // touch the DOM, and jsdom pulls in undici, which crashes on the Node
      // that CI's golang:1.26-trixie image ships (new CacheStorage ->
      // undici/lib/web/cache/cachestorage.js). That failure was invisible
      // locally on Node 25 and only showed up in the container.
      //
      // A spec that genuinely needs a DOM should opt in per file with a
      // // @vitest-environment comment, and whoever adds the first one owns
      // picking an environment that runs on CI's Node.
      environment: "node",
      include: ["src/**/*.test.ts", "src/**/*.test.tsx"],
      // A spec that is present but not executed is the failure mode this
      // project already has a gate for; make skipping loud here too.
      passWithNoTests: false,
      reporters: ["default"],
    },
  }),
);
