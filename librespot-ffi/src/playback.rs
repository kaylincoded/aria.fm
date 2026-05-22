//! Playback orchestration in controller mode: take an OAuth access token,
//! build `Credentials::with_access_token`, and bring up a full Spotify
//! Connect session (Session, Player wired to CallbackSink, Spirc event
//! loop). Aria IS the playback device — no Zeroconf discovery, no device
//! picker handshake.
//!
//! Single-session by design.

use std::path::PathBuf;
use std::sync::Arc;

use librespot_connect::{ConnectConfig, Spirc};
use librespot_core::authentication::Credentials;
use librespot_core::cache::Cache;
use librespot_core::config::DeviceType;
use librespot_core::{Session, SessionConfig};
use librespot_playback::audio_backend::Open;
use librespot_playback::config::{AudioFormat, PlayerConfig};
use librespot_playback::mixer::{Mixer, MixerConfig, softmixer::SoftMixer};
use librespot_playback::player::{Player, PlayerEvent};

use crate::{SESSION_HANDLE, SPIRC_HANDLE};
use crate::callback_sink::CallbackSink;
use crate::events::{
    self, LRS_EVENT_CREDENTIALS_RECEIVED, LRS_EVENT_PLAYBACK_ENDED, LRS_EVENT_PLAYBACK_STARTED,
    LRS_EVENT_PLAYER_PAUSED, LRS_EVENT_PLAYER_PLAYING, LRS_EVENT_SESSION_CONNECTED,
};

pub type DynErr = Box<dyn std::error::Error + Send + Sync>;

/// Controller-mode entrypoint. Builds credentials from the user's OAuth
/// access token and hands off to `run_playback`. The token must carry the
/// scopes librespot needs to authenticate against the Spotify AP (the
/// PKCE OAuth flow in internal/auth grants these).
///
/// `cache_root`: when Some, librespot writes its audio cache under
/// `<cache_root>/audio` and persists soft-mixer volume under
/// `<cache_root>/volume`. Credentials slot is intentionally skipped —
/// Aria's Go side already persists OAuth tokens via the OS keyring.
///
/// `audio_cache_limit_bytes`: passed straight through to `Cache::new` as
/// the FsSizeLimiter cap. `0` means unlimited (no cap; relies on disk
/// space for backstop).
pub async fn run_with_token(
    name: String,
    cfg: SessionConfig,
    access_token: String,
    cache_root: Option<PathBuf>,
    audio_cache_limit_bytes: u64,
) -> Result<(), DynErr> {
    let creds = Credentials::with_access_token(access_token);
    events::emit(LRS_EVENT_CREDENTIALS_RECEIVED, "{}");
    run_playback(name, cfg, creds, cache_root, audio_cache_limit_bytes).await
}

async fn run_playback(
    name: String,
    cfg: SessionConfig,
    creds: Credentials,
    cache_root: Option<PathBuf>,
    audio_cache_limit_bytes: u64,
) -> Result<(), DynErr> {
    // Per librespot's main.rs: do NOT call session.connect() up-front —
    // Spirc::new(..., creds, ...) drives the AP authentication itself.
    // Calling connect separately leaves the session in a half-connected
    // state and Spirc fails with SessionError::NotConnected.
    let cache_limit = if audio_cache_limit_bytes == 0 {
        None
    } else {
        Some(audio_cache_limit_bytes)
    };
    let cache = cache_root.and_then(|root| {
        let volume = root.join("volume");
        let audio = root.join("audio");
        match Cache::new(None::<PathBuf>, Some(volume), Some(audio), cache_limit) {
            Ok(c) => {
                let cap_label = match cache_limit {
                    Some(n) => format!("{n} bytes"),
                    None => "unlimited".to_string(),
                };
                log::info!("librespot-ffi: cache enabled at {root:?} (audio cap {cap_label})");
                Some(c)
            }
            Err(e) => {
                log::warn!("librespot-ffi: cache init failed at {root:?}: {e} — running uncached");
                None
            }
        }
    });
    let session = Session::new(cfg, cache);

    // Park a clone in the global so lrs_get_access_token can reach the
    // login5 manager for spclient endpoints (lyrics, etc). Session is
    // cheap-to-clone (internal Arc). Cleared at spirc_task completion.
    *SESSION_HANDLE.lock().unwrap() = Some(session.clone());

    let mixer = Arc::new(SoftMixer::open(MixerConfig::default())?);
    let mixer_for_spirc: Arc<dyn Mixer> = mixer.clone();

    let player_cfg = PlayerConfig::default();
    let format = AudioFormat::S16;
    let player = Player::new(player_cfg, session.clone(), mixer.get_soft_volume(), move || {
        Box::new(CallbackSink::open(None, format))
    });

    // Subscribe to per-track player events before handing the player to
    // Spirc. PlayerEventChannel is a fan-out: Spirc keeps its own internal
    // subscription and our extra one runs alongside, forwarding Paused /
    // Playing to the Go side so audio.Player can drain oto's ring buffer
    // (aria.fm-zh8). Task ends when the channel closes, which happens when
    // the player is dropped at spirc_task completion.
    let mut player_events = player.get_player_event_channel();
    tokio::spawn(async move {
        while let Some(event) = player_events.recv().await {
            match event {
                PlayerEvent::Paused { .. } => events::emit(LRS_EVENT_PLAYER_PAUSED, "{}"),
                PlayerEvent::Playing { .. } => events::emit(LRS_EVENT_PLAYER_PLAYING, "{}"),
                _ => {}
            }
        }
    });

    // Pin the Spotify-cloud-side volume to MAX so the PCM stream arrives
    // at full amplitude — Aria attenuates locally via oto.Player.SetVolume
    // (instant, post-buffer), persisted to settings.json. The on-disk
    // Spirc volume cache (cache.volume()) is left untouched but ignored;
    // the only user-facing volume knob is local.
    let connect_cfg = ConnectConfig {
        name,
        device_type: DeviceType::Computer,
        initial_volume: u16::MAX,
        ..Default::default()
    };

    let (spirc, spirc_task) =
        Spirc::new(connect_cfg, session, creds, player, mixer_for_spirc).await?;

    // Park the Spirc handle in the global so lrs_stop can shut it down
    // out-of-band. Replaces any previous handle (defensive — should
    // already be None since SESSION_RUNNING gates re-entry).
    *SPIRC_HANDLE.lock().unwrap() = Some(spirc);

    events::emit(LRS_EVENT_SESSION_CONNECTED, "{}");
    events::emit(
        LRS_EVENT_PLAYBACK_STARTED,
        &events::json_str(&[("format", "s16le_44k1_stereo")]),
    );

    spirc_task.await;

    // Drop the handle so a subsequent lrs_stop is a no-op and the next
    // run_playback starts with a clean slate.
    *SPIRC_HANDLE.lock().unwrap() = None;
    *SESSION_HANDLE.lock().unwrap() = None;

    events::emit(LRS_EVENT_PLAYBACK_ENDED, "{}");
    Ok(())
}
