package app

import (
	"errors"
	"strings"
	"time"

	"aria.fm/internal/librespot"
	"aria.fm/internal/radio"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// Endless radio: resolving a station from a seed, playing it, showing it as a
// page, and topping up Spotify's queue from it as it drains. The station
// engine is internal/radio; this file adapts it to the Web API and this device.

// Radio queue-management tuning. The initial batch fills the Spotify queue
// on start; the poll loop tops it back up toward radioRefillTo once the
// upcoming queue falls below radioLowWater, so playback never runs dry.
const (
	radioInitialBatch = 50
	radioLowWater     = 8
	radioRefillTo     = 25

	// stationViewTracks sizes the station page, not a play payload. 100 is
	// what a station reliably yields: the page-3 `radio-router` URL 404s
	// (see cmd/autoplay-session-probe -n). Raise it once that is fixed.
	stationViewTracks = 100
)

// StartRadio begins an endless radio station seeded by seedURI
// (spotify:track|artist|album|playlist:ID). It resolves the station through
// librespot's autoplay engine and plays the first batch on this device;
// pollPlayback then keeps the queue topped up. A bare track with no station
// falls back to its primary artist's radio (see internal/radio.Open).
//
// Returns radio.ErrNoStation when the seed has no station,
// librespot.ErrAutoplayUnsupported against a cdylib older than 0.1.3, and
// webapi.ErrNoActiveDevice when this device isn't playable.
func (a *App) StartRadio(seedURI string) error {
	defer a.reconcilePlayback()
	if a.librespot == nil {
		return librespot.ErrAutoplayUnsupported
	}
	id := a.waitForDevice(2 * time.Second)
	if id == "" {
		return webapi.ErrNoActiveDevice
	}

	station, err := radio.Open(a.radioBackend(), seedURI)
	if err != nil {
		return err
	}
	first, err := station.Take(radioInitialBatch)
	if err != nil {
		return err
	}
	if len(first) == 0 {
		return radio.ErrNoStation
	}
	if err := a.playWithRetry(webapi.PlayOptions{URIs: first, DeviceID: id}); err != nil {
		return err
	}

	a.clearAutoplay()
	a.mu.Lock()
	a.radioStation = station
	a.radioSeed = station.Seed
	a.mu.Unlock()
	// A fresh resolve is ordered differently from any cached snapshot, so
	// drop them, and cache what was just played as the station's page: the
	// page resolving again showed another order, and Next seemed to skip
	// rows (aria.fm-4n0l.4). If the tracks can't be looked up the page
	// resolves on its own, as before.
	a.stationCache.clear()
	if view, err := a.stationView(station.Seed, first); err != nil || len(view.Tracks) == 0 {
		radioLog.Info("the station page will resolve on its own", "tracks", len(first), "err", err)
	} else {
		a.stationCache.put(seedURI, view)
	}
	a.emitEvent(RadioStarted{station.Seed})
	return nil
}

// GetStation returns a point-in-time snapshot of seedURI's station for the
// "Go to radio" page, without playing anything. Seed is the effective seed
// after any track-to-artist fallback.
//
// Snapshots are cached per seed so the page looks the same each time it is
// opened; a fresh resolve can reorder tracks. StartRadio drops the cache
// (aria.fm-q5bs).
func (a *App) GetStation(seedURI string) (*types.StationView, error) {
	if a.librespot == nil {
		return nil, librespot.ErrAutoplayUnsupported
	}
	if v := a.stationCache.get(seedURI); v != nil {
		return v, nil
	}

	station, err := radio.Open(a.radioBackend(), seedURI)
	if err != nil {
		return nil, err
	}
	uris, err := station.Take(stationViewTracks)
	if err != nil {
		return nil, err
	}
	view, err := a.stationView(station.Seed, uris)
	if err != nil {
		return nil, err
	}
	a.stationCache.put(seedURI, view)
	return view, nil
}

// stationView is the station page for uris, in that order.
func (a *App) stationView(resolvedSeed string, uris []string) (*types.StationView, error) {
	ids := make([]string, 0, len(uris))
	for _, u := range uris {
		ids = append(ids, u[strings.LastIndex(u, ":")+1:])
	}
	tracks, err := a.api.GetTracks(a.ctx, ids)
	if err != nil {
		return nil, err
	}
	name, image := a.stationMeta(resolvedSeed)
	view := &types.StationView{
		Seed:     resolvedSeed,
		Name:     name,
		ImageURL: image,
		Tracks:   tracks,
	}
	return view, nil
}

// stationMeta returns "<entity> Radio" (or "Radio") and the seed entity's
// artwork, "" when it has none so the page shows its placeholder.
func (a *App) stationMeta(seedURI string) (name, imageURL string) {
	name, imageURL = a.seedMeta(seedURI)
	if name == "" {
		return "Radio", imageURL
	}
	return name + " Radio", imageURL
}

// seedMeta is the name and artwork of the track, artist, album or playlist
// seedURI refers to, "" for what it can't look up.
func (a *App) seedMeta(seedURI string) (name, imageURL string) {
	parts := strings.Split(seedURI, ":")
	if len(parts) < 3 {
		return "", ""
	}
	kind, id := parts[1], parts[2]
	switch kind {
	case "track":
		if t, err := a.api.GetTrack(a.ctx, id); err == nil && t != nil {
			name = t.Name
			imageURL = firstImage(t.Album.Images)
		}
	case "artist":
		if ar, err := a.api.GetArtist(a.ctx, id); err == nil && ar != nil {
			name = ar.Name
			imageURL = firstImage(ar.Images)
		}
	case "album":
		if al, err := a.api.GetAlbum(a.ctx, id); err == nil && al != nil {
			name = al.Name
			imageURL = firstImage(al.Images)
		}
	case "playlist":
		if pl, err := a.api.GetPlaylist(a.ctx, id); err == nil && pl != nil {
			name = pl.Name
			imageURL = firstImage(pl.Images)
		}
	}
	return name, imageURL
}

// seedName is the name of what seedURI refers to: a track, an artist, an
// album, a playlist, or the listener's Liked Songs. "" when it is none of
// those or the lookup fails.
func (a *App) seedName(seedURI string) string {
	parts := strings.Split(seedURI, ":")
	if len(parts) < 3 {
		return ""
	}
	if parts[1] == "user" && parts[len(parts)-1] == "collection" {
		return "Liked Songs"
	}
	name, _ := a.seedMeta(seedURI)
	return name
}

// firstImage returns the URL of the first (largest, per Spotify's ordering)
// image, or "" when the slice is empty.
func firstImage(imgs []types.Image) string {
	if len(imgs) == 0 {
		return ""
	}
	return imgs[0].URL
}

// PlayStation plays a station's displayed snapshot (trackURIs, from
// GetStation) in the order shown, then continues it endlessly. Unlike
// StartRadio, playback matches the list on screen.
func (a *App) PlayStation(seedURI string, trackURIs []string) error {
	defer a.reconcilePlayback()
	a.clearRadio()
	a.clearAutoplay()
	a.clearUserQueued()
	if a.librespot == nil {
		return librespot.ErrAutoplayUnsupported
	}
	if len(trackURIs) == 0 {
		return radio.ErrNoStation
	}
	id := a.waitForDevice(2 * time.Second)
	if id == "" {
		return webapi.ErrNoActiveDevice
	}
	// The uris array has an undocumented ceiling. Rows past the cut are
	// still served in order by the continuation below.
	play := trackURIs
	if len(play) > radioInitialBatch {
		play = play[:radioInitialBatch]
	}
	if err := a.playWithRetry(webapi.PlayOptions{URIs: play, DeviceID: id}); err != nil {
		return err
	}
	a.mu.Lock()
	a.radioSeed = seedURI
	a.mu.Unlock()
	// Best-effort: if the station can't be reopened the snapshot still plays,
	// it just won't extend. Exclude only what was queued so the untaken tail
	// of the displayed list stays available.
	if station, err := radio.Open(a.radioBackend(), seedURI); err == nil {
		station.Exclude(play)
		a.mu.Lock()
		a.radioStation = station
		a.mu.Unlock()
	}
	a.emitEvent(RadioStarted{seedURI})
	return nil
}

// ActiveRadioSeed returns the seed URI of the active radio station, or "".
// A UI that has just started uses it to restore the RADIO indicator, since
// radio:started does not fire again for it.
func (a *App) ActiveRadioSeed() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.radioSeed
}

