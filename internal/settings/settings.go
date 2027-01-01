// Package settings persists aria.fm's user preferences as JSON under the OS
// config dir. A single Store owns the live Settings value; Update applies an
// atomic edit + write and Get returns a copy.
package settings

import (
	"aria.fm/internal/profile"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// DefaultAudioLimitBytes is the audio-cache cap applied when no
// settings.json exists yet (or the user hasn't set the value).
const DefaultAudioLimitBytes uint64 = 8 * 1024 * 1024 * 1024

// dirName is the subdir under os.UserConfigDir() that holds the settings
// file. Distinct from the cache dir (under UserCacheDir). Each profile has
// its own (aria.fm-lvd1).
func dirName() string { return profile.ID() }

// DefaultVolumePercent is the local-playback volume applied when no
// settings.json exists yet. The cloud-side volume is pinned to max, so local
// attenuation is the only volume control the user sees.
const DefaultVolumePercent = 100

// Settings is the top-level persisted shape. Each JSON tag is a stable
// section namespace; new sections are added as sibling structs.
type Settings struct {
	Cache    CacheSettings    `json:"cache"`
	Audio    AudioSettings    `json:"audio"`
	Update   UpdateSettings   `json:"update"`
	UI       UISettings       `json:"ui"`
	Playback PlaybackSettings `json:"playback"`
	History  HistorySettings  `json:"history"`
	Account  AccountSettings  `json:"account"`
	// Integrations are the services aria.fm tells about what it plays
	// (aria.fm-becq, aria.fm-o7x6).
	Integrations IntegrationsSettings `json:"integrations"`
}

// IntegrationsSettings is what the listener linked and turned on. The
// credentials are in the system keyring, never here.
type IntegrationsSettings struct {
	LastFM       ScrobbleSettings `json:"lastfm"`
	ListenBrainz ScrobbleSettings `json:"listenbrainz"`
	// DiscordPresence shows what is playing on the listener's Discord
	// profile. Off unless turned on: Discord's own connection to the music
	// service may already show a status.
	DiscordPresence bool `json:"discord_presence,omitempty"`
}

// ScrobbleSettings is one scrobbling service.
//
//   - User: the account linked, as the service named it; empty when none.
//   - Paused: the listener turned sending off. The zero value sends, so a
//     service connected is a service in use.
//   - Server: a self-hosted server's address (ListenBrainz only); empty is
//     the service's own.
//   - LinkedAtMs: when it was linked; plays from before it are the backlog
//     a backfill may send, plays after it were sent as they happened.
//   - BackfillDone: the backlog was sent or turned down, so it is offered
//     once.
type ScrobbleSettings struct {
	User         string `json:"user,omitempty"`
	Paused       bool   `json:"paused,omitempty"`
	Server       string `json:"server,omitempty"`
	LinkedAtMs   int64  `json:"linked_at_ms,omitempty"`
	BackfillDone bool   `json:"backfill_done,omitempty"`
}

// AccountSettings is how the listener signs in (aria.fm-gq6v).
//
//   - ClientID: the app id they registered with the service themselves. Empty
//     means aria.fm's own, so older files need no migration. It is no secret:
//     it is in the address of every consent page.
type AccountSettings struct {
	ClientID string `json:"client_id,omitempty"`
}

// HistorySettings is the listener's say over their play log, which is
// stored on this machine and nowhere else (aria.fm-wl67.13).
//
//   - Off: record nothing. The zero value records, so a file from before
//     the play log needs no migration and reads as the default.
type HistorySettings struct {
	Off bool `json:"off"`
}

// PlaybackSettings holds how playback behaves, as opposed to how it sounds
// (that is AudioSettings).
//
//   - Autoplay: what happens when an album, playlist or queue runs out.
//     "off" stops there; "on" keeps playing similar tracks. Empty means
//     follow the Spotify account's own autoplay setting, so older files need
//     no migration (aria.fm-bq4w).
//
//   - Normalisation: how playback loudness is normalized. "off" leaves the
//     stream at unity, "auto" uses album gain in an album context and track
//     gain otherwise, "album" and "track" pin one of the two. Empty means
//     off, so older files need no migration (aria.fm-ny3l). Off rather than
//     the Spotify clients' "auto" so the default sound didn't change in the
//     same release as an ABI break.
//
//   - VolumeLevel: how loud normalization aims, "loud" or "quiet"; empty
//     and anything else is normal, the level a file from before the choice
//     already played at (aria.fm-0hrx.17). It does nothing while
//     Normalisation is off.
//
//   - ExplicitOff: skip songs the service marks explicit. The zero value
//     plays them, so older files need no migration and nothing changes
//     for anyone who has not asked (aria.fm-0hrx.14). This is aria.fm's
//     own switch, apart from the account's.
//
//   - Crossfade: seconds one song fades into the next, 0 (the zero value,
//     so older files need no migration) for not at all, at most 12
//     (aria.fm-0hrx.12).
type PlaybackSettings struct {
	Autoplay      string `json:"autoplay"`
	Normalisation string `json:"normalisation"`
	ExplicitOff   bool   `json:"explicit_off,omitempty"`
	VolumeLevel   string `json:"volume_level,omitempty"`
	Crossfade     int    `json:"crossfade,omitempty"`
	// Soloist plays through the service's own player, for an account that
	// is refused audio here (aria.fm-hlxw).
	Soloist bool `json:"soloist,omitempty"`
	// SoloistAsked is that the listener was offered it and said not now.
	SoloistAsked bool `json:"soloist_asked,omitempty"`
}

// UISettings holds interface preferences.
//
//   - HotkeyHints: when the hotkey hint caps (sidebar rows, palette
//     commands) render. "always", "hold" (only while Ctrl/⌘ is held),
//     or "never". Default is "hold": always-on caps turn the sidebar into
//     a keyboard manual. The UI treats empty/unknown as "hold".
type UISettings struct {
	HotkeyHints string `json:"hotkey_hints"`
	// Theme is the selected palette (Preferences > Appearance, aria.fm-dxxs).
	// One self-describing string: "aria" for the native palette,
	// "aria-light" for its light counterpart, "omarchy" to follow the desktop, or "builtin:<slug>" / "custom:<slug>". The catalog
	// lives in the UI, so this validates the SHAPE and not the slug;
	// rejecting an unknown name would make the file unloadable after a
	// downgrade.
	Theme string `json:"theme"`
	// CoverColorOff turns off color from the cover (Preferences >
	// Appearance, aria.fm-kw5t.1): the window then wears the theme's own
	// ground and accent whatever plays, as every theme but aria.fm's own two
	// does either way (aria.fm-kw5t.7). Stored as the opt-out so an absent
	// key, every file written before it, is on.
	CoverColorOff bool `json:"cover_color_off,omitempty"`
	// MediaControls is whether the app shows in the system's media
	// controls and answers its media keys (Preferences > General,
	// aria.fm-0hrx.22). On unless switched off: false is a real setting,
	// so only an absent key gets the default.
	MediaControls bool `json:"media_controls"`
	// HiddenLibraryTabs are the Library's tabs the listener took off its
	// page (Preferences > Library, aria.fm-4ppe.4), by LibraryTabs' names.
	// A name this build doesn't know is kept: a newer one wrote it.
	HiddenLibraryTabs []string `json:"hidden_library_tabs,omitempty"`
}

// LibraryTabs are the Library's tabs, in the order the page shows them.
var LibraryTabs = []string{"songs", "albums", "artists", "playlists", "podcasts"}

// UpdateSettings holds self-update preferences.
//
//   - AutoCheck: when true, the app checks the GitLab releases API for a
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
//
//   - Channel: the releases this install follows, "stable" or "beta"
//     (aria.fm-pekr.2). Empty means none was chosen, and the install
//     follows the channel its build came from (updater.EffectiveChannel),
//     so older files need no migration. Unknown values read as empty.
type UpdateSettings struct {
	AutoCheck        bool   `json:"auto_check"`
	WhatsNewAutoShow bool   `json:"whats_new_auto_show"`
	LastSeenVersion  string `json:"last_seen_version"`
	Channel          string `json:"channel,omitempty"`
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
//   - VolumePercent: local playback volume in 0-100. The cloud-side
//     volume is pinned to 100%; this value attenuates locally only.
//
//   - EQ: the optional 10-band parametric equalizer (see internal/audio/eq).
//
//   - EQCurves: the curves the listener saved by name, oldest first
//     (aria.fm-0hrx.19). Beside EQ and not in it: EQ is replaced whole on
//     every fader move.
//
//   - Mono: play the mean of the two channels in both (aria.fm-0hrx.17).
type AudioSettings struct {
	VolumePercent int        `json:"volume_percent"`
	EQ            EQSettings `json:"eq"`
	EQCurves      []EQCurve  `json:"eq_curves,omitempty"`
	Mono          bool       `json:"mono,omitempty"`
}

// EQSettings holds the parametric-EQ preference (aria.fm-q47y).
//
//   - Enabled: master switch. False = full bypass, samples pass through
//     bit-identical regardless of Gains.
//   - Preset: the named preset the gains came from ("flat", "rock", …).
//     "custom" (or any unknown name) means the user moved sliders
//     directly. The name is display metadata only; the DSP always runs
//     off Gains.
//   - Gains: dB per band, ordered like eq.BandFrequencies (31.25 Hz …
//     16 kHz). Clamped to ±eq.MaxGainDB on apply. Fewer than BandCount
//     values leaves trailing bands flat.
type EQSettings struct {
	Enabled bool      `json:"enabled"`
	Preset  string    `json:"preset"`
	Gains   []float64 `json:"gains"`
}

// EQCurve is an equalizer curve saved under a name of the listener's own:
// dB per band, ordered as EQSettings.Gains is. EQSettings.Preset holds the
// name while the curve is the one playing.
type EQCurve struct {
	Name  string    `json:"name"`
	Gains []float64 `json:"gains"`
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
			HotkeyHints:   "hold",
			Theme:         "aria",
			MediaControls: true,
		},
	}
}

