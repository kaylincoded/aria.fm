//! librespot-ffi — C-ABI wrapper around the librespot crate (MIT) for use
//! from Aria.fm's Go side via purego. The cdylib is the only intended
//! consumer; everything exported here is `extern "C"`.
//!
//! License notes:
//! - This crate is authored fresh against librespot's MIT source and the
//!   public Spotify protocol surface only.
//! - Reading go-librespot (GPL-3.0) while authoring or modifying this
//!   crate is forbidden — it would taint Aria's license chain.
//!
//! Design (path C, locked):
//! - Single-session, single-process. State lives in a few `OnceLock`s and
//!   a `Mutex` for the user-supplied event callback.
//! - All async work runs on a private multi-thread Tokio runtime.
//! - Events cross to Go as `(event_type: i32, payload: *const c_char)`
//!   where payload is JSON. Keeping the ABI string-shaped lets us extend
//!   the surface without re-defining C structs every time.

#![deny(unsafe_op_in_unsafe_fn)]

mod callback_sink;
mod events;
mod playback;

use std::ffi::{CStr, c_char, c_int};
use std::sync::{Mutex, OnceLock};

use std::time::Duration;

use bytes::Bytes;
use http::header::AUTHORIZATION;
use http::{Method, Request};
use librespot_audio::AudioFetchParams;
use librespot_connect::Spirc;
use librespot_core::Session;
use librespot_core::config::SessionConfig;
use librespot_core::spotify_id::SpotifyId;
use tokio::runtime::Runtime;

use crate::callback_sink::{PCM_CB, PcmCb};
use crate::events::{EVENT_CB, EventCb, LRS_EVENT_INITIALIZED, emit, emit_error};

const FFI_VERSION: &str = concat!(env!("CARGO_PKG_VERSION"), "\0");

// Re-export event codes so they're visible to symbol-listers/tools that
// dump the cdylib; the Go side hardcodes them too.
#[allow(unused_imports)]
pub use crate::events::{
    LRS_EVENT_CREDENTIALS_RECEIVED, LRS_EVENT_ERROR, LRS_EVENT_PLAYBACK_ENDED,
    LRS_EVENT_PLAYBACK_STARTED, LRS_EVENT_SESSION_CONNECTED,
};

// === Return codes ===

pub const LRS_OK: c_int = 0;
pub const LRS_ERR_NOT_INITIALIZED: c_int = 1;
pub const LRS_ERR_INVALID_ARG: c_int = 2;
pub const LRS_ERR_INTERNAL: c_int = 3;
pub const LRS_ERR_ALREADY_RUNNING: c_int = 4;
pub const LRS_ERR_NOT_FOUND: c_int = 5;

// === Globals ===

static RUNTIME: OnceLock<Runtime> = OnceLock::new();
static SESSION_CONFIG: OnceLock<SessionConfig> = OnceLock::new();
static SESSION_RUNNING: Mutex<bool> = Mutex::new(false);

// Live Spirc handle for the currently-running session, so lrs_stop can
// trigger a graceful shutdown without waiting for Spotify to drop the
// WebSocket. Populated by run_playback once Spirc::new succeeds; cleared
// when spirc_task completes (either from a network drop or this Stop
// path). Outside callers should not assume Some() means the session is
// fully connected — use the SESSION_CONNECTED event for that.
pub(crate) static SPIRC_HANDLE: Mutex<Option<Spirc>> = Mutex::new(None);

// Live Session handle for the currently-running session. Cloned from the
// Session::new result before it's moved into Spirc::new — Session is a
// cheap Arc-wrapped wrapper so cloning is fine. Populated by run_playback
// after Session::new; cleared at spirc_task completion (next to the
// SPIRC_HANDLE clear). lrs_get_access_token reaches through this to call
// session.login5().auth_token() for spclient endpoints (lyrics, etc).
pub(crate) static SESSION_HANDLE: Mutex<Option<Session>> = Mutex::new(None);

// === Public ABI ===

/// Build-time version string (NUL-terminated, static, do not free).
#[unsafe(no_mangle)]
pub extern "C" fn lrs_version() -> *const c_char {
    FFI_VERSION.as_ptr() as *const c_char
}

