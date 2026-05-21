export type Page = "library" | "search";

export type ConnectState =
  | "idle"
  | "advertising"
  | "paired"
  | "connected"
  | "playing"
  | "ended"
  | "error";
