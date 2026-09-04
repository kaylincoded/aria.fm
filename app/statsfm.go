package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"aria.fm/internal/settings"
	"aria.fm/internal/statsfm"
	"aria.fm/internal/store"
)

// statsfmFileSeq gives each uploaded endsong file a distinct sequence number
// within a session, matching Spotify's Streaming_History_Audio_YYYY_N naming.
var statsfmFileSeq int64

// StatsfmStatus is the connection state the Preferences UI renders. The UI is
// a small state machine: not connected → a "Connect stats.fm" button;
// connected → a sync toggle plus a Disconnect action (bead aria.fm-dakj).
type StatsfmStatus struct {
	// Connected is true when a stored token passed the /me health check.
	Connected bool `json:"connected"`
	// DisplayName / IsPlus come from stats.fm /me. Import needs Plus, so the
	// UI can warn when a connected account can't actually receive a push.
	DisplayName string `json:"display_name"`
	IsPlus      bool   `json:"is_plus"`
	// SyncEnabled is the outbound-push toggle (only meaningful when
	// connected).
	SyncEnabled bool `json:"sync_enabled"`
	// TokenStale is true when a token exists but the health check returned
	// 401 — the UI should prompt a reconnect rather than show connected.
	TokenStale bool `json:"token_stale"`
	// Error carries a transient health-check failure (network) so the UI can
	// distinguish "not connected" from "couldn't check right now".
	Error string `json:"error,omitempty"`
}

// StatsfmAuthInfo is what the shell needs to drive the connect window: the
// URL to open and the localStorage key to read the token from once login
// lands back on stats.fm.
type StatsfmAuthInfo struct {
	URL      string `json:"url"`
	TokenKey string `json:"token_key"`
}

// GetStatsfmAuthInfo returns the connect-window parameters. Single-sourced
// here so the Electron shell doesn't hardcode stats.fm internals.
func (a *App) GetStatsfmAuthInfo() StatsfmAuthInfo {
	return StatsfmAuthInfo{URL: statsfm.AuthURL, TokenKey: statsfm.TokenLocalStorageKey}
}

// GetStatsfmStatus reports the current stats.fm connection state. It does a
// live /me health check when a token is stored; a missing token is the
// normal disconnected state, not an error.
func (a *App) GetStatsfmStatus() StatsfmStatus {
	syncEnabled := false
	if a.settings != nil {
		syncEnabled = a.settings.Get().Statsfm.Enabled
	}
	st := StatsfmStatus{SyncEnabled: syncEnabled}

	tok, err := statsfm.TokenStore{}.Load()
	if err != nil {
		// No token (or keyring unavailable) → simply not connected.
		return st
	}
	ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
	defer cancel()
	user, err := a.statsfmClient.Me(ctx, tok)
	if err != nil {
		if err == statsfm.ErrUnauthorized {
			st.TokenStale = true
			return st
		}
		st.Error = err.Error()
		return st
	}
	st.Connected = true
	st.DisplayName = user.DisplayName
	st.IsPlus = user.IsPlus
	return st
}

// SetStatsfmToken is the connect "callback": the shell captured a token from
// the login window and hands it here. aria.fm validates it against /me, and
// only stores a token that works. On first successful connect the sync
// toggle defaults on. Returns the resulting status so the UI updates in one
// round-trip.
func (a *App) SetStatsfmToken(token string) (StatsfmStatus, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	user, err := a.statsfmClient.Me(ctx, token)
	if err != nil {
		return StatsfmStatus{}, err
	}
	if err := (statsfm.TokenStore{}).Save(token); err != nil {
		return StatsfmStatus{}, err
	}
	// Default the sync toggle on when connecting for the first time.
	if a.settings != nil {
		_ = a.settings.Update(func(s *settings.Settings) {
			s.Statsfm.Enabled = true
		})
	}
	log.Printf("statsfm: connected as %q (plus=%v)", user.DisplayName, user.IsPlus)
	// Push any backlog now that we're connected (don't wait for the loop).
	go func() {
		if _, err := a.SyncStatsfmNow(); err != nil {
			log.Printf("statsfm: initial sync: %v", err)
		}
	}()
	return StatsfmStatus{
		Connected:   true,
		DisplayName: user.DisplayName,
		IsPlus:      user.IsPlus,
		SyncEnabled: true,
	}, nil
}

// DisconnectStatsfm removes the stored token and turns sync off. The local
// play log is untouched.
func (a *App) DisconnectStatsfm() error {
	if err := (statsfm.TokenStore{}).Clear(); err != nil {
		return err
	}
	if a.settings != nil {
		_ = a.settings.Update(func(s *settings.Settings) {
			s.Statsfm.Enabled = false
		})
	}
	log.Print("statsfm: disconnected (token cleared)")
	return nil
}

