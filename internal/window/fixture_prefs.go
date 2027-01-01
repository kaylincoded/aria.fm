package window

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"aria.fm/internal/audio/eq"
	"aria.fm/internal/settings"
	"aria.fm/internal/updater"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// The fixture's answers for Preferences and the theme engine
// (aria.fm-epux.7): a settings file, a cache with something in it, an
// account, and an update the About tab can find.

// errFixtureSet is what every setter fails with while failSet is on, so a
// test can see the rollback a failed save does.
var errFixtureSet = errors.New("nope")

// fixtureSettings is what the fixture's settings.json holds. Deliberately
// not Defaults(): a non-default cache cap, hotkey hints and theme prove the
// panes read the file rather than their own initial state.
var fixtureSettings = settings.Settings{
	Cache: settings.CacheSettings{AudioLimitBytes: 8 << 30},
	Audio: settings.AudioSettings{
		VolumePercent: 70,
		EQ:            settings.EQSettings{Enabled: false, Preset: "flat", Gains: make([]float64, 10)},
	},
	Update:   settings.UpdateSettings{AutoCheck: true, WhatsNewAutoShow: true, LastSeenVersion: "v0.5.0"},
	UI:       settings.UISettings{HotkeyHints: "hold", Theme: "aria", MediaControls: true},
	Playback: settings.PlaybackSettings{Autoplay: "", Normalisation: "off"},
}

func (f *fixture) GetSettings() settings.Settings {
	if f.settings == nil {
		cfg := fixtureSettings
		cfg.Audio.EQ.Gains = append([]float64(nil), fixtureSettings.Audio.EQ.Gains...)
		f.settings = &cfg
	}
	return *f.settings
}

func (f *fixture) SettingsPath() string { return "/home/listener/.config/aria.fm/settings.json" }

func (f *fixture) SetTheme(ref string) error {
	f.record("set-theme:" + ref)
	f.GetSettings()
	f.settings.UI.Theme = ref
	return nil
}

func (f *fixture) SetCoverColor(on bool) error {
	f.record("set-cover-color:" + map[bool]string{true: "on", false: "off"}[on])
	if f.failSet {
		return errFixtureSet
	}
	f.GetSettings()
	f.settings.UI.CoverColorOff = !on
	return nil
}

func (f *fixture) SetAllowExplicit(on bool) error {
	f.record("set-allow-explicit:" + map[bool]string{true: "on", false: "off"}[on])
	if f.failSet {
		return errFixtureSet
	}
	f.GetSettings()
	f.settings.Playback.ExplicitOff = !on
	return nil
}

func (f *fixture) SetHotkeyHints(mode string) error {
	f.record("set-hotkey-hints:" + mode)
	f.GetSettings()
	f.settings.UI.HotkeyHints = mode
	return nil
}

// HasMediaControls and SetMediaControls are the switch over the system's
// media controls (aria.fm-0hrx.22). The fixture has a bridge to switch
// unless noMediaControls says it stands for a platform without one.
func (f *fixture) HasMediaControls() bool { return !f.noMediaControls }

func (f *fixture) SetMediaControls(on bool) error {
	if on {
		f.record("set-media-controls:on")
	} else {
		f.record("set-media-controls:off")
	}
	if f.failSet {
		return errFixtureSet
	}
	f.GetSettings()
	f.settings.UI.MediaControls = on
	return nil
}

func (f *fixture) GetUpdateChannel() string {
	f.GetSettings()
	return string(updater.EffectiveChannel(f.settings.Update.Channel, "0.0.0"))
}

func (f *fixture) SetUpdateChannel(channel string) error {
	f.record("set-channel:" + channel)
	if f.failSet {
		return errFixtureSet
	}
	f.GetSettings()
	f.settings.Update.Channel = channel
	return nil
}

// GetInstallSource is the zero source, a self-updating install, unless a
// test sets f.source.
func (f *fixture) GetInstallSource() updater.InstallSource { return f.source }

func (f *fixture) SetAutoCheckUpdates(on bool) error {
	f.record("set-auto-check")
	if f.failSet {
		return errFixtureSet
	}
	f.GetSettings()
	f.settings.Update.AutoCheck = on
	return nil
}

func (f *fixture) SetWhatsNewAutoShow(on bool) error {
	f.record("set-whats-new-auto")
	f.GetSettings()
	f.settings.Update.WhatsNewAutoShow = on
	return nil
}

func (f *fixture) SetAutoplay(mode string) error {
	f.record("set-autoplay:" + mode)
	f.GetSettings()
	f.settings.Playback.Autoplay = mode
	return nil
}

func (f *fixture) SetNormalisation(mode string) error {
	f.record("set-normalisation:" + mode)
	f.GetSettings()
	f.settings.Playback.Normalisation = mode
	return nil
}

