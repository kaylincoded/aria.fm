// Package settings persists Aria's user-configurable preferences as JSON
// under the OS config dir. Mirrors the wbit settings.Store pattern: a
// single Store owns the live Settings value, Update(func(*Settings))
// applies an atomic edit + write, Get returns a copy.
//
// For M3.3 the only persisted knob is Cache.AudioLimitBytes (the
// librespot audio-cache LRU cap). M6 will fan the schema out into
// General/Playback/Account/etc. — keeping the JSON shape namespaced
// per-section now means M6 just adds sibling fields without touching
// existing settings.json files.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// DefaultAudioLimitBytes is the audio-cache cap applied when no
// settings.json exists yet (or the user hasn't set the value). 8 GiB
// preserves the pre-M3.3 hardcoded behavior so users on disk don't see
// a sudden LRU eviction on upgrade.
const DefaultAudioLimitBytes uint64 = 8 * 1024 * 1024 * 1024

// dirName is the subdir under os.UserConfigDir() that holds Aria's
// settings file. Distinct from the cache dir (under UserCacheDir).
const dirName = "aria.fm"

// DefaultVolumePercent is the local-playback volume applied when no
// settings.json exists yet. 100% (= full amplitude through the audio
// backend) matches the Spotify-cloud-side volume which Aria pins to MAX so
// the source PCM arrives uncorrupted — local attenuation is the only volume
// control the user sees.
const DefaultVolumePercent = 100

// Settings is the top-level persisted shape. New sections (General,
// Playback, Account, ...) get added as sibling structs; the JSON tag
// becomes a stable section namespace.
type Settings struct {
	Cache    CacheSettings    `json:"cache"`
	Audio    AudioSettings    `json:"audio"`
	Update   UpdateSettings   `json:"update"`
	UI       UISettings       `json:"ui"`
	Playback PlaybackSettings `json:"playback"`
}

// PlaybackSettings holds how playback behaves, as opposed to how it sounds
// (that is AudioSettings).
//
//   - Autoplay: what happens when an album, playlist or queue runs out.
//     "off" stops there; "on" keeps playing similar tracks. Empty means
//     follow the Spotify account's own autoplay setting, which is what
//     aria.fm did before this was configurable — so settings.json files
//     predating the field need no migration and nobody's playback changes
//     under them on upgrade (aria.fm-bq4w).
//
//   - Normalisation: how playback loudness is normalised. "off" leaves the
//     stream at unity, "auto" uses album gain in an album context and track
//     gain otherwise, "album" and "track" pin one of the two. Empty means
//     off, which is what every build through librespot-ffi 0.1.6 did — so,
//     as with Autoplay, an existing settings.json needs no migration and
//     nothing anyone hears changes on upgrade (aria.fm-ny3l).
//
//     Off is the default rather than "auto" despite "auto" being what the
//     Spotify clients do: the pin bump that made this possible is an ABI
//     break, and changing what everyone hears in the same release as an ABI
//     break makes any resulting report impossible to attribute.
type PlaybackSettings struct {
	Autoplay      string `json:"autoplay"`
	Normalisation string `json:"normalisation"`
}

// UISettings holds interface preferences.
//
//   - HotkeyHints: when the hotkey hint caps (sidebar rows, palette
//     commands) render. "always", "hold" (only while Ctrl/⌘ is held),
//     or "never". Default is "hold" — always-on caps turned the sidebar
//     into a keyboard manual (Sally consult, 2026-07-11); the modifier-
//     HUD pattern shows the whole map exactly when a chord is starting.
//     The frontend treats empty/unknown as "hold", so settings.json
//     files predating the field need no migration.
type UISettings struct {
	HotkeyHints string `json:"hotkey_hints"`
	// Theme is the selected palette (Preferences > Appearance, aria.fm-dxxs).
	// One self-describing string: "aria" for the native palette, "omarchy" to
	// follow the desktop, or "builtin:<slug>" / "custom:<slug>". The catalog
	// lives in the frontend, so Go validates the SHAPE and not the slug —
	// rejecting a name this build has not heard of would make a settings file
	// unloadable after a downgrade.
	Theme string `json:"theme"`
}

// UpdateSettings holds self-update preferences.
//
//   - AutoCheck: when true, Aria checks the GitLab releases API for a
//     newer version on launch and surfaces an unobtrusive notice. The
//     manual "Check for updates" button in Preferences ▸ About works
//     regardless of this flag.
//
//   - WhatsNewAutoShow: when true, the What's New modal appears on the
//     first launch after the app updates to a version with authored
//     notes (aria.fm-7lx1). The notes stay reachable on demand from
//     Preferences regardless of this flag.
//
//   - LastSeenVersion: the app version whose notes were last shown (or
//     seeded at install). Not a preference — bookkeeping so the modal
//     fires once per version.
type UpdateSettings struct {
	AutoCheck        bool   `json:"auto_check"`
	WhatsNewAutoShow bool   `json:"whats_new_auto_show"`
	LastSeenVersion  string `json:"last_seen_version"`
}

