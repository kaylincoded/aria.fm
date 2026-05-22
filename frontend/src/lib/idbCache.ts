// IndexedDB-backed persistence layer for cover-art blobs. Wraps the
// in-memory imageCache so restarts and long idle gaps don't re-pay the
// network round-trip for every cover the user has already seen.
//
// All operations are best-effort — a webview without IDB (or a
// transaction that fails for any reason) silently falls back to network
// via imageCache's normal path. Callers must not depend on success.
//
// Sizing: self-imposed 100 MB cap, well under the typical browser
// origin quota. Spotify covers average ~30-80 KB so this holds
// ~1500-3000 entries — comfortable for typical libraries.

const DB_NAME = "aria-fm";
const STORE = "covers";
// v3 wipes entries written by the brief window where imageCache did a
// `blob.slice(0,4).arrayBuffer()` magic-byte check before
// URL.createObjectURL — in WebKitGTK that pre-read tainted some blobs
// so the resulting URL couldn't be decoded by the webview, persistent
// broken-icon source. The slice was removed; the bump forces any
// already-cached tainted blobs to be replaced.
const DB_VERSION = 3;
const MAX_BYTES = 100 * 1024 * 1024;
const PRUNE_INTERVAL_PUTS = 50;

interface Row {
  url: string;
  blob: Blob;
  bytes: number;
  lastUsed: number;
}

let dbPromise: Promise<IDBDatabase | null> | null = null;
let putsSincePrune = 0;

function openDB(): Promise<IDBDatabase | null> {
  if (dbPromise) return dbPromise;
  dbPromise = new Promise((resolve) => {
    if (typeof indexedDB === "undefined") {
      resolve(null);
      return;
    }
    const req = indexedDB.open(DB_NAME, DB_VERSION);
    req.onupgradeneeded = (ev) => {
      const db = req.result;
      // Any version bump nukes the existing store. The persistent
      // cache is best-effort — losing it just costs a network round-
      // trip per cover on the next visit, no user data lost.
      if (
        (ev.oldVersion ?? 0) < DB_VERSION &&
        db.objectStoreNames.contains(STORE)
      ) {
        db.deleteObjectStore(STORE);
      }
      if (!db.objectStoreNames.contains(STORE)) {
        const store = db.createObjectStore(STORE, { keyPath: "url" });
        store.createIndex("lastUsed", "lastUsed");
      }
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => resolve(null);
    req.onblocked = () => resolve(null);
  });
  return dbPromise;
}

export async function idbGet(url: string): Promise<Blob | null> {
  try {
    const db = await openDB();
    if (!db) return null;
    return await new Promise<Blob | null>((resolve) => {
      const tx = db.transaction(STORE, "readonly");
      const req = tx.objectStore(STORE).get(url);
      req.onsuccess = () => {
        const row = req.result as Row | undefined;
        resolve(row ? row.blob : null);
      };
      req.onerror = () => resolve(null);
    });
  } catch {
    return null;
  }
}

export async function idbPut(url: string, blob: Blob): Promise<void> {
  try {
    const db = await openDB();
    if (!db) return;
    const row: Row = {
      url,
      blob,
      bytes: blob.size,
      lastUsed: Date.now(),
    };
    await new Promise<void>((resolve) => {
      const tx = db.transaction(STORE, "readwrite");
      tx.objectStore(STORE).put(row);
      tx.oncomplete = () => resolve();
      tx.onerror = () => resolve();
      tx.onabort = () => resolve();
    });
    putsSincePrune++;
    if (putsSincePrune >= PRUNE_INTERVAL_PUTS) {
      putsSincePrune = 0;
      void idbPrune();
    }
  } catch {
    // best-effort
  }
}

// idbTouch refreshes the lastUsed timestamp on a row already in the
// store. Used after an in-memory hit OR an IDB-served hit so the prune
// pass doesn't reap warm entries.
export async function idbTouch(url: string): Promise<void> {
  try {
    const db = await openDB();
    if (!db) return;
    await new Promise<void>((resolve) => {
      const tx = db.transaction(STORE, "readwrite");
      const store = tx.objectStore(STORE);
      const getReq = store.get(url);
      getReq.onsuccess = () => {
        const row = getReq.result as Row | undefined;
        if (row) {
          row.lastUsed = Date.now();
          store.put(row);
        }
      };
      tx.oncomplete = () => resolve();
      tx.onerror = () => resolve();
      tx.onabort = () => resolve();
    });
  } catch {
    // best-effort
  }
}

// idbPrune drops oldest entries until total bytes fall under the cap.
// Triggered periodically from idbPut; safe to call manually.
export async function idbPrune(maxBytes: number = MAX_BYTES): Promise<void> {
  try {
    const db = await openDB();
    if (!db) return;
    const rows = await new Promise<Row[]>((resolve) => {
      const tx = db.transaction(STORE, "readonly");
      const idx = tx.objectStore(STORE).index("lastUsed");
      const out: Row[] = [];
      const req = idx.openCursor();
      req.onsuccess = (ev) => {
        const cursor = (ev.target as IDBRequest)
          .result as IDBCursorWithValue | null;
        if (cursor) {
          out.push(cursor.value as Row);
          cursor.continue();
        } else {
          resolve(out);
        }
      };
      req.onerror = () => resolve(out);
    });
    let total = rows.reduce((s, r) => s + r.bytes, 0);
    if (total <= maxBytes) return;
    const drop: string[] = [];
    for (const r of rows) {
      if (total <= maxBytes) break;
      drop.push(r.url);
      total -= r.bytes;
    }
    if (drop.length === 0) return;
    await new Promise<void>((resolve) => {
      const tx = db.transaction(STORE, "readwrite");
      const store = tx.objectStore(STORE);
      for (const u of drop) store.delete(u);
      tx.oncomplete = () => resolve();
      tx.onerror = () => resolve();
      tx.onabort = () => resolve();
    });
  } catch {
    // best-effort
  }
}

// idbDelete drops a single entry — used by imageCache when an IDB-served
// blob turns out to be invalid (0-byte body, wrong content-type) so the
// next get falls through to network and re-populates with a clean copy.
export async function idbDelete(url: string): Promise<void> {
  try {
    const db = await openDB();
    if (!db) return;
    await new Promise<void>((resolve) => {
      const tx = db.transaction(STORE, "readwrite");
      tx.objectStore(STORE).delete(url);
      tx.oncomplete = () => resolve();
      tx.onerror = () => resolve();
      tx.onabort = () => resolve();
    });
  } catch {
    // best-effort
  }
}

// idbClear wipes the cover store. Wire to a preferences action if a
// "clear cover cache" surface ever lands.
export async function idbClear(): Promise<void> {
  try {
    const db = await openDB();
    if (!db) return;
    await new Promise<void>((resolve) => {
      const tx = db.transaction(STORE, "readwrite");
      tx.objectStore(STORE).clear();
      tx.oncomplete = () => resolve();
      tx.onerror = () => resolve();
      tx.onabort = () => resolve();
    });
  } catch {
    // best-effort
  }
}