// clearRadio ends any active radio session (idempotent).
func (a *App) clearRadio() {
	a.mu.Lock()
	had := a.radioStation != nil || a.radioSeed != ""
	a.radioStation = nil
	a.radioSeed = ""
	a.mu.Unlock()
	if had {
		a.emitEvent(RadioStopped{})
	}
}

// maybeExtendRadio tops up the Spotify queue from the active station when it
// runs low. pollPlayback calls it only once this is the active device.
func (a *App) maybeExtendRadio() {
	a.mu.RLock()
	station := a.radioStation
	a.mu.RUnlock()
	if station == nil {
		return
	}

	q, err := a.api.GetQueue(a.ctx)
	if err != nil || q == nil {
		return
	}
	if len(q.Queue) >= radioLowWater {
		return // still plenty queued
	}

	need := radioRefillTo - len(q.Queue)
	uris, err := station.Take(need)
	if errors.Is(err, radio.ErrExhausted) {
		a.clearRadio()
		return
	}
	if err != nil {
		radioLog.Warn("extend failed", "err", err)
		return
	}
	id := a.deviceID()
	for _, u := range uris {
		if err := a.api.AddToQueue(a.ctx, u, id); err != nil {
			radioLog.Warn("AddToQueue", "uri", u, "err", err)
			return // back off; retry on the next poll
		}
	}
}

// radioBackend adapts the live session + Web API client to radio.Backend.
func (a *App) radioBackend() radio.Backend { return radioBackend{a} }

type radioBackend struct{ a *App }

func (b radioBackend) GetAutoplayContext(seedURI string) ([]byte, error) {
	raw, err := b.a.librespot.GetAutoplayContext(seedURI)
	if errors.Is(err, librespot.ErrNoStation) {
		return nil, radio.ErrNoStation
	}
	return raw, err
}

func (b radioBackend) AuthedGet(pageURL string) ([]byte, error) {
	return b.a.librespot.AuthedGet(pageURL)
}

func (b radioBackend) PrimaryArtistURI(trackURI string) (string, error) {
	id := trackURI[strings.LastIndex(trackURI, ":")+1:]
	t, err := b.a.api.GetTrack(b.a.ctx, id)
	if err != nil {
		return "", err
	}
	if len(t.Artists) == 0 || t.Artists[0].ID == "" {
		return "", radio.ErrNoStation
	}
	return "spotify:artist:" + t.Artists[0].ID, nil
}