// CacheSettings holds librespot audio-cache preferences.
//
//   - AudioLimitBytes: LRU cap in bytes for librespot's encrypted audio
//     chunk cache. 0 means unlimited (librespot relies on disk space as
//     the only backstop).
type CacheSettings struct {
	AudioLimitBytes uint64 `json:"audio_limit_bytes"`
}

// AudioSettings holds local audio-pipeline preferences.
//
//   - VolumePercent: local playback volume in 0-100. Aria pins the
//     Spotify-cloud-side volume to 100% so the source PCM arrives at
//     full amplitude; this value attenuates locally only. Persisted so
//     the slider position survives restart.
//
//   - EQ: the optional 10-band parametric equalizer (see internal/audio/eq).
type AudioSettings struct {
	VolumePercent int        `json:"volume_percent"`
	EQ            EQSettings `json:"eq"`
}

// EQSettings holds the parametric-EQ preference (aria.fm-q47y).
//
//   - Enabled: master switch. False = full bypass, samples pass through
//     bit-identical regardless of Gains.
//   - Preset: the named preset the gains came from ("flat", "rock", …).
//     "custom" (or any unknown name) means the user moved sliders
//     directly; Gains is then the source of truth. The name is display
//     metadata only — the DSP always runs off Gains.
//   - Gains: dB per band, ordered like eq.BandFrequencies (31.25 Hz …
//     16 kHz). Clamped to ±eq.MaxGainDB on apply. Fewer than BandCount
//     values leaves trailing bands flat.
type EQSettings struct {
	Enabled bool      `json:"enabled"`
	Preset  string    `json:"preset"`
	Gains   []float64 `json:"gains"`
}

// Defaults returns the Settings used when no settings.json exists yet.
func Defaults() Settings {
	return Settings{
		Cache: CacheSettings{
			AudioLimitBytes: DefaultAudioLimitBytes,
		},
		Audio: AudioSettings{
			VolumePercent: DefaultVolumePercent,
			EQ: EQSettings{
				Enabled: false,
				Preset:  "flat",
				Gains:   make([]float64, 10),
			},
		},
		Update: UpdateSettings{
			AutoCheck:        true,
			WhatsNewAutoShow: true,
		},
		UI: UISettings{
			HotkeyHints: "hold",
			Theme:       "aria",
		},
	}
}

// Store owns the live Settings value and serializes mutations.
type Store struct {
	mu       sync.RWMutex
	settings Settings
	// providers holds each provider's own settings, under "providers.<id>"
	// in settings.json (plan D9). Kept beside Settings, not in it: Settings
	// is what the frontend reads and writes, and a provider's settings are
	// the provider's, opaque to the core (aria.fm-lf48.2).
	providers    map[string]json.RawMessage
	path         string
	createdFresh bool
}

// NewStore loads settings from configDir/settings.json (creating the
// file with defaults if missing). When configDir is empty,
// os.UserConfigDir() + "/aria.fm" is used.
//
// Returns an error only on filesystem failures other than ENOENT —
// users running with HOME unset still get an in-memory Store backed by
// defaults so the app can come up.
func NewStore(configDir string) (*Store, error) {
	if configDir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return nil, fmt.Errorf("settings: resolve config dir: %w", err)
		}
		configDir = filepath.Join(base, dirName)
	}
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return nil, fmt.Errorf("settings: create config dir %q: %w", configDir, err)
	}

	s := &Store{
		settings: Defaults(),
		path:     filepath.Join(configDir, "settings.json"),
	}
	if err := s.load(); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("settings: load %q: %w", s.path, err)
		}
		// No settings.json existed: this is a fresh install. The
		// What's New flow uses this to seed last_seen_version so new
		// users aren't greeted with a changelog (aria.fm-7lx1).
		s.createdFresh = true
		if err := s.save(); err != nil {
			return nil, fmt.Errorf("settings: write defaults %q: %w", s.path, err)
		}
	}
	return s, nil
}

// CreatedFresh reports whether this Store created settings.json (i.e.
// the install had no prior settings). True only on the first run.
func (s *Store) CreatedFresh() bool {
	return s.createdFresh
}

// Get returns the current Settings by value (callers cannot mutate).
func (s *Store) Get() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings
}

// Update applies fn under the write lock and persists the result. fn is
// passed a pointer to the live Settings struct; mutations are atomic
// from the caller's perspective.
func (s *Store) Update(fn func(*Settings)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.settings)
	return s.save()
}

