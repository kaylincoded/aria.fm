import { Call } from "@wailsio/runtime";

// Typed wrappers around Wails Call.ByName for every aria.fm/app.App method.
// Mirrors wbit's frontend/src/lib/backend.ts pattern: this module is the
// ONLY place that calls Call.ByName directly. Pages/components import the
// typed wrappers here.

export async function GetVersion(): Promise<string> {
  return Call.ByName("aria.fm/app.App.GetVersion");
}
