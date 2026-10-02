#!/usr/bin/env node
// fixture-sidecar.mjs — a stand-in for the Go sidecar, so the Electron shell
// can be launched and driven with no Spotify account, no keyring, no network
// and no aria-server build (aria.fm-6uaj, w1-frontend-proof-08).
//
// The shell resolves its sidecar through ARIA_SERVER_BIN (electron/main.js),
// spawns it, and refuses to show a window until /health answers. So a fake
// that answers /health, serves the built bundle and stubs the mount RPCs is
// enough to exercise the whole shell path: spawn, health gate, decideLoad,
// loadURL, preload bridge, and shutdown.
//
// What it deliberately is NOT: a second implementation of the backend. It
// answers the handful of calls the app makes before first paint and returns
// 501 for anything else, so a spec that quietly depends on a method nobody
// stubbed fails loudly instead of rendering half a page.
//
// It holds stdin open and exits on EOF, matching the real server's watchdog
// (aria.fm-9zr): the shell keeps stdin as a pipe precisely so the sidecar dies
// with it, and a fixture without that behaviour would orphan on every run and
// squat the port the next run needs.

import http from "node:http";
import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const DIST = path.resolve(HERE, "../dist");
const PORT = Number(process.env.ARIA_FIXTURE_PORT ?? 34115);

// Mirrors pkg/types closely enough for a cold mount. Same rule as the browser
// tier's fixtures: wrong field names render as zeroes, which reads exactly
// like a working app with nothing in it.
const RPC = {
  GetVersion: "0.0.0-shell-e2e",
  IsSignedIn: true,
  GetSessionState: { state: "connected", attempt: 0, next_retry_ms: 0 },
  GetSettings: {
    cache: { audio_limit_bytes: 8 * 1024 * 1024 * 1024 },
    playback: { autoplay: "" },
    update: { auto_check: false, whats_new_auto_show: true },
    ui: { hotkey_hints: "hold" },
  },
  GetCacheStats: {
    enabled: true,
    used_bytes: 0,
    file_count: 0,
    limit_bytes: 8 * 1024 * 1024 * 1024,
    path: "/tmp/aria-shell-e2e/cache",
  },
  PendingWhatsNew: null,
  GetPlaybackState: null,
  CurrentPlaybackSnapshot: null,
  GetQueue: null,
  GetCurrentUserID: "shell-e2e-user",
  IsManagedInstall: false,
  GetLocalVolume: 70,
  ActiveRadioSeed: "",
  GetSavedAlbumsAll: [],
  GetFollowedArtistsAll: [],
  GetMyPlaylistsAll: [],
  GetSavedTracksAll: [],
  // The library's first page. Without it the app renders "Couldn't load your
  // library" — a real-looking error state that a spec asserting only on
  // "#root is not empty" would sail straight past.
  GetSavedTracks: { items: [], limit: 50, offset: 0, total: 0 },
};

const TYPES = {
  ".html": "text/html; charset=utf-8",
  ".js": "text/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".svg": "image/svg+xml",
  ".woff2": "font/woff2",
  ".png": "image/png",
  ".ico": "image/x-icon",
  ".json": "application/json",
};