// endsongRecord is one stream in Spotify's extended streaming-history
// ("endsong") schema — the format stats.fm's SPOTIFY import parses. Only the
// fields stats.fm reads are populated; the rest of Spotify's columns are
// omitted (the importer tolerates their absence).
type endsongRecord struct {
	TS                            string `json:"ts"`
	Username                      string `json:"username"`
	Platform                      string `json:"platform"`
	MsPlayed                      int64  `json:"ms_played"`
	ConnCountry                   string `json:"conn_country"`
	MasterMetadataTrackName       string `json:"master_metadata_track_name"`
	MasterMetadataAlbumArtistName string `json:"master_metadata_album_artist_name"`
	MasterMetadataAlbumAlbumName  string `json:"master_metadata_album_album_name"`
	SpotifyTrackURI               string `json:"spotify_track_uri"`
	// Explicit nulls: their presence classifies the row as a music track (not
	// a podcast episode), which stats.fm's importer keys on.
	EpisodeName       *string `json:"episode_name"`
	EpisodeShowName   *string `json:"episode_show_name"`
	SpotifyEpisodeURI *string `json:"spotify_episode_uri"`
	ReasonStart       string  `json:"reason_start"`
	ReasonEnd         string  `json:"reason_end"`
	Shuffle           bool    `json:"shuffle"`
	Skipped           bool    `json:"skipped"`
	Offline           bool    `json:"offline"`
	OfflineTimestamp  *int64  `json:"offline_timestamp"`
	IncognitoMode     bool    `json:"incognito_mode"`
}

// buildEndsong renders plays as an endsong JSON array. username and country
// fill the Spotify export's identity fields; a real export always carries
// them, so an empty username can trip the importer.
func buildEndsong(plays []store.Play, username, country string) ([]byte, error) {
	if country == "" {
		country = "US"
	}
	recs := make([]endsongRecord, 0, len(plays))
	for _, p := range plays {
		recs = append(recs, endsongRecord{
			TS:                            time.Unix(p.PlayedAt, 0).UTC().Format("2006-01-02T15:04:05Z"),
			Username:                      username,
			Platform:                      "aria.fm",
			MsPlayed:                      p.MsPlayed,
			ConnCountry:                   country,
			MasterMetadataTrackName:       p.TrackName,
			MasterMetadataAlbumArtistName: p.ArtistName,
			MasterMetadataAlbumAlbumName:  p.AlbumName,
			SpotifyTrackURI:               p.TrackURI,
			ReasonStart:                   p.ReasonStart,
			ReasonEnd:                     p.ReasonEnd,
			Shuffle:                       p.Shuffle,
			Skipped:                       p.Skipped,
		})
	}
	return json.Marshal(recs)
}

// statsfmMinMsPlayed is the floor stats.fm applies (sub-30s streams are
// dropped); we don't bother uploading them.
const statsfmMinMsPlayed = 30_000

// statsfmSyncMu serializes pushes so the periodic loop and an on-demand sync
// can't double-send the same rows.
var statsfmSyncMu sync.Mutex

// statsfmSyncInterval is the minimum spacing between automatic pushes. The
// import endpoint is meant for occasional bulk history uploads, so aria.fm
// batches a day's plays into one import rather than streaming many small ones
// (which would clutter the account and look like abuse). A manual "Sync now"
// bypasses this.
const statsfmSyncInterval = 20 * time.Hour

// SyncStatsfmNow is the manual push (the "Sync now" button): it uploads any
// un-exported plays immediately, ignoring the daily batch interval.
func (a *App) SyncStatsfmNow() (int, error) { return a.syncStatsfm(true) }

