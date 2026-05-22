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
use librespot_playback::player::Player;

use crate::callback_sink::CallbackSink;
use crate::events::{
    self, LRS_EVENT_CREDENTIALS_RECEIVED, LRS_EVENT_PLAYBACK_ENDED, LRS_EVENT_PLAYBACK_STARTED,
    LRS_EVENT_SESSION_CONNECTED,
};

pub type DynErr = Box<dyn std::error::Error + Send + Sync>;

/// 8 GiB hard cap on the audio cache. Enforced by librespot's `FsSizeLimiter`
/// (LRU eviction). M6 will surface this as a user-configurable preference;
/// for M3.2 the cap is hardcoded.
const AUDIO_CACHE_LIMIT_BYTES: u64 = 8 * 1024 * 1024 * 1024;

/// Controller-mode entrypoint. Builds credentials from the user's OAuth
/// access token and hands off to `run_playback`. The token must carry the
/// scopes librespot needs to authenticate against the Spotify AP (the
/// PKCE OAuth flow in internal/auth grants these).
///
/// `cache_root`: when Some, librespot writes its audio cache under
/// `<cache_root>/audio` and persists soft-mixer volume under
/// `<cache_root>/volume`. Credentials slot is intentionally skipped —
/// Aria's Go side already persists OAuth tokens via the OS keyring.
pub async fn run_with_token(
    name: String,
    cfg: SessionConfig,
    access_token: String,
    cache_root: Option<PathBuf>,
) -> Result<(), DynErr> {
    let creds = Credentials::with_access_token(access_token);
    events::emit(LRS_EVENT_CREDENTIALS_RECEIVED, "{}");
    run_playback(name, cfg, creds, cache_root).await
}

async fn run_playback(
    name: String,
    cfg: SessionConfig,
    creds: Credentials,
    cache_root: Option<PathBuf>,
) -> Result<(), DynErr> {
    // Per librespot's main.rs: do NOT call session.connect() up-front —
    // Spirc::new(..., creds, ...) drives the AP authentication itself.
    // Calling connect separately leaves the session in a half-connected
    // state and Spirc fails with SessionError::NotConnected.
    let cache = cache_root.and_then(|root| {
        let volume = root.join("volume");
        let audio = root.join("audio");
        match Cache::new(
            None::<PathBuf>,
            Some(volume),
            Some(audio),
            Some(AUDIO_CACHE_LIMIT_BYTES),
        ) {
            Ok(c) => {
                log::info!("librespot-ffi: cache enabled at {root:?} (audio cap {AUDIO_CACHE_LIMIT_BYTES} bytes)");
                Some(c)
            }
            Err(e) => {
                log::warn!("librespot-ffi: cache init failed at {root:?}: {e} — running uncached");
                None
            }
        }
    });
    let session = Session::new(cfg, cache);

    let mixer = Arc::new(SoftMixer::open(MixerConfig::default())?);
    let mixer_for_spirc: Arc<dyn Mixer> = mixer.clone();

    let player_cfg = PlayerConfig::default();
    let format = AudioFormat::S16;
    let player = Player::new(player_cfg, session.clone(), mixer.get_soft_volume(), move || {
        Box::new(CallbackSink::open(None, format))
    });

    let connect_cfg = ConnectConfig {
        name,
        device_type: DeviceType::Computer,
        ..Default::default()
    };

    let (_spirc, spirc_task) =
        Spirc::new(connect_cfg, session, creds, player, mixer_for_spirc).await?;

    events::emit(LRS_EVENT_SESSION_CONNECTED, "{}");
    events::emit(
        LRS_EVENT_PLAYBACK_STARTED,
        &events::json_str(&[("format", "s16le_44k1_stereo")]),
    );

    spirc_task.await;
    events::emit(LRS_EVENT_PLAYBACK_ENDED, "{}");
    Ok(())
}