// Store owns the live Settings value and serializes mutations.
type Store struct {
	mu       sync.RWMutex
	settings Settings
	// providers holds each provider's own settings, under "providers.<id>"
	// in settings.json (plan D9). Kept out of Settings, which the UI
	// reads and writes; they are opaque to the core (aria.fm-lf48.2).
	providers    map[string]json.RawMessage
	path         string
	createdFresh bool
	// recovery is what Open did in place of a normal load; frozen, when set,
	// is why save must not write (aria.fm-i24e.19.13).
	recovery *Recovery
	frozen   error
}

// Recovery is what Open did when settings.json could not be loaded or
// written, for the app to tell the user once (aria.fm-i24e.19.13).
type Recovery struct {
	// Path is where settings.json lives, "" when no config dir resolved.
	Path string
	// Err is the failure that led here.
	Err error
	// Unreadable: a settings.json was there and did not load.
	Unreadable bool
	// MovedTo is where that file is now. Empty when there was none, or when
	// it could not be moved and so sits untouched at Path.
	MovedTo string
	// Unsaved: nothing can be written this run, so the store holds the
	// defaults in memory and every Update reports a failure.
	Unsaved bool
}

// Open is NewStore for a host that has to come up whatever is on disk: it
// always returns a store (aria.fm-i24e.19.13). A settings.json that does not
// load is moved aside, never deleted and never written over, and the store
// starts from the defaults; a config dir that cannot be written gives a store
// that holds the defaults in memory. Recovery says which, if either.
func Open(configDir string) *Store {
	s := &Store{settings: Defaults()}
	if configDir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			err = fmt.Errorf("settings: resolve config dir: %w", err)
			s.frozen = err
			s.recovery = &Recovery{Err: err, Unsaved: true}
			return s
		}
		configDir = filepath.Join(base, dirName())
	}
	s.path = filepath.Join(configDir, "settings.json")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		err = fmt.Errorf("settings: create config dir %q: %w", configDir, err)
		s.frozen = err
		s.recovery = &Recovery{Path: s.path, Err: err, Unsaved: true}
		return s
	}
	err := s.load()
	if err == nil {
		return s
	}
	rec := &Recovery{Path: s.path}
	if !errors.Is(err, fs.ErrNotExist) {
		// load may have stopped halfway (the providers namespace decodes
		// second): nothing of an unloadable file is kept.
		s.settings, s.providers = Defaults(), nil
		rec.Unreadable = true
		rec.Err = fmt.Errorf("settings: load %q: %w", s.path, err)
		moved, merr := moveAside(s.path)
		if merr != nil {
			// It stays where it is, so nothing may be written over it.
			s.frozen = fmt.Errorf("settings: %q could not be read or moved aside: %w", s.path, merr)
			rec.Unsaved = true
			s.recovery = rec
			return s
		}
		rec.MovedTo = moved
	}
	// As a fresh install: What's New seeds last_seen_version from this, so
	// neither a new user nor one whose file was just set aside is greeted
	// with a changelog (aria.fm-7lx1).
	s.createdFresh = true
	if err := s.save(); err != nil {
		rec.Unsaved = true
		if rec.Err == nil {
			rec.Err = fmt.Errorf("settings: write defaults %q: %w", s.path, err)
		}
	}
	if rec.Unreadable || rec.Unsaved {
		s.recovery = rec
	}
	return s
}