/// Initialize the library. Must be called before any other lrs_* fn
/// except lrs_version. Idempotent — subsequent calls return LRS_OK.
#[unsafe(no_mangle)]
pub extern "C" fn lrs_init() -> c_int {
    if RUNTIME.get().is_some() {
        return LRS_OK;
    }

    let _ = env_logger::try_init();

    let rt = match tokio::runtime::Builder::new_multi_thread()
        .enable_all()
        .thread_name("lrs-tokio")
        .build()
    {
        Ok(r) => r,
        Err(e) => {
            log::error!("lrs_init: tokio runtime build failed: {e}");
            return LRS_ERR_INTERNAL;
        }
    };
    let _ = RUNTIME.set(rt);

    let cfg = SessionConfig::default();
    let _ = SESSION_CONFIG.set(cfg);

    // Aggressive read-ahead so a typical track downloads fully within a
    // few seconds of play start. Once the encrypted chunks are on disk
    // (managed by `<cache_dir>/audio` via librespot's Cache), the
    // decoder reads from cache for the remainder of playback — a mid-
    // track network drop no longer triggers Symphonia's end-of-stream
    // error because no more network fetches are needed.
    //
    // Trade-off: bandwidth spikes per track-start (~10 MB at 320 kbps,
    // typically <1s on broadband). For "ZERO drops in playback" this is
    // an acceptable cost. The default read_ahead_during_playback of 5s
    // is what causes the user-visible audio dropouts described in the
    // 2026-05-22 disconnect-cascade bug.
    //
    // AudioFetchParams::set returns Err if already set; we ignore that
    // since this is the only call site and only at init.
    let _ = AudioFetchParams::set(AudioFetchParams {
        read_ahead_before_playback: Duration::from_secs(10),
        read_ahead_during_playback: Duration::from_secs(3600),
        ..AudioFetchParams::default()
    });

    emit(LRS_EVENT_INITIALIZED, "{}");
    LRS_OK
}

/// Register (or clear) the event callback.
#[unsafe(no_mangle)]
pub extern "C" fn lrs_register_event_callback(cb: Option<EventCb>) {
    *EVENT_CB.lock().unwrap() = cb;
}

/// Register (or clear) the PCM consumer callback. The callback is invoked
/// per-packet with s16le interleaved stereo @ 44.1 kHz; see CallbackSink
/// for the contract. Pass NULL to clear.
///
/// May be called before or after lrs_zeroconf_start; the sink picks up
/// the current callback at write time.
#[unsafe(no_mangle)]
pub extern "C" fn lrs_register_pcm_callback(cb: Option<PcmCb>) {
    *PCM_CB.lock().unwrap() = cb;
}

/// Start the Spotify Connect session in CONTROLLER mode using the user's
/// OAuth access token. Aria registers itself as `name` on the user's
/// account and becomes the active playback device — no Zeroconf, no
/// device-picker handshake. PCM frames are delivered to the callback
/// registered via lrs_register_pcm_callback. If no PCM callback is
/// registered the sink still paces librespot to wall-clock rate so
/// Spotify Connect doesn't track-skip, but the audio is discarded.
///
/// `cache_dir`: NUL-terminated UTF-8 path to the cache root, or NULL/empty
/// to run uncached. When set, librespot stores encrypted audio chunks under
/// `<cache_dir>/audio` (LRU-evicted at `audio_cache_limit_bytes`) and
/// soft-mixer volume under `<cache_dir>/volume`. Credentials slot is
/// intentionally skipped — Aria's Go side persists OAuth tokens via the
/// OS keyring.
///
/// `audio_cache_limit_bytes`: LRU cap for the audio cache. `0` means
/// unlimited (no FsSizeLimiter — librespot keeps everything until the
/// disk fills). Ignored when `cache_dir` is empty.
///
/// Non-blocking. Events drive the rest:
///   CREDENTIALS_RECEIVED → SESSION_CONNECTED → PLAYBACK_STARTED →
///   (... session runs ...) → PLAYBACK_ENDED.
///
/// The access token must carry scopes that allow librespot to
/// authenticate against the Spotify Access Point. PKCE-issued tokens from
/// the standard streaming / user-read-playback-state / user-modify
/// scopes work.
///
/// Safety: `name`, `access_token`, and `cache_dir` (when non-null) must be
/// valid NUL-terminated UTF-8 strings for the duration of this call. Rust
/// copies them before returning.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn lrs_start_with_token(
    name: *const c_char,
    access_token: *const c_char,
    cache_dir: *const c_char,
    audio_cache_limit_bytes: u64,
) -> c_int {
    let runtime = match RUNTIME.get() {
        Some(r) => r,
        None => return LRS_ERR_NOT_INITIALIZED,
    };

    if name.is_null() || access_token.is_null() {
        return LRS_ERR_INVALID_ARG;
    }
    let name_str = match unsafe { CStr::from_ptr(name) }.to_str() {
        Ok(s) => s.to_owned(),
        Err(_) => return LRS_ERR_INVALID_ARG,
    };
    let token_str = match unsafe { CStr::from_ptr(access_token) }.to_str() {
        Ok(s) => s.to_owned(),
        Err(_) => return LRS_ERR_INVALID_ARG,
    };
    let cache_root = if cache_dir.is_null() {
        None
    } else {
        match unsafe { CStr::from_ptr(cache_dir) }.to_str() {
            Ok(s) if s.is_empty() => None,
            Ok(s) => Some(std::path::PathBuf::from(s)),
            Err(_) => return LRS_ERR_INVALID_ARG,
        }
    };

    {
        let mut running = SESSION_RUNNING.lock().unwrap();
        if *running {
            return LRS_ERR_ALREADY_RUNNING;
        }
        *running = true;
    }

    let cfg = match SESSION_CONFIG.get() {
        Some(c) => c.clone(),
        None => return LRS_ERR_NOT_INITIALIZED,
    };

    runtime.spawn(async move {
        let result = playback::run_with_token(
            name_str,
            cfg,
            token_str,
            cache_root,
            audio_cache_limit_bytes,
        )
        .await;
        *SESSION_RUNNING.lock().unwrap() = false;
        if let Err(e) = result {
            log::error!("playback chain: {e}");
            emit_error(format!("{e}"));
        }
    });

    LRS_OK
}