const server = http.createServer((req, res) => {
  const url = new URL(req.url, `http://127.0.0.1:${PORT}`);

  if (url.pathname === "/health") {
    // {"ok":true}, the same shape cmd/aria-server answers with — the shell
    // only checks for a 200, but matching it keeps the fixture honest.
    //
    // And the identity challenge (aria.fm-36u). The fixture answers it for
    // real, using the secret the shell put in OUR environment at spawn,
    // because a fixture that skipped it would leave the handshake exercised
    // nowhere: the shell tier runs unpackaged, where a failed check is logged
    // and not enforced, so the suite would stay green whether the handshake
    // worked or not.
    const nonce = url.searchParams.get("nonce");
    const secret = process.env.ARIA_SHELL_SECRET;
    const body = { ok: true };
    if (nonce && secret) {
      body.proof = crypto.createHmac("sha256", secret).update(nonce).digest("hex");
    }
    res.writeHead(200, { "content-type": "application/json" });
    return res.end(JSON.stringify(body));
  }

  if (url.pathname.startsWith("/api/")) {
    const name = url.pathname.slice("/api/".length);
    // Like aria-server (aria.fm-hl3n.6): the shell hands the sidecar this
    // launch's credential in its environment, and every call must carry it.
    // Comparing against that env value makes this smoke test prove the whole
    // chain: shell mints → sidecar env → renderer over IPC → bearer header.
    if (!credentialOK(req.headers["authorization"], "bearer")) {
      res.writeHead(401, { "content-type": "application/json" });
      return res.end(JSON.stringify({ error: `fixture sidecar: ${name} without the api credential`, code: "api_credential" }));
    }
    let body = "";
    req.on("data", (c) => (body += c));
    return req.on("end", () => {
      if (!(name in RPC)) {
        res.writeHead(501, { "content-type": "application/json" });
        return res.end(JSON.stringify({ error: `fixture sidecar has no handler for ${name}` }));
      }
      res.writeHead(200, { "content-type": "application/json" });
      res.end(JSON.stringify(RPC[name] ?? null));
    });
  }


  // Everything else is the built bundle.
  const rel = url.pathname === "/" ? "index.html" : url.pathname.replace(/^\/+/, "");
  const file = path.resolve(DIST, rel);
  if (!file.startsWith(DIST) || !fs.existsSync(file) || fs.statSync(file).isDirectory()) {
    res.writeHead(404);
    return res.end("not found");
  }
  res.writeHead(200, { "content-type": TYPES[path.extname(file)] ?? "application/octet-stream" });
  fs.createReadStream(file).pipe(res);
});

// The credential check both paths share. Fails closed when the shell didn't
// hand one over: that is a broken shell, not a reason to let calls through.
function credentialOK(header, kind) {
  const want = process.env.ARIA_API_CREDENTIAL;
  if (!want || typeof header !== "string") return false;
  if (kind === "bearer") return header === `Bearer ${want}`;
  return header
    .split(",")
    .map((p) => p.trim())
    .includes(`aria.fm.credential.${want}`);
}

// A real WebSocket handshake, hand-rolled to keep this file dependency-free.
//
// Refusing the upgrade is not neutral: the app treats a dead socket as the
// backend being down and renders "Waiting for the aria.fm background service"
// over a disabled transport. That is a plausible-looking app, which makes it
// exactly the wrong thing for a smoke test to accept. Nothing is ever sent
// over the socket — it only has to exist.
const WS_GUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11";
server.on("upgrade", (req, socket) => {
  const key = req.headers["sec-websocket-key"];
  if (!key || new URL(req.url, `http://127.0.0.1:${PORT}`).pathname !== "/ws") {
    return socket.destroy();
  }
  // The socket carries the credential as a subprotocol; the server selects
  // only "aria.fm.v1", as internal/wshub does. Chromium fails a handshake
  // that offered subprotocols and got none back.
  if (!credentialOK(req.headers["sec-websocket-protocol"], "subprotocol")) {
    socket.write("HTTP/1.1 401 Unauthorized\r\nConnection: close\r\n\r\n");
    return socket.destroy();
  }
  const accept = crypto
    .createHash("sha1")
    .update(key + WS_GUID)
    .digest("base64");
  socket.write(
    "HTTP/1.1 101 Switching Protocols\r\n" +
      "Upgrade: websocket\r\n" +
      "Connection: Upgrade\r\n" +
      "Sec-WebSocket-Protocol: aria.fm.v1\r\n" +
      `Sec-WebSocket-Accept: ${accept}\r\n\r\n`,
  );
  socket.on("error", () => socket.destroy());
});

server.listen(PORT, "127.0.0.1", () => {
  console.log(`[fixture-sidecar] listening on http://127.0.0.1:${PORT}`);
});

server.on("error", (err) => {
  console.error(`[fixture-sidecar] ${err.message}`);
  process.exit(1);
});

// The watchdog. The shell holds our stdin open and never writes; when the
// shell dies by any means, the OS closes it and we exit — which is what stops
// a run from leaving something on the port for the next one.
process.stdin.resume();
process.stdin.on("end", () => {
  server.close(() => process.exit(0));
  // Do not wait forever on a lingering keep-alive socket.
  setTimeout(() => process.exit(0), 500).unref();
});
for (const sig of ["SIGTERM", "SIGINT"]) {
  process.on(sig, () => {
    server.close(() => process.exit(0));
    setTimeout(() => process.exit(0), 500).unref();
  });
}
