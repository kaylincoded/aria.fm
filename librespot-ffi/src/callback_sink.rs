//! CallbackSink — a `librespot_playback::audio_backend::Sink` impl that
//! hands raw s16le interleaved stereo @ 44.1 kHz packets to a caller-
//! registered C callback. The intended consumer is Aria's Go side via
//! purego: Rust calls the callback synchronously per packet, and the
//! Go end either blocks (real audio backend = natural backpressure) or
//! returns immediately (no consumer = we fall back to realtime pacing).
//!
//! Pacing rationale (preserved from the prior FileSink): librespot's
//! Player expects its sink to provide natural backpressure via a hardware
//! sample clock. If a sink consumes data faster than realtime, Spotify
//! Connect interprets the "ahead-of-clock" position as track-finished and
//! immediately skips to the next track. When a Go callback blocks on its
//! ring buffer the sleep below evaluates to zero and is free; when no
//! callback is registered (or it returns instantly) the sleep paces us
//! back to wall-clock rate.

use std::sync::Mutex;
use std::time::{Duration, Instant};

use librespot_playback::audio_backend::{Open, Sink, SinkAsBytes, SinkResult};
use librespot_playback::config::AudioFormat;
use librespot_playback::convert::Converter;
use librespot_playback::decoder::AudioPacket;

/// C-ABI signature of the registered PCM consumer.
///
/// `ptr` points to `len` bytes of s16le interleaved stereo PCM at
/// 44.1 kHz. The buffer is valid only for the duration of the call;
/// the callee must copy if it needs to retain the bytes.
pub type PcmCb = unsafe extern "C" fn(ptr: *const u8, len: usize);

/// Global registration slot. Mirrors the EVENT_CB pattern in events.rs:
/// one process, one consumer.
pub static PCM_CB: Mutex<Option<PcmCb>> = Mutex::new(None);

// 44.1 kHz, 16-bit, stereo — librespot's default S16 path.
const SAMPLE_RATE_HZ: u64 = 44_100;
const CHANNELS: u64 = 2;
const BYTES_PER_SAMPLE: u64 = 2;
const BYTES_PER_SEC: u64 = SAMPLE_RATE_HZ * CHANNELS * BYTES_PER_SAMPLE;

pub struct CallbackSink {
    #[allow(dead_code)]
    format: AudioFormat,
    started_at: Option<Instant>,
    bytes_written: u64,
}

impl Open for CallbackSink {
    fn open(_device: Option<String>, format: AudioFormat) -> Self {
        log::info!("CallbackSink::open format={format:?}");
        CallbackSink {
            format,
            started_at: None,
            bytes_written: 0,
        }
    }
}

impl Sink for CallbackSink {
    fn start(&mut self) -> SinkResult<()> {
        log::info!("CallbackSink::start");
        Ok(())
    }

    fn stop(&mut self) -> SinkResult<()> {
        log::info!(
            "CallbackSink::stop bytes_written={} (~{:.1}s)",
            self.bytes_written,
            self.bytes_written as f64 / BYTES_PER_SEC as f64
        );
        Ok(())
    }

    fn write(&mut self, packet: AudioPacket, converter: &mut Converter) -> SinkResult<()> {
        // librespot 0.8 doesn't pub-export its sink_as_bytes! macro; inline
        // the AudioFormat::S16 arm — the only format we configure (see
        // playback.rs Player::new wiring).
        match packet {
            AudioPacket::Samples(samples) => {
                let samples_s16: Vec<i16> = converter.f64_to_s16(&samples);
                // Safety: &[i16] of length N covers exactly N*2 bytes of
                // the same allocation; alignof(u8)=1 divides alignof(i16)=2.
                // Pure POD, no interior pointers.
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

impl SinkAsBytes for CallbackSink {
    fn write_bytes(&mut self, data: &[u8]) -> SinkResult<()> {
        // Snapshot the fn pointer with the lock held, drop the lock, then
        // call — so a callback that re-enters lrs_register_pcm_callback
        // can't deadlock against us.
        let cb = { *PCM_CB.lock().unwrap() };
        if let Some(cb) = cb {
            // Safety: cb was registered by the Go caller as a valid
            // extern "C" fn pointer (via purego.NewCallback). data is a
            // live slice for the duration of the call. The callback is
            // contracted not to retain the pointer past return.
            unsafe { cb(data.as_ptr(), data.len()) };
        }
        self.bytes_written += data.len() as u64;

        // Realtime pacing fallback. When a Go callback exists and blocks
        // naturally on its ring buffer, expected_us <= elapsed and
        // checked_sub returns None — this branch is free. When no
        // callback is registered, this is what keeps Spotify Connect from
        // skipping every track within milliseconds.
        let started = *self.started_at.get_or_insert_with(Instant::now);
        let expected_us = self.bytes_written.saturating_mul(1_000_000) / BYTES_PER_SEC;
        let expected = Duration::from_micros(expected_us);
        let elapsed = started.elapsed();
        if let Some(remaining) = expected.checked_sub(elapsed) {
            // Sink callbacks run on librespot's player thread, not a tokio
            // worker, so std::thread::sleep is fine here.
            std::thread::sleep(remaining);
        }
        Ok(())
    }
}