/// Fetch synced (or unsynced) lyrics for a track from Spotify's internal
/// spclient color-lyrics endpoint. Delegates to
/// `session.spclient().get_lyrics(SpotifyId)`, which librespot already
/// wires with the right Authorization (login5 bearer) AND the
/// `client-token` header that color-lyrics requires alongside the user
/// token — both of which a hand-rolled HTTP call would have to reproduce.
///
/// `track_id_b62`: the bare base62 track id (NOT the "spotify:track:"
/// URI), NUL-terminated UTF-8.
///
/// On success writes the raw JSON response body (NUL-terminated) into
/// `out_buf` and stores the length excluding NUL in `*out_len`. The Go
/// side JSON-decodes; this FFI stays generic so a future track-credits /
/// canvas / etc endpoint can use the same shape.
///
/// If `out_cap` is too small, writes the required capacity (`json.len()+1`)
/// to `*out_len` and returns `LRS_ERR_INVALID_ARG` — caller can retry
/// with a bigger buffer. Lyrics blobs are typically a few KiB; size the
/// caller buffer at 256 KiB and you'll never trip this.
///
/// Returns `LRS_ERR_NOT_INITIALIZED` if the runtime/session isn't ready.
/// Returns `LRS_ERR_NOT_FOUND` for 404 (track has no lyrics) — distinct
/// so the caller doesn't confuse this with a generic error. Returns
/// `LRS_ERR_INTERNAL` for any other spclient failure.
///
/// Safety: `track_id_b62`, `out_buf`, and `out_len` must all be non-NULL
/// and point to valid memory for the duration of the call.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn lrs_get_lyrics(
    track_id_b62: *const c_char,
    out_buf: *mut c_char,
    out_cap: usize,
    out_len: *mut usize,
) -> c_int {
    let runtime = match RUNTIME.get() {
        Some(r) => r,
        None => return LRS_ERR_NOT_INITIALIZED,
    };
    if track_id_b62.is_null() || out_buf.is_null() || out_len.is_null() || out_cap == 0 {
        return LRS_ERR_INVALID_ARG;
    }

    let id_str = match unsafe { CStr::from_ptr(track_id_b62) }.to_str() {
        Ok(s) => s,
        Err(_) => return LRS_ERR_INVALID_ARG,
    };
    let track_id = match SpotifyId::from_base62(id_str) {
        Ok(id) => id,
        Err(_) => return LRS_ERR_INVALID_ARG,
    };

    let session = match SESSION_HANDLE.lock().unwrap().clone() {
        Some(s) => s,
        None => return LRS_ERR_NOT_INITIALIZED,
    };

    let bytes = match runtime.block_on(async {
        session.spclient().get_lyrics(&track_id).await
    }) {
        Ok(b) => b,
        Err(e) => {
            // librespot returns an opaque Error; the underlying http
            // status is on its source. Check for the documented 404
            // "no lyrics" shape via string match — librespot doesn't
            // expose a typed accessor for the response code here.
            let msg = e.to_string();
            if msg.contains(" 404") || msg.contains("status_code: 404") {
                return LRS_ERR_NOT_FOUND;
            }
            log::error!("lrs_get_lyrics: spclient.get_lyrics failed: {e}");
            return LRS_ERR_INTERNAL;
        }
    };

    let needed = bytes.len() + 1;
    if needed > out_cap {
        unsafe { *out_len = needed };
        return LRS_ERR_INVALID_ARG;
    }

    unsafe {
        std::ptr::copy_nonoverlapping(bytes.as_ptr() as *const c_char, out_buf, bytes.len());
        *out_buf.add(bytes.len()) = 0;
        *out_len = bytes.len();
    }
    LRS_OK
}

