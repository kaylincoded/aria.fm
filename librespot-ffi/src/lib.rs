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

use librespot_connect::Spirc;
use librespot_core::config::SessionConfig;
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
