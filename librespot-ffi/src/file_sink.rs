//! FileSink — a `librespot_playback::audio_backend::Sink` impl that
//! writes raw PCM frames to a file path. Used for C.5 validation
//! (ffplay reads the resulting .raw to confirm audio decode works
//! end-to-end through the FFI).
//!
//! Later milestones replace this with a callback-fed sink that hands
//! PCM bytes to a Go-supplied buffer. For now the file dump is enough
//! to prove the wiring.

use std::fs::{File, OpenOptions};
use std::io::Write;
use std::path::PathBuf;
use std::time::{Duration, Instant};

use librespot_playback::audio_backend::{Open, Sink, SinkAsBytes, SinkError, SinkResult};
use librespot_playback::config::AudioFormat;
use librespot_playback::convert::Converter;
use librespot_playback::decoder::AudioPacket;

// 44.1 kHz, 16-bit, stereo. Used to pace file writes so the Player
// doesn't decode entire tracks in milliseconds (which makes Spotify
// Connect skip to the next track immediately). Real audio backends get
// this paving from the hardware sample clock; a file has none, so we
// emulate it.
const SAMPLE_RATE_HZ: u64 = 44_100;
const CHANNELS: u64 = 2;
const BYTES_PER_SAMPLE: u64 = 2;
const BYTES_PER_SEC: u64 = SAMPLE_RATE_HZ * CHANNELS * BYTES_PER_SAMPLE;

pub struct FileSink {
    path: PathBuf,
    file: Option<File>,
    #[allow(dead_code)]
    format: AudioFormat,
    started_at: Option<Instant>,
    bytes_written: u64,
}

impl Open for FileSink {
    fn open(device: Option<String>, format: AudioFormat) -> Self {
        let path = device.unwrap_or_else(|| "/tmp/aria.raw".to_string());
        log::info!("FileSink::open path={path} format={format:?}");
        FileSink {
            path: path.into(),
            file: None,
            format,
            started_at: None,
            bytes_written: 0,
        }
    }
}

impl Sink for FileSink {
    fn start(&mut self) -> SinkResult<()> {
        let f = OpenOptions::new()
            .create(true)
            .write(true)
            .truncate(true)
            .open(&self.path)
            .map_err(|e| SinkError::ConnectionRefused(e.to_string()))?;
        self.file = Some(f);
        log::info!("FileSink::start opened {}", self.path.display());
        Ok(())
    }

    fn stop(&mut self) -> SinkResult<()> {
        if let Some(mut f) = self.file.take() {
            let _ = f.flush();
            log::info!("FileSink::stop closed {}", self.path.display());
        }
        Ok(())
    }

    fn write(&mut self, packet: AudioPacket, converter: &mut Converter) -> SinkResult<()> {
        // librespot 0.8 doesn't pub-export its sink_as_bytes! macro, so we
        // inline the AudioFormat::S16 arm — the only format we configure.
        match packet {
            AudioPacket::Samples(samples) => {
                let samples_s16: Vec<i16> = converter.f64_to_s16(&samples);
                // Safety: &[i16] of length N covers exactly N*2 bytes of
                // the same allocation, alignment is preserved (alignof(u8)
                // = 1, divides alignof(i16) = 2). Pure POD.
                let bytes: &[u8] = unsafe {
                    std::slice::from_raw_parts(
                        samples_s16.as_ptr() as *const u8,
                        std::mem::size_of_val(&*samples_s16),
                    )
                };
                self.write_bytes(bytes)
            }
            AudioPacket::Raw(samples) => self.write_bytes(&samples),
        }
    }
}

impl SinkAsBytes for FileSink {
    fn write_bytes(&mut self, data: &[u8]) -> SinkResult<()> {
        let f = self
            .file
            .as_mut()
            .ok_or_else(|| SinkError::NotConnected("FileSink not started".into()))?;
        f.write_all(data)
            .map_err(|e| SinkError::OnWrite(e.to_string()))?;
        self.bytes_written += data.len() as u64;

        // Throttle to realtime. Without this, Player decodes audio as fast
        // as the file accepts it, and Spotify Connect interprets the
        // resulting "ahead-of-clock" position as track-finished, skipping
        // to the next track within milliseconds.
        let started = *self.started_at.get_or_insert_with(Instant::now);
        let expected_us = self.bytes_written.saturating_mul(1_000_000) / BYTES_PER_SEC;
        let expected = Duration::from_micros(expected_us);
        let elapsed = started.elapsed();
        if let Some(remaining) = expected.checked_sub(elapsed) {
            // Sink callbacks run on librespot's player thread (not a tokio
            // worker), so std::thread::sleep is fine here.
            std::thread::sleep(remaining);
        }
        Ok(())
    }
}