/// Authenticated GET against an arbitrary full URL, attaching the session's
/// login5 bearer + client-token (the same auth spclient injects). Unlike
/// `session.spclient().request_*`, this isn't pinned to the spclient access-
/// point host, so it can reach api-partner endpoints (e.g. the pathfinder
/// GraphQL that carries artist `monthlyListeners`) which librespot's public
/// SpClient API can't be aimed at (RequestOptions.base_url isn't settable).
///
/// `url`: full URL, NUL-terminated UTF-8 (caller URL-encodes query params).
/// Response body written NUL-terminated into `out_buf`; length (excl NUL)
/// into `*out_len`. Same buffer-too-small / NOT_FOUND / NOT_INITIALIZED
/// contract as `lrs_get_lyrics`.
///
/// Safety: `url`, `out_buf`, `out_len` must be non-NULL + valid for the call.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn lrs_authed_get(
    url: *const c_char,
    out_buf: *mut c_char,
    out_cap: usize,
    out_len: *mut usize,
) -> c_int {
    let runtime = match RUNTIME.get() {
        Some(r) => r,
        None => return LRS_ERR_NOT_INITIALIZED,
    };
    if url.is_null() || out_buf.is_null() || out_len.is_null() || out_cap == 0 {
        return LRS_ERR_INVALID_ARG;
    }
    let url_s = match unsafe { CStr::from_ptr(url) }.to_str() {
        Ok(s) => s,
        Err(_) => return LRS_ERR_INVALID_ARG,
    };
    let session = match SESSION_HANDLE.lock().unwrap().clone() {
        Some(s) => s,
        None => return LRS_ERR_NOT_INITIALIZED,
    };

    let bytes = match runtime.block_on(async {
        let token = session.login5().auth_token().await?;
        let mut builder = Request::builder().method(&Method::GET).uri(url_s).header(
            AUTHORIZATION,
            format!("{} {}", token.token_type, token.access_token),
        );
        // client-token is best-effort; some endpoints accept the bearer alone.
        if let Ok(ct) = session.spclient().client_token().await {
            builder = builder.header("client-token", ct);
        }
        let req = builder.body(Bytes::new())?;
        session.http_client().request_body(req).await
    }) {
        Ok(b) => b,
        Err(e) => {
            let msg = e.to_string();
            if msg.contains(" 404") || msg.contains("status_code: 404") {
                return LRS_ERR_NOT_FOUND;
            }
            log::error!("lrs_authed_get({url_s}): {e}");
            return LRS_ERR_INTERNAL;
        }
    };

    let needed = bytes.len() + 1;
    if needed > out_cap {
        unsafe { *out_len = needed };
        return LRS_ERR_INVALID_ARG;
    }
    unsafe {
        std::ptr::copy_nonoverlapping(bytes.as_ptr() as *const c_char, out_buf, bytes.len());
        *out_buf.add(bytes.len()) = 0;
        *out_len = bytes.len();
    }
    LRS_OK
}