// Recovery reports what Open had to do instead of loading settings.json, nil
// when it loaded, or was created, as usual.
func (s *Store) Recovery() *Recovery {
	return s.recovery
}

// moveAside renames an unloadable settings.json to a sibling that no later
// save touches, and returns the new path. The name keeps .json so the file
// still opens as what it is.
func moveAside(path string) (string, error) {
	base := strings.TrimSuffix(path, ".json") + ".unreadable-" + time.Now().UTC().Format("20060102T150405Z")
	for n := 1; n <= 100; n++ {
		to := base + ".json"
		if n > 1 {
			to = fmt.Sprintf("%s-%d.json", base, n)
		}
		// os.Rename replaces an existing file: an earlier one set aside in
		// the same second must survive too.
		if _, err := os.Lstat(to); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		if err := renameFile(path, to); err != nil {
			return "", err
		}
		return to, nil
	}
	return "", fmt.Errorf("no free name beside %q", path)
}

// NewStore loads settings from configDir/settings.json (creating the
// file with defaults if missing). When configDir is empty,
// os.UserConfigDir() + "/aria.fm" is used. A missing settings.json is not
// an error; an unresolvable config dir or any other filesystem failure is.
func NewStore(configDir string) (*Store, error) {
	if configDir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return nil, fmt.Errorf("settings: resolve config dir: %w", err)
		}
		configDir = filepath.Join(base, dirName())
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
		// Fresh install: What's New seeds last_seen_version from this so new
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