// syncStatsfm pushes un-exported plays (>= 30s) as one import and marks them
// exported. force skips the daily-batch interval gate. A no-op (0, nil) when
// sync is off, not connected, nothing is new, or (unforced) it's too soon
// since the last push.
func (a *App) syncStatsfm(force bool) (int, error) {
	statsfmSyncMu.Lock()
	defer statsfmSyncMu.Unlock()

	if a.metaStore == nil || a.settings == nil || !a.settings.Get().Statsfm.Enabled {
		return 0, nil
	}
	if !force {
		last := a.settings.Get().Statsfm.LastSyncUnix
		if last > 0 && time.Since(time.Unix(last, 0)) < statsfmSyncInterval {
			return 0, nil // batched: too soon since the last import
		}
	}
	token, err := statsfm.TokenStore{}.Load()
	if err != nil {
		return 0, nil // not connected
	}
	plays, err := a.metaStore.UnexportedPlays(statsfmMinMsPlayed, 5000)
	if err != nil {
		return 0, err
	}
	if len(plays) == 0 {
		return 0, nil
	}
	username, country := a.spotifyIdentity()
	endsong, err := buildEndsong(plays, username, country)
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 60*time.Second)
	defer cancel()
	// Name the upload like a real Spotify extended-history export. stats.fm's
	// processor appears to detect the format by this filename pattern — the
	// same-content files named otherwise sit queued and count 0 streams,
	// while "Streaming_History_Audio_*.json" is what processes.
	seq := atomic.AddInt64(&statsfmFileSeq, 1)
	filename := fmt.Sprintf("Streaming_History_Audio_%d_%d.json", time.Now().UTC().Year(), seq)
	res, err := a.statsfmClient.ImportSpotify(ctx, token, filename, endsong)
	if err != nil {
		return 0, err
	}
	ids := make([]int64, len(plays))
	for i, p := range plays {
		ids[i] = p.ID
	}
	if err := a.metaStore.MarkPlaysExported(ids); err != nil {
		// The upload succeeded but we failed to record it — log and move on;
		// the next push would re-send these (stats.fm dedups by content), a
		// smaller evil than losing the mark and retrying forever.
		log.Printf("statsfm: MarkPlaysExported after import: %v", err)
	}
	if a.settings != nil {
		_ = a.settings.Update(func(s *settings.Settings) {
			s.Statsfm.LastSyncUnix = time.Now().Unix()
		})
	}
	log.Printf("statsfm: pushed %d play(s) as one import (hash=%s count=%d)", len(plays), res.Hash, res.Count)
	go a.watchStatsfmImport(res.Hash)
	return len(plays), nil
}

// statsfmSyncLoop periodically pushes new plays while sync is enabled. Runs
// for the life of the app; each tick is a cheap no-op when there's nothing to
// send or the integration is off/disconnected.
func (a *App) statsfmSyncLoop() {
	// Wake hourly but only actually push when the daily batch window has
	// elapsed (syncStatsfm gates on LastSyncUnix). The first pass, ~30s after
	// start, catches an overdue batch from a previous session.
	tick := func() {
		if _, err := a.syncStatsfm(false); err != nil {
			log.Printf("statsfm: sync: %v", err)
		}
	}
	select {
	case <-a.ctx.Done():
		return
	case <-time.After(30 * time.Second):
		tick()
	}
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			tick()
		}
	}
}

// watchStatsfmImport polls the just-created import as stats.fm processes it
// (asynchronously), logging each state change so we can see it go from queued
// (status 0) to counted, or catch a processing error. Best-effort; stops on
// first terminal signal (count>0 or a non-empty error) or after the window.
func (a *App) watchStatsfmImport(hash string) {
	delays := []time.Duration{15, 45, 90, 180, 300}
	var lastStatus = -1
	for _, d := range delays {
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(d * time.Second):
		}
		token, err := statsfm.TokenStore{}.Load()
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
		imports, err := a.statsfmClient.Imports(ctx, token)
		cancel()
		if err != nil {
			continue
		}
		for _, im := range imports {
			if im.Hash != hash {
				continue
			}
			if im.Status != lastStatus || im.Count > 0 || im.Error != "" {
				log.Printf("statsfm: import %s status=%d count=%d error=%q", hash, im.Status, im.Count, im.Error)
				lastStatus = im.Status
			}
			if im.Count > 0 || im.Error != "" {
				return // terminal: succeeded with streams, or failed
			}
			break
		}
	}
	log.Printf("statsfm: import %s still status=%d after watch window (stats.fm may process on a longer cycle)", hash, lastStatus)
}

// GetStatsfmImports returns the account's stats.fm imports (for a future UI /
// diagnostics). Empty when not connected.
func (a *App) GetStatsfmImports() ([]statsfm.Import, error) {
	token, err := statsfm.TokenStore{}.Load()
	if err != nil {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.statsfmClient.Imports(ctx, token)
}

// spotifyIdentity returns the signed-in Spotify user id and country for the
// endsong export, fetched once and cached. Empty strings on failure (the
// export still uploads; buildEndsong defaults the country).
func (a *App) spotifyIdentity() (username, country string) {
	a.mu.RLock()
	u, c := a.statsfmSpotifyID, a.statsfmSpotifyCountry
	a.mu.RUnlock()
	if u != "" {
		return u, c
	}
	if a.api == nil {
		return "", ""
	}
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	defer cancel()
	me, err := a.api.GetCurrentUser(ctx)
	if err != nil || me == nil {
		return "", ""
	}
	a.mu.Lock()
	a.statsfmSpotifyID = me.ID
	a.statsfmSpotifyCountry = me.Country
	a.mu.Unlock()
	return me.ID, me.Country
}