// Path returns the absolute path of the settings file. Used for the
// Preferences UI footer "settings stored at …".
func (s *Store) Path() string {
	return s.path
}

func (s *Store) load() error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}
	// Load into a copy so a partial decode doesn't clobber defaults.
	var next Settings
	if err := json.Unmarshal(data, &next); err != nil {
		return fmt.Errorf("decode: %w", err)
	}
	// Coalesce missing fields against defaults so older settings.json
	// files (from before a new field was added) still come up sane.
	if next.Cache.AudioLimitBytes == 0 {
		// A persisted 0 is *intentional* (= unlimited per FFI contract).
		// Distinguish "field absent" from "field set to 0" by checking
		// the raw JSON — if the cache key was never written we assume
		// the user hasn't customized and apply the default.
		if !hasJSONKey(data, "cache", "audio_limit_bytes") {
			next.Cache.AudioLimitBytes = DefaultAudioLimitBytes
		}
	}
	// audio.volume_percent: 0 is a legitimate setting (mute), so only
	// fall back to the default when the field is genuinely absent from
	// the persisted JSON (older settings.json from before the field
	// existed).
	if next.Audio.VolumePercent == 0 && !hasJSONKey(data, "audio", "volume_percent") {
		next.Audio.VolumePercent = DefaultVolumePercent
	}
	// audio.eq: settings.json files predating the EQ decode to an empty
	// preset name, which is never valid — coalesce to the (disabled,
	// flat) defaults. Gains shorter than the band count are padded when
	// applied (see App.applyEQ).
	if next.Audio.EQ.Preset == "" {
		next.Audio.EQ = Defaults().Audio.EQ
	}
	// update.whats_new_auto_show: off (false) is a legitimate setting,
	// so only fall back to the default when the field is genuinely
	// absent (older settings.json from before What's New existed).
	if !next.Update.WhatsNewAutoShow && !hasJSONKey(data, "update", "whats_new_auto_show") {
		next.Update.WhatsNewAutoShow = true
	}
	s.settings = next

	var top struct {
		Providers map[string]json.RawMessage `json:"providers"`
	}
	if err := json.Unmarshal(data, &top); err != nil {
		return fmt.Errorf("decode providers: %w", err)
	}
	// Compact, so a provider reads back exactly what it wrote, whatever
	// indentation the file was saved with.
	for id, raw := range top.Providers {
		top.Providers[id] = compact(raw)
	}
	s.providers = top.Providers
	return nil
}

func compact(raw json.RawMessage) json.RawMessage {
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil {
		return raw
	}
	return b.Bytes()
}

// Provider returns a provider's own settings as stored, or nil when it has
// none. The core never interprets them.
func (s *Store) Provider(id string) json.RawMessage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append(json.RawMessage(nil), s.providers[id]...)
}

// SetProvider replaces a provider's settings, which must be a JSON object,
// and persists them. Nil removes them.
func (s *Store) SetProvider(id string, raw json.RawMessage) error {
	if id == "" {
		return errors.New("settings: provider id required")
	}
	if raw != nil {
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
			return fmt.Errorf("settings: provider %q: settings must be a JSON object", id)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if raw == nil {
		delete(s.providers, id)
	} else {
		if s.providers == nil {
			s.providers = map[string]json.RawMessage{}
		}
		s.providers[id] = compact(raw)
	}
	return s.save()
}

// hasJSONKey reports whether the given dotted key path is present in
// the raw JSON document. Cheap re-parse; only called from load().
func hasJSONKey(data []byte, section, key string) bool {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return false
	}
	raw, ok := top[section]
	if !ok {
		return false
	}
	var inner map[string]json.RawMessage
	if err := json.Unmarshal(raw, &inner); err != nil {
		return false
	}
	_, ok = inner[key]
	return ok
}

func (s *Store) save() error {
	data, err := json.MarshalIndent(s.settings, "", "  ")
	if err != nil {
		return fmt.Errorf("encode: %w", err)
	}
	if len(s.providers) > 0 {
		// Settings plus the providers namespace, as one document.
		var doc map[string]json.RawMessage
		if err := json.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("encode: %w", err)
		}
		if doc["providers"], err = json.Marshal(s.providers); err != nil {
			return fmt.Errorf("encode providers: %w", err)
		}
		if data, err = json.MarshalIndent(doc, "", "  "); err != nil {
			return fmt.Errorf("encode: %w", err)
		}
	}
	// Write to a sibling tempfile then rename so a crash mid-write
	// doesn't truncate the user's settings.
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write %q: %w", tmp, err)
	}
	if err := renameFile(tmp, s.path); err != nil {
		return fmt.Errorf("rename %q -> %q: %w", tmp, s.path, err)
	}
	return nil
}
