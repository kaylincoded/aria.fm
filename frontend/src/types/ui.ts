export type Page = "library" | "search";

// ConnectState tracks the controller-mode librespot session lifecycle.
// 'idle' covers signed-out / pre-session; 'credentials' fires the moment
// Aria hands the OAuth token to librespot; 'connected' fires once Spirc
// authenticates; 'playing' is set when audio actually starts.
export type ConnectState =
  | "idle"
  | "credentials"
  | "connected"
  | "playing"
  | "ended"
  | "error";