func (f *fixture) SetCrossfade(seconds int) error {
	f.record("set-crossfade:" + strconv.Itoa(seconds))
	if f.failSet {
		return errFixtureSet
	}
	f.GetSettings()
	f.settings.Playback.Crossfade = seconds
	return nil
}

// CrossfadeNote is crossfadeNote, which a test sets: "" works.
func (f *fixture) CrossfadeNote() string { return f.crossfadeNote }

func (f *fixture) SetVolumeLevel(level string) error {
	f.record("set-volume-level:" + level)
	if f.failSet {
		return errFixtureSet
	}
	f.GetSettings()
	f.settings.Playback.VolumeLevel = level
	return nil
}

func (f *fixture) SetMonoAudio(on bool) error {
	f.record("set-mono:" + map[bool]string{true: "on", false: "off"}[on])
	if f.failSet {
		return errFixtureSet
	}
	f.GetSettings()
	f.settings.Audio.Mono = on
	return nil
}

func (f *fixture) SetEQ(enabled bool, preset string, gains []float64) error {
	f.record("set-eq:" + preset)
	if f.holdEQ != nil {
		fixtureHold(f.holdEQ)
	}
	if f.failSet {
		return errFixtureSet
	}
	f.GetSettings()
	f.settings.Audio.EQ = settings.EQSettings{Enabled: enabled, Preset: preset, Gains: gains}
	return nil
}

// SaveEQCurve and DeleteEQCurve keep the listener's own curves as App does
// (app/eq.go), without its checks on the name.
func (f *fixture) SaveEQCurve(name string, gains []float64) error {
	f.record("save-eq-curve:" + name)
	if f.failSet {
		return errFixtureSet
	}
	f.GetSettings()
	kept := settings.EQCurve{Name: name, Gains: append([]float64(nil), gains...)}
	curves := slices.Clone(f.settings.Audio.EQCurves)
	if at := slices.IndexFunc(curves, func(c settings.EQCurve) bool { return strings.EqualFold(c.Name, name) }); at >= 0 {
		curves[at] = kept
	} else {
		curves = append(curves, kept)
	}
	f.settings.Audio.EQCurves = curves
	f.settings.Audio.EQ.Preset = name
	f.settings.Audio.EQ.Gains = append([]float64(nil), gains...)
	return nil
}

func (f *fixture) DeleteEQCurve(name string) error {
	f.record("delete-eq-curve:" + name)
	if f.failSet {
		return errFixtureSet
	}
	f.GetSettings()
	f.settings.Audio.EQCurves = slices.DeleteFunc(slices.Clone(f.settings.Audio.EQCurves), func(c settings.EQCurve) bool {
		return strings.EqualFold(c.Name, name)
	})
	if strings.EqualFold(f.settings.Audio.EQ.Preset, name) {
		f.settings.Audio.EQ.Preset = "custom"
	}
	return nil
}

func (f *fixture) GetEQPresets() []eq.Preset { return eq.Presets() }
func (f *fixture) GetEQBands() []float64     { return eq.BandFrequencies[:] }

func (f *fixture) GetCacheStats() types.CacheStats {
	return types.CacheStats{
		Enabled:    true,
		UsedBytes:  96_800_000,
		FileCount:  1284,
		LimitBytes: 8 << 30,
		Path:       "/home/listener/.cache/aria.fm",
		Parts: []types.CachePart{
			{Name: "audio", UsedBytes: 88_200_000, LimitBytes: 8 << 30},
			{Name: "images", UsedBytes: 7_900_000},
			{Name: "metadata", UsedBytes: 700_000},
		},
	}
}

func (f *fixture) UpdateCacheLimit(bytes uint64) error {
	f.record("cache-limit")
	f.GetSettings()
	f.settings.Cache.AudioLimitBytes = bytes
	return nil
}

func (f *fixture) ClearCache() error { f.record("clear-cache"); return nil }

func (f *fixture) GetAccountProfile() (*webapi.CurrentUser, error) {
	return &webapi.CurrentUser{
		ID:          "listener",
		Country:     "US",
		DisplayName: "Kaylin",
		Email:       "listener@example.com",
		Product:     "premium",
		Images:      f.avatar,
	}, nil
}

func (f *fixture) GetVersion() string     { return "v0.5.0" }
func (f *fixture) IsSignedIn() bool       { return true }
func (f *fixture) IsManagedInstall() bool { return false }

func (f *fixture) CheckForUpdate() (*updater.UpdateInfo, error) {
	f.record("check-update")
	return &updater.UpdateInfo{
		Available:   true,
		Status:      updater.StatusAvailable,
		Version:     "v0.6.0",
		DownloadURL: "https://example.invalid/aria.fm-0.6.0",
		Method:      "swap",
	}, nil
}

func (f *fixture) ApplyUpdate(string) error { f.record("apply-update"); return nil }
