import type { SignInState } from "../types/ui";

// Dev-only snapshots, one per frame in the sign-in stage's render table
// (aria.fm-xzbk, aria.fm-xzbk.2). `?stage=<name>` on a plain Vite dev
// server renders the stage from the named literal with every backend effect
// skipped, so each frame can be screenshotted and judged without launching
// the app or driving a sidecar through two real Spotify consents. App.tsx
// reads this table behind `import.meta.env.DEV`, so Vite drops the whole
// module from production builds.
//
// The keys spelled here are the contract with app/signin.go: if either side
// renames one, the Go JSON-shape test and this file disagree, which is the
// point.

const EPOCH = 1_757_000_000_000;
const LINK_URL = "http://192.168.1.24:41987/link/8f3aQ2mZk9_-AbCdEfGhIj";
const AUTH_URL =
  "https://accounts.spotify.com/authorize?client_id=1c4416e8bb8a4a09979dd5d7638c83a6&response_type=code&redirect_uri=http%3A%2F%2F127.0.0.1%3A8888%2Fcallback&code_challenge_method=S256&code_challenge=E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM&state=8f3aQ2mZk9_-AbCdEfGhIj&scope=user-read-private";

const waiting = { status: "waiting", link_url: LINK_URL, expires_at_ms: EPOCH + 300_000 } as const;

export const STAGE_FIXTURES: Record<string, SignInState> = {
  rest: {
    epoch: EPOCH,
    seq: 1,
    phase: "idle",
    grants: { web_api: false, session: false },
    phone: waiting,
  },
  "rest-unavailable": {
    epoch: EPOCH,
    seq: 1,
    phase: "idle",
    grants: { web_api: false, session: false },
    phone: { status: "unavailable", reason: "no-lan" },
  },
  "rest-half": {
    epoch: EPOCH,
    seq: 4,
    phase: "idle",
    grants: { web_api: true, session: false },
    phone: { status: "off" },
    account: { display_name: "Robin", product: "premium" },
  },
  wait1: {
    epoch: EPOCH,
    seq: 2,
    phase: "step-1",
    grants: { web_api: false, session: false },
    attempt: { url: AUTH_URL, source: "browser", started_at_ms: EPOCH + 1_000 },
    phone: waiting,
  },
  wait2: {
    epoch: EPOCH,
    seq: 5,
    phase: "step-2",
    grants: { web_api: true, session: false },
    attempt: { url: AUTH_URL, source: "browser", started_at_ms: EPOCH + 1_000 },
    phone: { status: "off" },
    account: { display_name: "Robin", product: "premium" },
  },
  linked: {
    epoch: EPOCH,
    seq: 6,
    phase: "step-2",
    grants: { web_api: true, session: false },
    attempt: { url: AUTH_URL, source: "browser", started_at_ms: EPOCH + 1_000 },
    phone: { status: "linked" },
    account: { display_name: "Robin", product: "premium" },
  },
  "linked-noname": {
    epoch: EPOCH,
    seq: 6,
    phase: "step-2",
    grants: { web_api: true, session: false },
    attempt: { url: AUTH_URL, source: "browser", started_at_ms: EPOCH + 1_000 },
    phone: { status: "linked" },
    account: { display_name: "", product: "premium" },
  },
  scanned: {
    epoch: EPOCH,
    seq: 3,
    phase: "idle",
    grants: { web_api: false, session: false },
    phone: { status: "scanned", link_url: LINK_URL, expires_at_ms: EPOCH + 300_000 },
  },
  unreach: {
    epoch: EPOCH,
    seq: 4,
    phase: "idle",
    grants: { web_api: false, session: false },
    phone: {
      status: "unreachable",
      link_url: "http://192.168.1.24:41987/link/Zq7kL0pRt3_-XyZaBcDeFg",
      expires_at_ms: EPOCH + 420_000,
    },
  },
  "error-denied": {
    epoch: EPOCH,
    seq: 3,
    phase: "idle",
    grants: { web_api: false, session: false },
    phone: waiting,
    error: {
      code: "denied",
      step: 1,
      source: "browser",
      message: "Spotify didn't grant access.",
    },
  },
  "error-listener": {
    epoch: EPOCH,
    seq: 3,
    phase: "idle",
    grants: { web_api: false, session: false },
    phone: waiting,
    error: {
      code: "listener",
      step: 1,
      source: "browser",
      message:
        "Couldn't open the sign-in listener on this computer (port 8888 is busy).",
    },
  },
  "blocked-premium": {
    epoch: EPOCH,
    seq: 5,
    phase: "blocked",
    grants: { web_api: true, session: false },
    phone: { status: "off" },
    account: { display_name: "Robin", product: "free", blocked: "premium-required" },
  },
  "blocked-not-registered": {
    epoch: EPOCH,
    seq: 5,
    phase: "blocked",
    grants: { web_api: true, session: false },
    phone: { status: "off" },
    account: { display_name: "", product: "premium", blocked: "not-registered" },
  },
};
