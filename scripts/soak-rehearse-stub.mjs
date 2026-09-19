#!/usr/bin/env node
// soak-rehearse-stub.mjs — a stand-in for aria.fm that is just real enough to
// put the soak harness through every path it will take during the real run
// (aria.fm-0fdd).
//
// It serves a page with a now-playing bar shaped like the real one (the same
// aria-labels the observer reads), pushes `playback:state` and
// `aria:heartbeat` over a websocket at the same cadence the backend does, and
// answers /api/ShuffleLibrary and /api/SetVolume. SetVolume(0) stops the tone
// generator feeding the audio route, which is how the negative control gets
// exercised without a Spotify account.
//
// WHY A STUB AT ALL, GIVEN THAT STUBS ARE THE THING THIS PROJECT KEEPS
// WARNING ABOUT. It is not standing in for the system under test in any
// claim: no soak result is computed from it and no contract is discharged by
// it. It is standing in for the system under test while the INSTRUMENT is
// tested — the same role the 440 Hz tone plays in
// scripts/audio-probe-selftest.sh. The alternative is discovering at minute
// fifty-five of a shared-instance hour that a code path in soak-run.sh had
// never executed.
import http from "node:http";
import crypto from "node:crypto";

const PORT = Number(process.env.STUB_PORT || 34211);
const TONE_PID = Number(process.env.TONE_PID || 0);
const TRACK_MS = 45000; // short tracks, so a few-minute rehearsal crosses several boundaries

const TRACKS = [
  { name: "Rehearsal One", artist: "Tone Generator", uri: "spotify:track:rehearsal1", duration_ms: TRACK_MS },
  { name: "Rehearsal Two", artist: "Tone Generator", uri: "spotify:track:rehearsal2", duration_ms: TRACK_MS },
  { name: "Rehearsal Three", artist: "Tone Generator", uri: "spotify:track:rehearsal3", duration_ms: TRACK_MS },
];

let playing = false;
let startedAt = 0;
let volume = 64;
let toneRunning = true;

const setTone = (on) => {
  if (!TONE_PID || on === toneRunning) return;
  try { process.kill(TONE_PID, on ? "SIGCONT" : "SIGSTOP"); toneRunning = on; } catch (e) { console.error("tone signal failed", e.message); }
};

const nowState = () => {
  if (!playing) return { is_playing: false, progress_ms: 0, item: null, device: { name: "rehearsal", is_active: true } };
  const el = Date.now() - startedAt;
  const i = Math.floor(el / TRACK_MS) % TRACKS.length;
  return { is_playing: true, progress_ms: el % TRACK_MS, item: TRACKS[i], device: { name: "rehearsal", is_active: true } };
};

const PAGE = `<!doctype html><html><head><meta charset="utf-8"><title>soak rehearsal</title>
<style>body{background:#111;color:#eee;font:14px system-ui;margin:0}
footer{position:fixed;bottom:0;left:0;right:0;height:84px;background:#1b1b1b;display:flex;gap:16px;align-items:center;padding:0 16px}
main{padding:24px}</style></head><body>
<main><h1>soak rehearsal stub</h1><p id="st">connecting…</p></main>
<footer>
  <span id="title">—</span>
  <button id="pp" aria-label="Resume">&#9654;</button>
  <input aria-label="Seek" type="range" min="0" max="1000" value="0" style="width:320px">
  <input aria-label="Volume" type="range" min="0" max="100" value="64" style="width:160px">
</footer>
<script>
const post = (p, b) => fetch(p, {method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(b||[])});
const title = document.getElementById("title"), pp = document.getElementById("pp");
const seek = document.querySelector('input[aria-label="Seek"]'), vol = document.querySelector('input[aria-label="Volume"]');
// The one behaviour the observer drives: the volume range posts SetVolume.
const send = () => post("/api/SetVolume", [Number(vol.value)]);
vol.addEventListener("input", send); vol.addEventListener("change", send);
const ws = new WebSocket(location.origin.replace(/^http/, "ws") + "/ws");
ws.addEventListener("message", (ev) => {
  const f = JSON.parse(ev.data);
  if (f.event !== "playback:state") return;
  const d = f.data;
  document.getElementById("st").textContent = "playing=" + d.is_playing;
  if (d.item) {
    title.textContent = d.item.name + " | " + d.item.artist;
    seek.max = String(d.item.duration_ms); seek.value = String(d.progress_ms);
  } else { title.textContent = "—"; }
  pp.setAttribute("aria-label", d.is_playing ? "Pause" : "Resume");
});
</script></body></html>`;

const clients = new Set();
const server = http.createServer((req, res) => {
  if (req.method === "POST" && req.url.startsWith("/api/")) {
    let body = "";
    req.on("data", (c) => (body += c));
    req.on("end", () => {
      const fn = req.url.slice(5);
      if (fn === "ShuffleLibrary") { playing = true; startedAt = Date.now(); }
      else if (fn === "SetVolume") {
        try { volume = JSON.parse(body || "[]")[0] ?? volume; } catch {}
        setTone(volume > 0);
      }
      res.writeHead(200, { "Content-Type": "application/json" });
      res.end(JSON.stringify({ ok: true, fn, volume, playing }));
    });
    return;
  }
  res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
  res.end(PAGE);
});

// Minimal RFC 6455 server: text frames only, no fragmentation, no client
// frames expected. Enough to carry the two topics the harness reads.
server.on("upgrade", (req, socket) => {
  const key = req.headers["sec-websocket-key"];
  const accept = crypto.createHash("sha1").update(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11").digest("base64");
  socket.write("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
               `Sec-WebSocket-Accept: ${accept}\r\n\r\n`);
  clients.add(socket);
  socket.on("close", () => clients.delete(socket));
  socket.on("error", () => clients.delete(socket));
});

const frame = (s) => {
  const b = Buffer.from(s);
  let head;
  if (b.length < 126) head = Buffer.from([0x81, b.length]);
  else if (b.length < 65536) { head = Buffer.alloc(4); head[0] = 0x81; head[1] = 126; head.writeUInt16BE(b.length, 2); }
  else { head = Buffer.alloc(10); head[0] = 0x81; head[1] = 127; head.writeBigUInt64BE(BigInt(b.length), 2); }
  return Buffer.concat([head, b]);
};
const emit = (event, data) => { const f = frame(JSON.stringify({ event, data })); for (const c of clients) { try { c.write(f); } catch {} } };

setInterval(() => emit("aria:heartbeat", Math.floor(Date.now() / 1000)), 1000);
setInterval(() => emit("playback:state", nowState()), 2000);

server.listen(PORT, "127.0.0.1", () => console.log(`stub on http://127.0.0.1:${PORT} (tone pid ${TONE_PID})`));