// Get returns a copy of the current Settings that shares nothing with the
// store: writing into it, the EQ's gains included, changes only the copy
// (aria.fm-i24e.33). The gains used to come out as the store's own array, so
// a band written into what Get returned was in the store with no save, and
// in the file at the next save of anything else.
func (s *Store) Get() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return detached(s.settings)
}

// detached returns v with every reference in it cloned, so the result and v
// can be written independently. Settings has three (TestSettingsCopyIsDeep
// fails when it gains another): the EQ's gains, the curves kept by name
// with the gains of each, and the Library's hidden tabs.
func detached(v Settings) Settings {
	v.Audio.EQ.Gains = slices.Clone(v.Audio.EQ.Gains)
	v.Audio.EQCurves = slices.Clone(v.Audio.EQCurves)
	for i := range v.Audio.EQCurves {
		v.Audio.EQCurves[i].Gains = slices.Clone(v.Audio.EQCurves[i].Gains)
	}
	v.UI.HiddenLibraryTabs = slices.Clone(v.UI.HiddenLibraryTabs)
	return v
}

// Update applies fn under the write lock and persists the result. The edit
// is atomic from the caller's perspective, the write included: when the
// write fails Update returns the error and the store holds what it held
// before, which is what the file holds (aria.fm-i24e.21). It used to keep
// the edit, so Get answered with a value the caller had been told was not
// saved, and the next write that worked saved it after all.
//
// fn is passed a copy, so nothing it does is seen before the write succeeds.
func (s *Store) Update(fn func(*Settings)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	// fn may write into the gains in place, so it gets its own array; and it
	// may leave a slice of the caller's there, so what is kept is detached
	// again (aria.fm-i24e.33).
	prev, next := s.settings, detached(s.settings)
	fn(&next)
	s.settings = detached(next)
	if err := s.save(); err != nil {
		s.settings = prev
		return err
	}
	return nil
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
		// A persisted 0 means unlimited; only an absent key gets the default.
		if !hasJSONKey(data, "cache", "audio_limit_bytes") {
			next.Cache.AudioLimitBytes = DefaultAudioLimitBytes
		}
	}
	// audio.volume_percent: 0 is mute, so only an absent key gets the default.
	if next.Audio.VolumePercent == 0 && !hasJSONKey(data, "audio", "volume_percent") {
		next.Audio.VolumePercent = DefaultVolumePercent
	}
	// audio.eq: an empty preset name is never valid, so it means a file
	// predating the EQ. Short Gains are padded in App.applyEQ.
	if next.Audio.EQ.Preset == "" {
		next.Audio.EQ = Defaults().Audio.EQ
	}
	// update.whats_new_auto_show: false is a real setting, so only an
	// absent key gets the default.
	if !next.Update.WhatsNewAutoShow && !hasJSONKey(data, "update", "whats_new_auto_show") {
		next.Update.WhatsNewAutoShow = true
	}
	// ui.media_controls: the same, for files from before the switch.
	if !next.UI.MediaControls && !hasJSONKey(data, "ui", "media_controls") {
		next.UI.MediaControls = true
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
// and persists them. Nil removes them. As with Update, a write that fails
// leaves the store as it was.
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
	prev, had := s.providers[id]
	if raw == nil {
		delete(s.providers, id)
	} else {
		if s.providers == nil {
			s.providers = map[string]json.RawMessage{}
		}
		s.providers[id] = compact(raw)
	}
	if err := s.save(); err != nil {
		if had {
			s.providers[id] = prev
		} else {
			delete(s.providers, id)
		}
		return err
	}
	return nil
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
	if s.frozen != nil {
		return s.frozen
	}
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
