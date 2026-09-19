package app

import (
	"errors"
	"log"
	"strings"
	"time"

	"aria.fm/internal/librespot"
	"aria.fm/internal/radio"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// Endless radio: resolving a station from a seed, playing it, showing it as a
// page, and topping up Spotify's queue from it as it drains.
//
// The station engine is internal/radio; this file is the adapter between it,
// the Web API and Aria's device. radio_test.go drives the whole of it against
// fakes (aria.fm-q2w8) — before the spotifyAPI seam existed none of it could
// run without a live session.
//
// Split out of app.go by aria.fm-q2w8. Moved verbatim.

// Radio queue-management tuning. The initial batch fills the Spotify queue
// on start; the poll loop tops it back up toward radioRefillTo once the
// upcoming queue falls below radioLowWater, so playback never runs dry.
const (
	radioInitialBatch = 50
	radioLowWater     = 8
	radioRefillTo     = 25

	// stationViewTracks is how many rows the station page shows. Separate
	// from radioInitialBatch because that one sizes a play/queue payload
	// and this one only sizes a list — conflating them capped the page at
	// 50 for no reason on the display side.
	//
	// 100 is what a station reliably yields today: walking the
	// continuation on several seeds gives 100 unique tracks (two pages of
	// 50, zero repeats) and then 404s on the page-3 `radio-router` URL —
	// see cmd/autoplay-session-probe -n. Raise this once that page-3
	// fetch is fixed; Take just returns fewer if a station is shorter.
	stationViewTracks = 100
)

// StartRadio begins an endless radio station seeded by seedURI
// (spotify:track|artist|album|playlist:ID). It resolves the station through
// librespot's autoplay engine and plays the first batch on Aria's device;
// pollPlayback then keeps the queue topped up. A bare track with no station
// falls back to its primary artist's radio (see internal/radio.Open).
//
// Returns radio.ErrNoStation when the seed has no station,
// librespot.ErrAutoplayUnsupported against a cdylib older than 0.1.3, and
// webapi.ErrNoActiveDevice when Aria isn't a playable device.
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

	a.mu.Lock()
	a.radioStation = station
	a.radioSeed = station.Seed
	a.mu.Unlock()
	// A fresh StartRadio resolve is ordered differently from any cached
	// snapshot the page might hold — drop them so revisiting the station
	// re-resolves instead of showing a stale list. PlayStation doesn't do
	// this: it plays the displayed snapshot, so the cache stays in sync.
	a.stationCache.clear()
	a.emitEvent("radio:started", station.Seed)
	return nil
}

// GetStation resolves a radio station for seedURI and returns a browsable
// snapshot — the effective seed (after any track→artist fallback), a display
// name, and the first batch of hydrated tracks. Unlike StartRadio it does
// not play anything; it backs the "Go to radio" page. Because the station is
// endless and dynamic, this is a point-in-time view, not a stable playlist.
//
// The snapshot is cached per seed: a fresh resolve can order tracks
// differently, and the frontend wants the page to look the same every time
// it is opened (the currently-playing row is highlighted in place, not
// hoisted to the top). Caching also makes the "jump back to radio" path a
// pure map hit instead of a resolve + continuation walk + track hydration.
// The cache is dropped when a station starts via StartRadio, whose resolve
// order differs from any cached snapshot (aria.fm-q5bs).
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
	ids := make([]string, 0, len(uris))
	for _, u := range uris {
		ids = append(ids, u[strings.LastIndex(u, ":")+1:])
	}
	tracks, err := a.api.GetTracks(a.ctx, ids)
	if err != nil {
		return nil, err
	}
	name, image := a.stationMeta(station.Seed)
	view := &types.StationView{
		Seed:     station.Seed,
		Name:     name,
		ImageURL: image,
		Tracks:   tracks,
	}
	a.stationCache.put(seedURI, view)
	return view, nil
}

// stationMeta resolves the seed entity's display name and hero artwork in a
// single lookup: artist portrait for artist seeds, album cover for track /
// album seeds, playlist cover for playlist seeds. Name is "<entity> Radio"
// (falling back to "Radio"); ImageURL is "" when the entity has no art, so
// the page shows its icon placeholder.
func (a *App) stationMeta(seedURI string) (name, imageURL string) {
	parts := strings.Split(seedURI, ":")
	if len(parts) < 3 {
		return "Radio", ""
	}
	kind, id := parts[1], parts[2]
	switch kind {
	case "track":
		if t, err := a.api.GetTrack(a.ctx, id); err == nil {
			name = t.Name
			imageURL = firstImage(t.Album.Images)
		}
	case "artist":
		if ar, err := a.api.GetArtist(a.ctx, id); err == nil {
			name = ar.Name
			imageURL = firstImage(ar.Images)
		}
	case "album":
		if al, err := a.api.GetAlbum(a.ctx, id); err == nil {
			name = al.Name
			imageURL = firstImage(al.Images)
		}
	case "playlist":
		if pl, err := a.api.GetPlaylist(a.ctx, id); err == nil {
			name = pl.Name
			imageURL = firstImage(pl.Images)
		}
	}
	if name == "" {
		return "Radio", imageURL
	}
	return name + " Radio", imageURL
}

// firstImage returns the URL of the first (largest, per Spotify's ordering)
// image, or "" when the slice is empty.
func firstImage(imgs []types.Image) string {
	if len(imgs) == 0 {
		return ""
	}
	return imgs[0].URL
}

// PlayStation plays a station's displayed snapshot in the exact order shown
// (trackURIs, from GetStation) and continues it endlessly. Unlike StartRadio
// — which resolves a fresh station whose order differs from any snapshot the
// user is looking at — this guarantees playback matches the list on screen.
// The continuation station is opened separately and told to Exclude the
// already-queued tracks so it never repeats them.
func (a *App) PlayStation(seedURI string, trackURIs []string) error {
	defer a.reconcilePlayback()
	a.clearRadio()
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
	// The page shows more rows than we hand to play in one call: the uris
	// array has an undocumented ceiling, and 50 is the size this has always
	// shipped with. Rows past the cut aren't lost — they're still station
	// tracks, so the continuation below serves them in order once the
	// played batch drains.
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
	// Best-effort endless continuation: if the station can't be reopened,
	// the snapshot still plays through — it just won't auto-extend.
	// Exclude only what's actually queued, so the untaken tail of the
	// displayed list stays available to the continuation.
	if station, err := radio.Open(a.radioBackend(), seedURI); err == nil {
		station.Exclude(play)
		a.mu.Lock()
		a.radioStation = station
		a.mu.Unlock()
	}
	a.emitEvent("radio:started", seedURI)
	return nil
}

// ActiveRadioSeed returns the seed URI of the currently-playing radio
// station, or "" when none is active. A freshly-loaded frontend calls this
// to restore the RADIO indicator without waiting for a new radio:started
// event (which only fires when a station is started, not on page load).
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
		a.emitEvent("radio:stopped", nil)
	}
}

// maybeExtendRadio tops up the Spotify queue from the active station when it
// runs low. Called from pollPlayback (once Aria is confirmed the active
// device), so it only issues Web API calls while radio is actually playing
// here. No-op when no station is active.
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
		log.Printf("radio: extend failed: %v", err)
		return
	}
	id := a.deviceID()
	for _, u := range uris {
		if err := a.api.AddToQueue(a.ctx, u, id); err != nil {
			log.Printf("radio: AddToQueue(%s): %v", u, err)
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
