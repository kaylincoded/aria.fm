//! Event emission across the FFI boundary.
//!
//! Each event is `(event_type: i32, payload: *const c_char)` where the
//! payload is JSON. The integer tag tells Go how to decode the payload.
//! Tags MUST stay numerically stable — Go binds against them.

use std::ffi::{CString, c_char, c_int};
use std::sync::Mutex;

pub type EventCb = unsafe extern "C" fn(event_type: c_int, payload: *const c_char);

pub static EVENT_CB: Mutex<Option<EventCb>> = Mutex::new(None);

// === Event codes ===

pub const LRS_EVENT_INITIALIZED: c_int = 1;
// Tags 2 and 4 (ZEROCONF_STARTED / STOPPED) were used by the old speaker-mode
// scaffold. Slots reserved so future event tags don't collide with Go-side
// constants still pinned to these numbers.
#[allow(dead_code)]
pub const LRS_EVENT_RESERVED_2: c_int = 2;
pub const LRS_EVENT_CREDENTIALS_RECEIVED: c_int = 3;
#[allow(dead_code)]
pub const LRS_EVENT_RESERVED_4: c_int = 4;
pub const LRS_EVENT_SESSION_CONNECTED: c_int = 5;
pub const LRS_EVENT_PLAYBACK_STARTED: c_int = 6;
pub const LRS_EVENT_PLAYBACK_ENDED: c_int = 7;
// Per-track pause/resume from librespot's PlayerEventChannel. Distinct
// from PLAYBACK_STARTED/ENDED which mark spirc session lifetime.
// Aria's audio layer uses these to drain oto's ring buffer on pause
// so the next resume doesn't replay ~100ms of stale PCM (aria.fm-zh8).
pub const LRS_EVENT_PLAYER_PAUSED: c_int = 8;
pub const LRS_EVENT_PLAYER_PLAYING: c_int = 9;
pub const LRS_EVENT_ERROR: c_int = 99;

pub fn emit(event_type: c_int, payload_json: &str) {
    // Copy fn pointer out before the lock drops so the callback can't
    // re-enter us under the mutex.
    let cb = { *EVENT_CB.lock().unwrap() };
    let Some(cb) = cb else { return };

    let Ok(c) = CString::new(payload_json) else { return };
    // Safety: cb was registered by the Go caller as a valid extern "C" fn
    // pointer; c.as_ptr() is valid until c is dropped at end of scope.
    unsafe { cb(event_type, c.as_ptr()) };
}

pub fn emit_error(msg: impl Into<String>) {
    let m: String = msg.into();
    emit(LRS_EVENT_ERROR, &json_str(&[("err", &m)]));
}

/// Compose a small JSON object from string pairs without pulling in serde
/// derive for every one-shot event payload.
pub fn json_str(pairs: &[(&str, &str)]) -> String {
    let mut out = String::from("{");
    for (i, (k, v)) in pairs.iter().enumerate() {
        if i > 0 {
            out.push(',');
        }
        out.push_str(&serde_json::to_string(k).unwrap_or_default());
        out.push(':');
        out.push_str(&serde_json::to_string(v).unwrap_or_default());
    }
    out.push('}');
    out
}
