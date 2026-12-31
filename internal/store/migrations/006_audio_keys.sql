-- Audio keys remembered between sessions (aria.fm-dpa4.9). One row per audio
-- file; sealed is the key encrypted with AES-256-GCM under a master key held
-- in the OS keyring (internal/audiokeys). Never a plain key.
CREATE TABLE IF NOT EXISTS audio_keys (
  file    BLOB PRIMARY KEY,
  sealed  BLOB NOT NULL,
  kept_at INTEGER NOT NULL
);
