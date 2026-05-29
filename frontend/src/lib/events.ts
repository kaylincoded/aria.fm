// Drop-in replacement for @wailsio/runtime's `Events` object, backed by the
// WebSocket event shim in ./wsEvents. Consumers swap their import line from
// `import { Events } from "@wailsio/runtime"` to `import { Events } from
// "../lib/events"` and keep their Events.On(...) call sites unchanged.
import { On } from "./wsEvents";

export const Events = { On };