/// Set playback volume on the live Spirc session. `volume` is in librespot's
/// native u16 scale (0 = mute, u16::MAX = full). Routes through Spirc so
/// the SoftMixer, Connect state (visible to Spotify cloud + other clients),
/// and on-disk volume cache all update in lockstep — same path the cloud
/// uses when the Web API issues a volume change, just without the
/// roundtrip.
///
/// Used by Aria's transport so volume slider drags are instant locally
/// instead of waiting on the Spotify Web API (~200-500ms).
///
/// Returns LRS_ERR_NOT_INITIALIZED when no session is running. Returns
/// LRS_OK even if Spirc's internal channel is closed — the call is
/// fire-and-forget from the caller's perspective.
#[unsafe(no_mangle)]
pub extern "C" fn lrs_set_volume(volume: u16) -> c_int {
    let handle = SPIRC_HANDLE.lock().unwrap();
    let Some(ref spirc) = *handle else {
        return LRS_ERR_NOT_INITIALIZED;
    };
    if let Err(e) = spirc.set_volume(volume) {
        log::warn!("lrs_set_volume: spirc set_volume: {e}");
    }
    LRS_OK
}

/// Pause playback on the live Spirc session. Returns LRS_ERR_NOT_INITIALIZED
/// when no session is running; LRS_OK otherwise. Fire-and-forget from the
/// caller's perspective — Spirc may silently drop the command if this device
/// isn't the active Connect device. Go-side gates on lastState.Device.ID
/// to avoid that case.
#[unsafe(no_mangle)]
pub extern "C" fn lrs_pause() -> c_int {
    let handle = SPIRC_HANDLE.lock().unwrap();
    let Some(ref spirc) = *handle else {
        return LRS_ERR_NOT_INITIALIZED;
    };
    if let Err(e) = spirc.pause() {
        log::warn!("lrs_pause: spirc pause: {e}");
    }
    LRS_OK
}

/// Resume playback on the live Spirc session. See lrs_pause for semantics.
#[unsafe(no_mangle)]
pub extern "C" fn lrs_play() -> c_int {
    let handle = SPIRC_HANDLE.lock().unwrap();
    let Some(ref spirc) = *handle else {
        return LRS_ERR_NOT_INITIALIZED;
    };
    if let Err(e) = spirc.play() {
        log::warn!("lrs_play: spirc play: {e}");
    }
    LRS_OK
}

/// Skip to the next track in the Spirc session's queue/context. See
/// lrs_pause for semantics.
#[unsafe(no_mangle)]
pub extern "C" fn lrs_next() -> c_int {
    let handle = SPIRC_HANDLE.lock().unwrap();
    let Some(ref spirc) = *handle else {
        return LRS_ERR_NOT_INITIALIZED;
    };
    if let Err(e) = spirc.next() {
        log::warn!("lrs_next: spirc next: {e}");
    }
    LRS_OK
}

/// Skip to the previous track (or restart current, per Spirc's own
/// elapsed-time threshold). See lrs_pause for semantics.
#[unsafe(no_mangle)]
pub extern "C" fn lrs_prev() -> c_int {
    let handle = SPIRC_HANDLE.lock().unwrap();
    let Some(ref spirc) = *handle else {
        return LRS_ERR_NOT_INITIALIZED;
    };
    if let Err(e) = spirc.prev() {
        log::warn!("lrs_prev: spirc prev: {e}");
    }
    LRS_OK
}

/// Seek within the currently-playing track. `position_ms` is absolute, not
/// a delta. See lrs_pause for semantics.
#[unsafe(no_mangle)]
pub extern "C" fn lrs_seek_ms(position_ms: u32) -> c_int {
    let handle = SPIRC_HANDLE.lock().unwrap();
    let Some(ref spirc) = *handle else {
        return LRS_ERR_NOT_INITIALIZED;
    };
    if let Err(e) = spirc.set_position_ms(position_ms) {
        log::warn!("lrs_seek_ms: spirc set_position_ms: {e}");
    }
    LRS_OK
}

/// Gracefully shut down the live Spirc session, if any. Returns LRS_OK
/// whether or not a session was running — caller treats this as
/// fire-and-forget. The PLAYBACK_ENDED event fires once spirc_task
/// completes; only then is it safe to call lrs_start_with_token again.
///
/// Used by the Preferences "Apply" path to restart the session under a
/// new cache cap without waiting for Spotify to drop the WebSocket.
#[unsafe(no_mangle)]
pub extern "C" fn lrs_stop() -> c_int {
    let handle = SPIRC_HANDLE.lock().unwrap().take();
    if let Some(spirc) = handle {
        if let Err(e) = spirc.shutdown() {
            log::warn!("lrs_stop: spirc shutdown: {e}");
        }
    }
    LRS_OK
}
