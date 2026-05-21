//! Playback orchestration: take a `Credentials` yielded by Discovery
//! and bring up a full Spotify Connect session — Session, Player wired
//! to FileSink, Spirc event loop.
//!
//! Single-session: once playback is running we ignore further Discovery
//! credentials.

use std::sync::Arc;

use futures_util::StreamExt;
use librespot_connect::{ConnectConfig, Spirc};
use librespot_core::config::DeviceType;
use librespot_core::{Session, SessionConfig};
use librespot_discovery::Discovery;
use librespot_playback::audio_backend::Open;
use librespot_playback::config::{AudioFormat, PlayerConfig};
use librespot_playback::mixer::{Mixer, MixerConfig, softmixer::SoftMixer};
use librespot_playback::player::Player;

use crate::events::{
    self, LRS_EVENT_CREDENTIALS_RECEIVED, LRS_EVENT_PLAYBACK_ENDED, LRS_EVENT_PLAYBACK_STARTED,
    LRS_EVENT_SESSION_CONNECTED, LRS_EVENT_ZEROCONF_STOPPED,
};
use crate::file_sink::FileSink;

pub type DynErr = Box<dyn std::error::Error + Send + Sync>;

/// Runs Discovery once, takes the first Credentials yielded, and hands
/// off to `run_playback`. Subsequent Discovery yields are ignored.
pub async fn run_discovery_and_playback(
    name: String,
    cfg: SessionConfig,
    pcm_path: String,
) -> Result<(), DynErr> {
    let mut discovery = Discovery::builder(cfg.device_id.clone(), cfg.client_id.clone())
        .name(name.clone())
        .device_type(DeviceType::Computer)
        .launch()?;

    let creds = loop {
        match discovery.next().await {
            Some(c) => break c,
            None => return Err("discovery stream ended without credentials".into()),
        }
    };

    let username = creds.username.clone().unwrap_or_default();
    log::info!("discovery: credentials received for username={username}");
    events::emit(
        LRS_EVENT_CREDENTIALS_RECEIVED,
        &events::json_str(&[("username", &username)]),
    );

    // Drop the discovery responder once we have credentials. Phone will
    // talk to us via Spirc/AP from here on; no need to keep advertising.
    discovery.shutdown().await;
    events::emit(LRS_EVENT_ZEROCONF_STOPPED, "{}");

    run_playback(name, cfg, creds, pcm_path).await
}

async fn run_playback(
    name: String,
    cfg: SessionConfig,
    creds: librespot_discovery::Credentials,
    pcm_path: String,
) -> Result<(), DynErr> {
    // Per librespot's main.rs: do NOT call session.connect() up-front —
    // Spirc::new(..., creds, ...) drives the AP authentication itself.
    // Calling connect separately leaves the session in a half-connected
    // state and Spirc fails with SessionError::NotConnected.
    let session = Session::new(cfg, None);

    let mixer = Arc::new(SoftMixer::open(MixerConfig::default())?);
    let mixer_for_spirc: Arc<dyn Mixer> = mixer.clone();

    let player_cfg = PlayerConfig::default();
    let format = AudioFormat::S16;
    let pcm_path_for_sink = pcm_path.clone();
    let player = Player::new(player_cfg, session.clone(), mixer.get_soft_volume(), move || {
        Box::new(FileSink::open(Some(pcm_path_for_sink.clone()), format))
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
        &events::json_str(&[("pcm_path", &pcm_path), ("format", "s16le_44k1_stereo")]),
    );

    spirc_task.await;
    events::emit(LRS_EVENT_PLAYBACK_ENDED, "{}");
    Ok(())
}
