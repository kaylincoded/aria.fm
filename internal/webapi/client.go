// Package webapi is a minimal Spotify Web API client.
//
// Scope is intentionally narrow: only the endpoints Aria's M0 slice needs
// (track metadata + playback control). Endpoints get added as the
// surrounding milestones (M1 library, M2 search/playlists) come online.
package webapi

import (
	"aria.fm/internal/upstream"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"aria.fm/pkg/types"

	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"
)

// pageConcurrency bounds how many track pages a *All call fetches at once.
// Kept low so a long album/playlist doesn't burst past Spotify's per-app
// rate limit; 4 in-flight pages is plenty to hide latency on a desktop.
const pageConcurrency = 4

const baseURL = "https://api.spotify.com"

// TokenSource hands out a fresh Spotify access token. auth.Manager
// satisfies this. Decoupling lets webapi be tested with a stub source.
type TokenSource interface {
	GetAccessToken(ctx context.Context) (string, error)
}

// ErrNoActiveDevice is returned when Spotify rejects a playback control
// call because no device is currently active. Frontend should prompt the
// user to start a device (or wait for the librespot engine to connect).
var ErrNoActiveDevice = errors.New("webapi: no active device")

// ErrDeviceNotFound is returned when a device-scoped player call — one
// carrying ?device_id= — comes back 404. On that path a 404 never means
// missing content: it means the named device is not in Spotify's registry
// right now. librespot deregisters while its dealer websocket is down and
// re-registers on reconnect (~2s), so this is the same transient class as
// ErrNoActiveDevice and callers recover the same way (aria.fm-siet). A
// 404 on a content path (/v1/tracks/...) stays a plain *APIError.
var ErrDeviceNotFound = errors.New("webapi: device not found")

// Error codes carried in the RPC error envelope so the frontend can pick
// copy by kind rather than by sniffing the message (aria.fm-n7mc). Keep in
// sync with frontend/src/lib/format.ts.
const (
	CodeNoActiveDevice = "no_active_device"
	CodeDeviceNotFound = "device_not_found"
)

// ErrorCode names the sentinel err wraps, or "" for anything else. The
// mapping lives next to the sentinels so a new one gets its code in the
// same place.
func ErrorCode(err error) string {
	switch {
	case errors.Is(err, ErrNoActiveDevice):
		return CodeNoActiveDevice
	case errors.Is(err, ErrDeviceNotFound):
		return CodeDeviceNotFound
	}
	return ""
}

// APIError surfaces a structured Spotify error response.
type APIError struct {
	Status  int    `json:"status"`
	Message string `json:"message"`
	Reason  string `json:"reason,omitempty"` // e.g. "NO_ACTIVE_DEVICE"
}

func (e *APIError) Error() string {
	if e.Reason != "" {
		return fmt.Sprintf("spotify %d: %s (%s)", e.Status, e.Message, e.Reason)
	}
	return fmt.Sprintf("spotify %d: %s", e.Status, e.Message)
}

// Client talks to the Spotify Web API on behalf of one signed-in user.
type Client struct {
	tokens TokenSource
	http   *http.Client

	// albumSF collapses concurrent GetAlbum fetches for the same id into
	// one in-flight request. The eager warm-queue and an album-detail
	// open frequently race for the same album; without this each would
	// issue its own /v1/albums/{id} call.
	albumSF singleflight.Group
}

func New(tokens TokenSource) *Client {
	return &Client{
		tokens: tokens,
		// Tracked, so the perf gate can separate aria.fm's own time from
		// the service's (aria.fm-lf48.17).
		http: &http.Client{Transport: upstream.Transport(nil), Timeout: 15 * time.Second},
	}
}

// getAlbumDedup fetches an album through albumSF so concurrent callers for
// the same id share one HTTP round-trip. The returned *Album is treated as
// read-only by callers (the *All paths only read its header to hydrate
// freshly-fetched child pages), so sharing the pointer is safe.
func (c *Client) getAlbumDedup(ctx context.Context, id string) (*types.Album, error) {
	v, err, _ := c.albumSF.Do(id, func() (any, error) {
		return c.GetAlbum(ctx, id)
	})
	if err != nil {
		return nil, err
	}
	return v.(*types.Album), nil
}

// collectPaged fetches the offset-based pages [fromOffset, total) concurrently
// (bounded by pageConcurrency) via fetchPage and returns their items
// assembled in offset order. fetchPage receives a page offset and returns
// that page's items. Returns nil when nothing remains. Shared by every
// offset-paged *All method so the fan-out/ordering invariant lives once.
//
// Cursor-paginated endpoints (e.g. followed artists) can't use this — the
// next page's cursor is only known after the previous page returns.
func collectPaged[T any](ctx context.Context, fromOffset, total, pageSize int, fetchPage func(ctx context.Context, offset int) ([]T, error)) ([]T, error) {
	if fromOffset < 0 {
		fromOffset = 0
	}
	if fromOffset >= total {
		return nil, nil
	}

	var offsets []int
	for off := fromOffset; off < total; off += pageSize {
		offsets = append(offsets, off)
	}
	pages := make([][]T, len(offsets))

	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(pageConcurrency)
	for i, off := range offsets {
		g.Go(func() error {
			items, err := fetchPage(gctx, off)
			if err != nil {
				return err
			}
			pages[i] = items
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}

	out := make([]T, 0, total-fromOffset)
	for _, p := range pages {
		out = append(out, p...)
	}
	return out, nil
}

// CurrentUser is the trimmed /v1/me response. ID anchors the per-user
// Liked Songs context URI; Country supplies the ISO 3166-1 alpha-2
// market code required by /v1/artists/{id}/top-tracks. DisplayName /
// Email / Product / Images back the Preferences Account tab (product is
// "premium" | "free" | "open").
type CurrentUser struct {
	ID          string        `json:"id"`
	Country     string        `json:"country"`
	DisplayName string        `json:"display_name"`
	Email       string        `json:"email"`
	Product     string        `json:"product"`
	Images      []types.Image `json:"images,omitempty"`
}

// GetCurrentUser fetches the signed-in user's /v1/me profile.
func (c *Client) GetCurrentUser(ctx context.Context) (*CurrentUser, error) {
	var u CurrentUser
	if err := c.do(ctx, http.MethodGet, "/v1/me", nil, &u); err != nil {
		return nil, err
	}
	return &u, nil
}

// GetTrack fetches a single track by Spotify ID (the bare ID, not the URI).
func (c *Client) GetTrack(ctx context.Context, id string) (*types.Track, error) {
	var t types.Track
	if err := c.do(ctx, http.MethodGet, "/v1/tracks/"+url.PathEscape(id), nil, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

// GetTracks batch-hydrates full Track objects for up to 50 ids in one
// /v1/tracks?ids= call, preserving request order. Ids beyond 50 are
// fetched in successive pages. Nulls in Spotify's response (unplayable /
// pulled tracks) are dropped. Used to turn a radio station's bare track
// URIs into displayable rows (aria.fm-h7zw).
func (c *Client) GetTracks(ctx context.Context, ids []string) ([]types.Track, error) {
	out := make([]types.Track, 0, len(ids))
	for start := 0; start < len(ids); start += 50 {
		end := min(start+50, len(ids))
		q := url.Values{}
		q.Set("ids", strings.Join(ids[start:end], ","))
		var resp struct {
			Tracks []*types.Track `json:"tracks"`
		}
		if err := c.do(ctx, http.MethodGet, "/v1/tracks?"+q.Encode(), nil, &resp); err != nil {
			return nil, err
		}
		for _, t := range resp.Tracks {
			if t != nil {
				out = append(out, *t)
			}
		}
	}
	return out, nil
}

// GetAlbum returns the full /v1/albums/{id} response. Spotify inlines the
// first ~50 tracks as SimplifiedTrack objects (no Album field); we
// hydrate Album on each so the frontend can render via the standard
// TrackRow. Albums longer than that need GetAlbumTracks pagination —
// the inline payload sets Tracks.Next when more remain.
func (c *Client) GetAlbum(ctx context.Context, id string) (*types.Album, error) {
	var a types.Album
	if err := c.do(ctx, http.MethodGet, "/v1/albums/"+url.PathEscape(id), nil, &a); err != nil {
		return nil, err
	}
	if a.Tracks != nil {
		hydrateAlbumTracks(a.Tracks.Items, &a)
	}
	return &a, nil
}

// GetAlbumTracks returns one page of /v1/albums/{id}/tracks. Used when an
// album's inline track list (from GetAlbum) is truncated. parent is the
// owning album used to hydrate the Album field on each returned Track —
// pass the same Album you got from GetAlbum.
func (c *Client) GetAlbumTracks(ctx context.Context, id string, parent *types.Album, limit, offset int) (*types.AlbumTracksPage, error) {
	q := url.Values{}
	q.Set("limit", strconv.Itoa(clampLimit(limit)))
	q.Set("offset", strconv.Itoa(clampOffset(offset)))
	var page types.AlbumTracksPage
	path := "/v1/albums/" + url.PathEscape(id) + "/tracks?" + q.Encode()
	if err := c.do(ctx, http.MethodGet, path, nil, &page); err != nil {
		return nil, err
	}
	if parent != nil {
		hydrateAlbumTracks(page.Items, parent)
	}
	return &page, nil
}

// GetAlbumTracksAll returns every album track from fromOffset to the end in
// one call. The parent album is fetched exactly once (deduped via albumSF)
// and the remaining pages are fetched concurrently, bounded by
// pageConcurrency. This replaces the old caller-driven loop that re-fetched
// the whole album header on every page (the GetAlbumTracks N+1) and paged
// serially across the Wails bridge. Returns nil when nothing remains.
func (c *Client) GetAlbumTracksAll(ctx context.Context, id string, fromOffset int) ([]types.Track, error) {
	parent, err := c.getAlbumDedup(ctx, id)
	if err != nil {
		return nil, err
	}
	total := 0
	if parent.Tracks != nil {
		total = parent.Tracks.Total
	}
	const pageSize = 50
	return collectPaged(ctx, fromOffset, total, pageSize, func(ctx context.Context, off int) ([]types.Track, error) {
		page, err := c.GetAlbumTracks(ctx, id, parent, pageSize, off)
		if err != nil {
			return nil, err
		}
		return page.Items, nil
	})
}

// GetArtist returns the full /v1/artists/{id} projection (images,
// followers, genres, popularity).
func (c *Client) GetArtist(ctx context.Context, id string) (*types.Artist, error) {
	var a types.Artist
	if err := c.do(ctx, http.MethodGet, "/v1/artists/"+url.PathEscape(id), nil, &a); err != nil {
		return nil, err
	}
	return &a, nil
}

// GetArtists returns up to 50 artists in a single Web API call. The
// batched form is what the frontend warm-queue funnels into to stay
// under Spotify's per-app rate limit when eagerly prefetching every
// artist referenced by visible tracks. ids longer than 50 returns an
// error so callers must chunk upstream.
func (c *Client) GetArtists(ctx context.Context, ids []string) ([]types.Artist, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if len(ids) > 50 {
		return nil, fmt.Errorf("webapi: GetArtists: %d ids exceeds batch cap of 50", len(ids))
	}
	q := url.Values{}
	q.Set("ids", strings.Join(ids, ","))
	var resp struct {
		Artists []types.Artist `json:"artists"`
	}
	if err := c.do(ctx, http.MethodGet, "/v1/artists?"+q.Encode(), nil, &resp); err != nil {
		return nil, err
	}
	return resp.Artists, nil
}

// GetAlbums returns up to 20 albums in a single Web API call. Spotify
// caps this endpoint at 20 ids (lower than artists' 50 — albums have
// inline track lists that bloat the response). The frontend warm-queue
// chunks accordingly.
func (c *Client) GetAlbums(ctx context.Context, ids []string) ([]types.Album, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if len(ids) > 20 {
		return nil, fmt.Errorf("webapi: GetAlbums: %d ids exceeds batch cap of 20", len(ids))
	}
	q := url.Values{}
	q.Set("ids", strings.Join(ids, ","))
	var resp struct {
		Albums []types.Album `json:"albums"`
	}
	if err := c.do(ctx, http.MethodGet, "/v1/albums?"+q.Encode(), nil, &resp); err != nil {
		return nil, err
	}
	// Hydrate the embedded tracks on each album so the frontend doesn't
	// re-derive Track.Album from the parent on the JS side.
	for i := range resp.Albums {
		if resp.Albums[i].Tracks != nil {
			hydrateAlbumTracks(resp.Albums[i].Tracks.Items, &resp.Albums[i])
		}
	}
	return resp.Albums, nil
}

// GetArtistTopTracks returns the artist's top ~10 tracks. market is the
// ISO 3166-1 alpha-2 country code — required by the endpoint; the caller
// should pass the signed-in user's country from /v1/me.
func (c *Client) GetArtistTopTracks(ctx context.Context, id, market string) ([]types.Track, error) {
	q := url.Values{}
	q.Set("market", market)
	var resp struct {
		Tracks []types.Track `json:"tracks"`
	}
	path := "/v1/artists/" + url.PathEscape(id) + "/top-tracks?" + q.Encode()
	if err := c.do(ctx, http.MethodGet, path, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Tracks, nil
}

// GetArtistAlbums returns one page of the artist's releases. includeGroups
// is any comma-separated subset of {album,single,appears_on,compilation};
// empty means all four (Spotify default). market (ISO 3166-1 alpha-2,
// empty to omit) collapses per-market duplicate releases so the page
// window isn't burned on copies of the same album.
func (c *Client) GetArtistAlbums(ctx context.Context, id, includeGroups string, limit, offset int, market string) (*types.AlbumsPage, error) {
	q := url.Values{}
	if includeGroups != "" {
		q.Set("include_groups", includeGroups)
	}
	if market != "" {
		q.Set("market", market)
	}
	q.Set("limit", strconv.Itoa(clampLimit(limit)))
	q.Set("offset", strconv.Itoa(clampOffset(offset)))
	var page types.AlbumsPage
	path := "/v1/artists/" + url.PathEscape(id) + "/albums?" + q.Encode()
	if err := c.do(ctx, http.MethodGet, path, nil, &page); err != nil {
		return nil, err
	}
	return &page, nil
}

// hydrateAlbumTracks back-fills the Album field on tracks returned from
// /v1/albums/{id} and /v1/albums/{id}/tracks (Spotify omits it because
// it's redundant in that context). We attach a trimmed-but-complete album
// projection — the Tracks pointer is cleared on the embedded copy to
// avoid a self-referential JSON cycle.
func hydrateAlbumTracks(items []types.Track, parent *types.Album) {
	embed := *parent
	embed.Tracks = nil
	for i := range items {
		items[i].Album = embed
	}
}

// GetPlaybackState returns the current player snapshot, or (nil, nil) if
// there is no active playback context.
func (c *Client) GetPlaybackState(ctx context.Context) (*types.PlaybackState, error) {
	var ps types.PlaybackState
	status, err := c.doRaw(ctx, http.MethodGet, "/v1/me/player", nil, &ps)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNoContent {
		return nil, nil
	}
	return &ps, nil
}

// GetDevices returns the list of devices known to Spotify for this user
// (any device that has registered against the account recently, including
// Aria's own librespot session).
func (c *Client) GetDevices(ctx context.Context) ([]types.Device, error) {
	var resp struct {
		Devices []types.Device `json:"devices"`
	}
	if err := c.do(ctx, http.MethodGet, "/v1/me/player/devices", nil, &resp); err != nil {
		return nil, err
	}
	return resp.Devices, nil
}

// TransferPlayback moves the active playback to the given device. If play
// is true the device starts playing immediately; otherwise it just becomes
// the target for subsequent control commands.
func (c *Client) TransferPlayback(ctx context.Context, deviceID string, play bool) error {
	body := map[string]any{
		"device_ids": []string{deviceID},
		"play":       play,
	}
	return c.do(ctx, http.MethodPut, "/v1/me/player", body, nil)
}

// GetCurrentlyPlaying returns the currently-playing track or (nil, nil) if
// nothing is playing.
func (c *Client) GetCurrentlyPlaying(ctx context.Context) (*types.Track, error) {
	var resp struct {
		Item *types.Track `json:"item"`
	}
	status, err := c.doRaw(ctx, http.MethodGet, "/v1/me/player/currently-playing", nil, &resp)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNoContent {
		return nil, nil
	}
	return resp.Item, nil
}

// PlayOffset is where within a context to start playback. Set exactly one
// of URI (jump to that track) or Position (zero-based index into the
// context). URI takes precedence if both are set.
type PlayOffset struct {
	URI      string
	Position int
}

// PlayOptions configures a /v1/me/player/play call.
//
// Set ContextURI for album/playlist/artist playback (with optional
// Offset). Set URIs for an explicit list of tracks. Leaving both empty
// resumes the current context — equivalent to a "resume" button.
type PlayOptions struct {
	ContextURI string      // spotify:album:... | spotify:playlist:... | spotify:artist:...
	URIs       []string    // explicit track URIs, mutually exclusive with ContextURI
	Offset     *PlayOffset // where to start within ContextURI
	PositionMs int         // ms into the chosen track; <=0 means start at 0
	DeviceID   string
}

// Play starts (or resumes) playback. See PlayOptions for the body shape.
// An empty PlayOptions resumes the current context.
func (c *Client) Play(ctx context.Context, opts PlayOptions) error {
	path := "/v1/me/player/play"
	if opts.DeviceID != "" {
		path += "?device_id=" + url.QueryEscape(opts.DeviceID)
	}

	body := map[string]any{}
	switch {
	case opts.ContextURI != "":
		body["context_uri"] = opts.ContextURI
	case len(opts.URIs) > 0:
		body["uris"] = opts.URIs
	}
	if opts.Offset != nil {
		if opts.Offset.URI != "" {
			body["offset"] = map[string]any{"uri": opts.Offset.URI}
		} else if opts.Offset.Position >= 0 {
			body["offset"] = map[string]any{"position": opts.Offset.Position}
		}
	}
	if opts.PositionMs > 0 {
		body["position_ms"] = opts.PositionMs
	}

	// Spotify rejects an empty JSON object on resume — send no body.
	if len(body) == 0 {
		return c.do(ctx, http.MethodPut, path, nil, nil)
	}
	return c.do(ctx, http.MethodPut, path, body, nil)
}

// Pause pauses playback on the active (or specified) device.
func (c *Client) Pause(ctx context.Context, deviceID string) error {
	path := "/v1/me/player/pause"
	if deviceID != "" {
		path += "?device_id=" + url.QueryEscape(deviceID)
	}
	return c.do(ctx, http.MethodPut, path, nil, nil)
}

// Seek jumps to positionMs within the currently-playing track. Negative
// values are clamped to 0. Past-end-of-track values surface as a Spotify
// 403 (no special handling here).
func (c *Client) Seek(ctx context.Context, positionMs int, deviceID string) error {
	if positionMs < 0 {
		positionMs = 0
	}
	qs := url.Values{}
	qs.Set("position_ms", strconv.Itoa(positionMs))
	if deviceID != "" {
		qs.Set("device_id", deviceID)
	}
	return c.do(ctx, http.MethodPut, "/v1/me/player/seek?"+qs.Encode(), nil, nil)
}

// SetVolume sets the active device's volume in [0,100]. Out-of-range
// values are clamped.
func (c *Client) SetVolume(ctx context.Context, percent int, deviceID string) error {
	switch {
	case percent < 0:
		percent = 0
	case percent > 100:
		percent = 100
	}
	qs := url.Values{}
	qs.Set("volume_percent", strconv.Itoa(percent))
	if deviceID != "" {
		qs.Set("device_id", deviceID)
	}
	return c.do(ctx, http.MethodPut, "/v1/me/player/volume?"+qs.Encode(), nil, nil)
}

// Next skips to the next track in the current queue/context.
func (c *Client) Next(ctx context.Context, deviceID string) error {
	path := "/v1/me/player/next"
	if deviceID != "" {
		path += "?device_id=" + url.QueryEscape(deviceID)
	}
	return c.do(ctx, http.MethodPost, path, nil, nil)
}

// Previous skips back. Spotify's behavior: if the track has been playing
// for more than a few seconds it restarts the current track; otherwise it
// goes to the previous track in the queue/context.
func (c *Client) Previous(ctx context.Context, deviceID string) error {
	path := "/v1/me/player/previous"
	if deviceID != "" {
		path += "?device_id=" + url.QueryEscape(deviceID)
	}
	return c.do(ctx, http.MethodPost, path, nil, nil)
}

// validRepeatStates is the set of "state" values /me/player/repeat accepts.
var validRepeatStates = map[string]struct{}{
	"track": {}, "context": {}, "off": {},
}

// SetRepeat sets the repeat mode. state must be "track", "context", or
// "off".
func (c *Client) SetRepeat(ctx context.Context, state, deviceID string) error {
	if _, ok := validRepeatStates[state]; !ok {
		return fmt.Errorf("webapi: invalid repeat state %q", state)
	}
	qs := url.Values{}
	qs.Set("state", state)
	if deviceID != "" {
		qs.Set("device_id", deviceID)
	}
	return c.do(ctx, http.MethodPut, "/v1/me/player/repeat?"+qs.Encode(), nil, nil)
}

// SetShuffle toggles shuffle mode on the active device.
func (c *Client) SetShuffle(ctx context.Context, on bool, deviceID string) error {
	qs := url.Values{}
	qs.Set("state", strconv.FormatBool(on))
	if deviceID != "" {
		qs.Set("device_id", deviceID)
	}
	return c.do(ctx, http.MethodPut, "/v1/me/player/shuffle?"+qs.Encode(), nil, nil)
}

// GetSavedTracks fetches the signed-in user's "Liked Songs", paginated.
// limit is clamped to [1,50]; negative offset is treated as 0.
func (c *Client) GetSavedTracks(ctx context.Context, limit, offset int) (*types.SavedTracksPage, error) {
	path := fmt.Sprintf("/v1/me/tracks?limit=%d&offset=%d", clampLimit(limit), clampOffset(offset))
	var p types.SavedTracksPage
	if err := c.do(ctx, http.MethodGet, path, nil, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// GetSavedAlbums fetches the signed-in user's saved albums, paginated.
// limit is clamped to [1,50]; negative offset is treated as 0.
func (c *Client) GetSavedAlbums(ctx context.Context, limit, offset int) (*types.SavedAlbumsPage, error) {
	path := fmt.Sprintf("/v1/me/albums?limit=%d&offset=%d", clampLimit(limit), clampOffset(offset))
	var p types.SavedAlbumsPage
	if err := c.do(ctx, http.MethodGet, path, nil, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// GetFollowedArtists fetches the artists the user follows. This endpoint
// is cursor-paginated, not offset-based: pass the previous page's After
// as `after` to continue (empty for the first page). Returns a flattened
// page; After is "" once the list is exhausted.
func (c *Client) GetFollowedArtists(ctx context.Context, limit int, after string) (*types.FollowedArtistsPage, error) {
	q := url.Values{}
	q.Set("type", "artist")
	q.Set("limit", strconv.Itoa(clampLimit(limit)))
	if after != "" {
		q.Set("after", after)
	}
	var resp struct {
		Artists struct {
			Items   []types.Artist `json:"items"`
			Next    string         `json:"next"`
			Total   int            `json:"total"`
			Cursors struct {
				After string `json:"after"`
			} `json:"cursors"`
		} `json:"artists"`
	}
	if err := c.do(ctx, http.MethodGet, "/v1/me/following?"+q.Encode(), nil, &resp); err != nil {
		return nil, err
	}
	return &types.FollowedArtistsPage{
		Items: resp.Artists.Items,
		Next:  resp.Artists.Next,
		After: resp.Artists.Cursors.After,
		Total: resp.Artists.Total,
	}, nil
}

// GetMyPlaylists fetches the signed-in user's playlists (owned + followed),
// paginated. limit is clamped to [1,50]; negative offset is treated as 0.
func (c *Client) GetMyPlaylists(ctx context.Context, limit, offset int) (*types.PlaylistsPage, error) {
	path := fmt.Sprintf("/v1/me/playlists?limit=%d&offset=%d", clampLimit(limit), clampOffset(offset))
	var p types.PlaylistsPage
	if err := c.do(ctx, http.MethodGet, path, nil, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// libraryPageSize is the per-call window for the offset-paged library
// collections (/v1/me/albums and /v1/me/playlists both cap at 50).
const libraryPageSize = 50

// GetSavedAlbumsAll returns the user's entire saved-albums library in one
// call, unwrapped to []Album. The first page is fetched to learn the total,
// then the remaining pages are fetched concurrently and assembled in order.
// Replaces the frontend's serial page-accumulate-and-notify loop.
func (c *Client) GetSavedAlbumsAll(ctx context.Context) ([]types.Album, error) {
	first, err := c.GetSavedAlbums(ctx, libraryPageSize, 0)
	if err != nil {
		return nil, err
	}
	// /v1/me/albums inlines each album's first ~50-track page (~12-20KB
	// apiece) and no library consumer reads it — the grids match on
	// name/artists and AlbumPage refetches via GetAlbum. Drop it here so
	// it never crosses the local boundary into the renderer's heap.
	out := make([]types.Album, 0, first.Total)
	for _, it := range first.Items {
		a := it.Album
		a.Tracks = nil
		out = append(out, a)
	}
	rest, err := collectPaged(ctx, libraryPageSize, first.Total, libraryPageSize,
		func(ctx context.Context, off int) ([]types.Album, error) {
			p, err := c.GetSavedAlbums(ctx, libraryPageSize, off)
			if err != nil {
				return nil, err
			}
			albums := make([]types.Album, len(p.Items))
			for i, it := range p.Items {
				albums[i] = it.Album
				albums[i].Tracks = nil
			}
			return albums, nil
		})
	if err != nil {
		return nil, err
	}
	return append(out, rest...), nil
}

// GetSavedTracksAll returns the user's entire Liked Songs list in one call,
// first page then remaining pages concurrently, assembled in order. Backs
// the Library filter (aria.fm-m9v.7.7), which matches against the whole
// collection locally instead of the 50-track pages the list view streams.
func (c *Client) GetSavedTracksAll(ctx context.Context) ([]types.SavedTrack, error) {
	first, err := c.GetSavedTracks(ctx, libraryPageSize, 0)
	if err != nil {
		return nil, err
	}
	out := make([]types.SavedTrack, 0, first.Total)
	out = append(out, first.Items...)
	rest, err := collectPaged(ctx, libraryPageSize, first.Total, libraryPageSize,
		func(ctx context.Context, off int) ([]types.SavedTrack, error) {
			p, err := c.GetSavedTracks(ctx, libraryPageSize, off)
			if err != nil {
				return nil, err
			}
			return p.Items, nil
		})
	if err != nil {
		return nil, err
	}
	return append(out, rest...), nil
}

// GetMyPlaylistsAll returns the user's entire playlist list in one call,
// first page then remaining pages concurrently, assembled in order.
func (c *Client) GetMyPlaylistsAll(ctx context.Context) ([]types.Playlist, error) {
	first, err := c.GetMyPlaylists(ctx, libraryPageSize, 0)
	if err != nil {
		return nil, err
	}
	out := make([]types.Playlist, 0, first.Total)
	out = append(out, first.Items...)
	rest, err := collectPaged(ctx, libraryPageSize, first.Total, libraryPageSize,
		func(ctx context.Context, off int) ([]types.Playlist, error) {
			p, err := c.GetMyPlaylists(ctx, libraryPageSize, off)
			if err != nil {
				return nil, err
			}
			return p.Items, nil
		})
	if err != nil {
		return nil, err
	}
	return append(out, rest...), nil
}

// GetFollowedArtistsAll returns the user's entire followed-artists list in
// one call. /v1/me/following is CURSOR-paginated (each page's `after` token
// is only known once the prior page returns), so unlike the offset-paged
// collections this walks sequentially — it cannot be fanned out.
func (c *Client) GetFollowedArtistsAll(ctx context.Context) ([]types.Artist, error) {
	var out []types.Artist
	after := ""
	for {
		page, err := c.GetFollowedArtists(ctx, libraryPageSize, after)
		if err != nil {
			return nil, err
		}
		out = append(out, page.Items...)
		if page.After == "" || len(page.Items) == 0 {
			break
		}
		after = page.After
	}
	return out, nil
}

// GetPlaylist returns full playlist metadata + the first page of tracks
// (Spotify inlines up to ~100). Playlist.Tracks.Total tells the caller
// whether GetPlaylistTracks pagination is needed for the rest.
func (c *Client) GetPlaylist(ctx context.Context, id string) (*types.Playlist, error) {
	var p types.Playlist
	if err := c.do(ctx, http.MethodGet, "/v1/playlists/"+url.PathEscape(id), nil, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// GetPlaylistTracks returns one page of /v1/playlists/{id}/tracks. Used
// for playlists longer than the inline first page from GetPlaylist.
// Spotify caps this endpoint at 100 items per call (higher than the
// 50 most library endpoints accept).
func (c *Client) GetPlaylistTracks(ctx context.Context, id string, limit, offset int) (*types.PlaylistTracksPage, error) {
	q := url.Values{}
	q.Set("limit", strconv.Itoa(clampPlaylistLimit(limit)))
	q.Set("offset", strconv.Itoa(clampOffset(offset)))
	path := "/v1/playlists/" + url.PathEscape(id) + "/tracks?" + q.Encode()
	var page types.PlaylistTracksPage
	if err := c.do(ctx, http.MethodGet, path, nil, &page); err != nil {
		return nil, err
	}
	return &page, nil
}

// GetPlaylistTracksAll returns every playlist track from fromOffset up to
// total in one call, fetching the remaining pages concurrently (bounded by
// pageConcurrency) instead of the caller chaining one page at a time across
// the bridge. total is the caller's known Playlist.Tracks.Total. Returns
// nil when nothing remains.
func (c *Client) GetPlaylistTracksAll(ctx context.Context, id string, fromOffset, total int) ([]types.PlaylistTrack, error) {
	const pageSize = 100 // /v1/playlists/{id}/tracks caps at 100 per call.
	return collectPaged(ctx, fromOffset, total, pageSize, func(ctx context.Context, off int) ([]types.PlaylistTrack, error) {
		page, err := c.GetPlaylistTracks(ctx, id, pageSize, off)
		if err != nil {
			return nil, err
		}
		return page.Items, nil
	})
}

// clampPlaylistLimit honours the 100-per-call window /v1/playlists/{id}/
// tracks accepts (vs the 50 most other endpoints use). Zero or negative
// inputs default to 100.
func clampPlaylistLimit(l int) int {
	switch {
	case l <= 0:
		return 100
	case l > 100:
		return 100
	default:
		return l
	}
}

// validSearchKinds is the set of "type" values /v1/search accepts. We
// validate so a typo in the frontend surfaces locally rather than as an
// opaque 400 from Spotify.
var validSearchKinds = map[string]struct{}{
	"track": {}, "album": {}, "artist": {}, "playlist": {},
	"show": {}, "episode": {}, "audiobook": {},
}

// Search queries Spotify's catalog. kinds is the list of "type" values
// (track, album, artist, playlist). Empty kinds defaults to all four.
// Returns sub-pages only for the kinds requested.
func (c *Client) Search(ctx context.Context, query string, kinds []string, limit, offset int) (*types.SearchResults, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, errors.New("webapi: empty search query")
	}
	if len(kinds) == 0 {
		kinds = []string{"track", "album", "artist", "playlist"}
	}
	for _, k := range kinds {
		if _, ok := validSearchKinds[k]; !ok {
			return nil, fmt.Errorf("webapi: invalid search kind %q", k)
		}
	}

	qs := url.Values{}
	qs.Set("q", q)
	qs.Set("type", strings.Join(kinds, ","))
	qs.Set("limit", strconv.Itoa(clampLimit(limit)))
	qs.Set("offset", strconv.Itoa(clampOffset(offset)))

	var sr types.SearchResults
	if err := c.do(ctx, http.MethodGet, "/v1/search?"+qs.Encode(), nil, &sr); err != nil {
		return nil, err
	}
	compactSearchResults(&sr)
	return &sr, nil
}

// compactSearchResults drops the null/empty entries Spotify's /v1/search
// returns. The "playlists" sub-page in particular is riddled with null items
// (a long-standing Spotify API quirk); JSON-decoded into value structs they
// become zero values with an empty ID, which render as blank rows. Filtering
// here keeps every consumer (Search page, command palette) clean.
func compactSearchResults(sr *types.SearchResults) {
	if sr == nil {
		return
	}
	if sr.Tracks != nil {
		sr.Tracks.Items = filterByID(sr.Tracks.Items, func(t types.Track) string { return t.ID })
	}
	if sr.Albums != nil {
		sr.Albums.Items = filterByID(sr.Albums.Items, func(a types.Album) string { return a.ID })
	}
	if sr.Artists != nil {
		sr.Artists.Items = filterByID(sr.Artists.Items, func(a types.Artist) string { return a.ID })
	}
	if sr.Playlists != nil {
		sr.Playlists.Items = filterByID(sr.Playlists.Items, func(p types.Playlist) string { return p.ID })
	}
}

// filterByID returns the items whose id() is non-empty, preserving order and
// reusing the backing array.
func filterByID[T any](items []T, id func(T) string) []T {
	out := items[:0:0]
	for _, it := range items {
		if id(it) != "" {
			out = append(out, it)
		}
	}
	return out
}

// GetQueue returns the now-playing track plus the upcoming queue. Returns
// (nil, nil) when there is no active playback context.
func (c *Client) GetQueue(ctx context.Context) (*types.Queue, error) {
	var q types.Queue
	status, err := c.doRaw(ctx, http.MethodGet, "/v1/me/player/queue", nil, &q)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNoContent {
		return nil, nil
	}
	return &q, nil
}

// AddToQueue appends a track or episode to the user's queue. uri must be
// a Spotify URI (track or episode); empty uri is rejected locally.
func (c *Client) AddToQueue(ctx context.Context, uri, deviceID string) error {
	if uri == "" {
		return errors.New("webapi: empty uri")
	}
	qs := url.Values{}
	qs.Set("uri", uri)
	if deviceID != "" {
		qs.Set("device_id", deviceID)
	}
	return c.do(ctx, http.MethodPost, "/v1/me/player/queue?"+qs.Encode(), nil, nil)
}

// ----------------------------------------------------------------------
// Library / saved-state mutations
//
// Toggle whether the signed-in user has Liked / Saved / Followed a given
// entity, and read current state. All "contains" reads come back as a
// bare JSON array of bools aligned to the input ids — decoded straight
// into *[]bool via the shared c.do helper. Spotify enforces per-call
// caps on every endpoint (track/artist follow: 50, album save: 20,
// playlist-follow check: 5); callers chunk upstream.
// ----------------------------------------------------------------------

// CheckSavedTracks reports whether each track id is in the user's Liked
// Songs. Returns booleans in the same order as ids.
func (c *Client) CheckSavedTracks(ctx context.Context, ids []string) ([]bool, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if len(ids) > 50 {
		return nil, fmt.Errorf("webapi: CheckSavedTracks: %d ids exceeds batch cap of 50", len(ids))
	}
	q := url.Values{}
	q.Set("ids", strings.Join(ids, ","))
	var out []bool
	if err := c.do(ctx, http.MethodGet, "/v1/me/tracks/contains?"+q.Encode(), nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// SaveTracks adds tracks to the user's Liked Songs. Max 50 ids per call.
func (c *Client) SaveTracks(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if len(ids) > 50 {
		return fmt.Errorf("webapi: SaveTracks: %d ids exceeds batch cap of 50", len(ids))
	}
	q := url.Values{}
	q.Set("ids", strings.Join(ids, ","))
	return c.do(ctx, http.MethodPut, "/v1/me/tracks?"+q.Encode(), nil, nil)
}

// RemoveSavedTracks removes tracks from Liked Songs. Max 50 ids per call.
func (c *Client) RemoveSavedTracks(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if len(ids) > 50 {
		return fmt.Errorf("webapi: RemoveSavedTracks: %d ids exceeds batch cap of 50", len(ids))
	}
	q := url.Values{}
	q.Set("ids", strings.Join(ids, ","))
	return c.do(ctx, http.MethodDelete, "/v1/me/tracks?"+q.Encode(), nil, nil)
}

// CheckSavedAlbums reports whether each album id is in the user's saved
// albums. Spotify caps this endpoint at 20 ids per call (lower than the
// 50 most library endpoints accept).
func (c *Client) CheckSavedAlbums(ctx context.Context, ids []string) ([]bool, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if len(ids) > 20 {
		return nil, fmt.Errorf("webapi: CheckSavedAlbums: %d ids exceeds batch cap of 20", len(ids))
	}
	q := url.Values{}
	q.Set("ids", strings.Join(ids, ","))
	var out []bool
	if err := c.do(ctx, http.MethodGet, "/v1/me/albums/contains?"+q.Encode(), nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// SaveAlbums adds albums to the user's library. Max 20 ids per call.
func (c *Client) SaveAlbums(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if len(ids) > 20 {
		return fmt.Errorf("webapi: SaveAlbums: %d ids exceeds batch cap of 20", len(ids))
	}
	q := url.Values{}
	q.Set("ids", strings.Join(ids, ","))
	return c.do(ctx, http.MethodPut, "/v1/me/albums?"+q.Encode(), nil, nil)
}

// RemoveSavedAlbums removes albums from the user's library. Max 20 ids.
func (c *Client) RemoveSavedAlbums(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if len(ids) > 20 {
		return fmt.Errorf("webapi: RemoveSavedAlbums: %d ids exceeds batch cap of 20", len(ids))
	}
	q := url.Values{}
	q.Set("ids", strings.Join(ids, ","))
	return c.do(ctx, http.MethodDelete, "/v1/me/albums?"+q.Encode(), nil, nil)
}

// CheckFollowingArtists reports whether each artist is followed by the
// signed-in user. Max 50 ids per call.
func (c *Client) CheckFollowingArtists(ctx context.Context, ids []string) ([]bool, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if len(ids) > 50 {
		return nil, fmt.Errorf("webapi: CheckFollowingArtists: %d ids exceeds batch cap of 50", len(ids))
	}
	q := url.Values{}
	q.Set("type", "artist")
	q.Set("ids", strings.Join(ids, ","))
	var out []bool
	if err := c.do(ctx, http.MethodGet, "/v1/me/following/contains?"+q.Encode(), nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// FollowArtists adds artists to the user's followed list. Max 50 ids.
func (c *Client) FollowArtists(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if len(ids) > 50 {
		return fmt.Errorf("webapi: FollowArtists: %d ids exceeds batch cap of 50", len(ids))
	}
	q := url.Values{}
	q.Set("type", "artist")
	q.Set("ids", strings.Join(ids, ","))
	return c.do(ctx, http.MethodPut, "/v1/me/following?"+q.Encode(), nil, nil)
}

// UnfollowArtists removes artists from the user's followed list. Max 50.
func (c *Client) UnfollowArtists(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if len(ids) > 50 {
		return fmt.Errorf("webapi: UnfollowArtists: %d ids exceeds batch cap of 50", len(ids))
	}
	q := url.Values{}
	q.Set("type", "artist")
	q.Set("ids", strings.Join(ids, ","))
	return c.do(ctx, http.MethodDelete, "/v1/me/following?"+q.Encode(), nil, nil)
}

// CheckUsersFollowPlaylist reports whether each user follows the given
// playlist. Spotify caps this at 5 user ids per call. Pass the signed-in
// user's id to learn whether *they* follow the playlist — that's how
// Spotify models "saved to library" for playlists.
func (c *Client) CheckUsersFollowPlaylist(ctx context.Context, playlistID string, userIDs []string) ([]bool, error) {
	if playlistID == "" {
		return nil, errors.New("webapi: empty playlist id")
	}
	if len(userIDs) == 0 {
		return nil, nil
	}
	if len(userIDs) > 5 {
		return nil, fmt.Errorf("webapi: CheckUsersFollowPlaylist: %d ids exceeds batch cap of 5", len(userIDs))
	}
	q := url.Values{}
	q.Set("ids", strings.Join(userIDs, ","))
	path := "/v1/playlists/" + url.PathEscape(playlistID) + "/followers/contains?" + q.Encode()
	var out []bool
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// FollowPlaylist subscribes the user to a playlist (Spotify's "save to
// library"). public=false keeps the follow off the user's public
// profile, matching the desktop client's default.
func (c *Client) FollowPlaylist(ctx context.Context, playlistID string, public bool) error {
	if playlistID == "" {
		return errors.New("webapi: empty playlist id")
	}
	body := map[string]any{"public": public}
	path := "/v1/playlists/" + url.PathEscape(playlistID) + "/followers"
	return c.do(ctx, http.MethodPut, path, body, nil)
}

// UnfollowPlaylist removes the user as a follower of the playlist. For
// playlists the user owns, this is also Spotify's "delete playlist"
// mechanism — the API has no separate DELETE /v1/playlists/{id} verb.
func (c *Client) UnfollowPlaylist(ctx context.Context, playlistID string) error {
	if playlistID == "" {
		return errors.New("webapi: empty playlist id")
	}
	path := "/v1/playlists/" + url.PathEscape(playlistID) + "/followers"
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}

// AddTracksToPlaylist appends track/episode URIs to a playlist
// (POST /v1/playlists/{id}/tracks). Spotify caps a single call at 100
// URIs; callers chunk. Empty uris is a no-op.
func (c *Client) AddTracksToPlaylist(ctx context.Context, playlistID string, uris []string) error {
	if playlistID == "" {
		return errors.New("webapi: empty playlist id")
	}
	if len(uris) == 0 {
		return nil
	}
	if len(uris) > 100 {
		return fmt.Errorf("webapi: AddTracksToPlaylist: %d uris exceeds batch cap of 100", len(uris))
	}
	body := map[string]any{"uris": uris}
	path := "/v1/playlists/" + url.PathEscape(playlistID) + "/tracks"
	return c.do(ctx, http.MethodPost, path, body, nil)
}

// CreatePlaylist creates a playlist owned by userID and returns it
// (POST /v1/users/{id}/playlists). public=false makes a private
// playlist; description may be empty.
func (c *Client) CreatePlaylist(ctx context.Context, userID, name, description string, public bool) (*types.Playlist, error) {
	if userID == "" {
		return nil, errors.New("webapi: empty user id")
	}
	if name == "" {
		return nil, errors.New("webapi: empty playlist name")
	}
	body := map[string]any{"name": name, "public": public}
	if description != "" {
		body["description"] = description
	}
	var p types.Playlist
	path := "/v1/users/" + url.PathEscape(userID) + "/playlists"
	if err := c.do(ctx, http.MethodPost, path, body, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// ChangePlaylistDetails updates a playlist's name, description, and
// public flag (PUT /v1/playlists/{id}). Only the owner may call this;
// Spotify returns 403 otherwise.
func (c *Client) ChangePlaylistDetails(ctx context.Context, playlistID, name, description string, public bool) error {
	if playlistID == "" {
		return errors.New("webapi: empty playlist id")
	}
	body := map[string]any{"name": name, "public": public, "description": description}
	path := "/v1/playlists/" + url.PathEscape(playlistID)
	return c.do(ctx, http.MethodPut, path, body, nil)
}

// clampLimit constrains a page-size argument to Spotify's [1,50] window.
// Zero or negative inputs default to 20 (Spotify's documented default).
func clampLimit(l int) int {
	switch {
	case l <= 0:
		return 20
	case l > 50:
		return 50
	default:
		return l
	}
}

func clampOffset(o int) int {
	if o < 0 {
		return 0
	}
	return o
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	_, err := c.doRaw(ctx, method, path, body, out)
	return err
}

// retryDelay is the backoff between Spotify-retry attempts on transient
// 5xx / 429. 500ms is enough for the typical CDN hiccup without making
// the user feel like the UI is hung.
const retryDelay = 500 * time.Millisecond

// maxAttempts is total attempts including the first try — so 2 means
// one retry. Bumping past 2 burns user time on flapping failures; the
// frontend toast already promises a friendly "try again" message.
const maxAttempts = 2

// maxRetryAfter caps how long a Retry-After will actually be honoured
// (aria.fm-j71).
//
// Retrying sooner than the server asked is what compounds rate limiting, so
// a short Retry-After is obeyed. But every call here is behind a user action
// — a click that is waiting on a result — and blocking a click for the 30s
// Spotify sometimes asks for is worse than failing it. Past this cap the
// request gives up immediately and returns the 429, rather than either
// ignoring the header or hanging the UI.
const maxRetryAfter = 5 * time.Second

// parseRetryAfter reads an RFC 9110 Retry-After value: either a whole number
// of seconds or an HTTP-date. Returns ok=false when the header is absent or
// unparseable, so the caller can fall back to its own backoff rather than
// treating a malformed header as "retry immediately".
//
// A date in the past, or a negative delay, is a zero wait rather than an
// error: the server is saying "now", which is a legitimate answer.
func parseRetryAfter(h string, now time.Time) (time.Duration, bool) {
	h = strings.TrimSpace(h)
	if h == "" {
		return 0, false
	}
	if secs, err := strconv.Atoi(h); err == nil {
		if secs < 0 {
			return 0, true
		}
		return time.Duration(secs) * time.Second, true
	}
	if when, err := http.ParseTime(h); err == nil {
		d := when.Sub(now)
		if d < 0 {
			return 0, true
		}
		return d, true
	}
	return 0, false
}

// retryWait decides how long to wait before the next attempt, and whether to
// make one at all, given the server's Retry-After (0 when it sent none).
//
// A fixed 500ms retry into an active rate limit is another request the limiter
// counts, which is how a 429 becomes a longer 429 — so a Retry-After is
// obeyed. Three rules, and each exists for a different reason:
//
//   - No header, or a zero/past one: the fixed backoff. "Now" from the server
//     still does not mean hammering it.
//   - Shorter than the fixed backoff: the fixed backoff. Only an HTTP-date can
//     land here, since seconds granularity cannot express less than a second;
//     a date 200ms out must not make us retry faster than we would have
//     without any header at all.
//   - Longer than the cap: do not retry. Every call here is behind a click
//     that is waiting, and blocking it for the 30s Spotify sometimes asks for
//     is worse than failing it (aria.fm-j71).
func retryWait(retryAfter time.Duration) (time.Duration, bool) {
	if retryAfter > maxRetryAfter {
		return 0, false
	}
	if retryAfter < retryDelay {
		return retryDelay, true
	}
	return retryAfter, true
}

// doRaw issues the request, logging every attempt to the wails dev
// terminal and retrying once on transient server errors (5xx) and
// rate-limit (429). The request body is marshalled once outside the
// retry loop so each attempt sends an identical payload.
func (c *Client) doRaw(ctx context.Context, method, path string, body, out any) (int, error) {
	var raw []byte
	if body != nil {
		marshalled, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		raw = marshalled
	}

	var lastStatus int
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		status, retryAfter, err := c.doOnce(ctx, method, path, raw, out)
		lastStatus = status
		lastErr = err
		if err == nil {
			return status, nil
		}
		if !isRetryable(status) || attempt == maxAttempts {
			return status, err
		}

		delay, retry := retryWait(retryAfter)
		if !retry {
			log.Printf("webapi: %s %s → %d, Retry-After %s exceeds the %s cap; not retrying",
				method, path, status, retryAfter, maxRetryAfter)
			return status, err
		}

		// Honour ctx cancellation so an unmounting page doesn't keep
		// the backoff alive past its useful life.
		select {
		case <-ctx.Done():
			return status, ctx.Err()
		case <-time.After(delay):
		}
	}
	return lastStatus, lastErr
}

// doOnce performs a single HTTP attempt — no retry. Logs one line per
// call to the wails dev terminal so the post-mortem on any Spotify
// issue starts from a clear timeline of what we hit and what came back.
// The second return is the server's Retry-After as a duration, or 0 when it
// sent none — doRaw needs the header, and a status code cannot carry it.
func (c *Client) doOnce(ctx context.Context, method, path string, body []byte, out any) (int, time.Duration, error) {
	// Zero until a response arrives; every early return below predates one.
	var retryAfter time.Duration
	token, err := c.tokens.GetAccessToken(ctx)
	if err != nil {
		return 0, retryAfter, fmt.Errorf("webapi: get token: %w", err)
	}
	if token == "" {
		// Never send a bearer-less request — Spotify 401s it as "Access
		// token missing" and 130 of those look like being signed out.
		return 0, retryAfter, fmt.Errorf("webapi: empty access token")
	}

	var reqBody io.Reader
	if body != nil {
		reqBody = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, baseURL+path, reqBody)
	if err != nil {
		return 0, retryAfter, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	start := time.Now()
	resp, err := c.http.Do(req)
	dur := time.Since(start).Round(time.Millisecond)
	if err != nil {
		log.Printf("webapi: %s %s → ERR (%s): %v", method, path, dur, err)
		return 0, retryAfter, fmt.Errorf("webapi: %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	// Read it here, before any branch: a Retry-After is worth honouring on a
	// 503 as much as on a 429, and both land below.
	if d, ok := parseRetryAfter(resp.Header.Get("Retry-After"), time.Now()); ok {
		retryAfter = d
	}

	rawResp, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		log.Printf("webapi: %s %s → %d (%s): read: %v", method, path, resp.StatusCode, dur, readErr)
		return resp.StatusCode, retryAfter, readErr
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		log.Printf("webapi: %s %s → %d (%s)", method, path, resp.StatusCode, dur)
		if out == nil || resp.StatusCode == http.StatusNoContent || len(rawResp) == 0 {
			return resp.StatusCode, retryAfter, nil
		}
		if err := json.Unmarshal(rawResp, out); err != nil {
			return resp.StatusCode, retryAfter, fmt.Errorf("webapi: decode %s %s: %w", method, path, err)
		}
		return resp.StatusCode, retryAfter, nil
	}

	apiErr := parseError(rawResp, resp.StatusCode)
	// Log the full parsed APIError on any non-2xx — message + reason
	// is the post-mortem evidence the frontend toast deliberately hides
	// behind a friendly summary.
	log.Printf("webapi: %s %s → %d (%s): %s", method, path, resp.StatusCode, dur, apiErr.Error())

	return resp.StatusCode, retryAfter, classifyError(path, apiErr)
}

// classifyError maps a non-2xx Spotify response onto the transient-device
// sentinels where the shape warrants it, and returns the *APIError as-is
// otherwise. Two shapes are recognised:
//
//   - reason NO_ACTIVE_DEVICE, on any path → ErrNoActiveDevice.
//   - a bare 404 on a device-scoped player path → ErrDeviceNotFound. The
//     path is the discriminator: content endpoints 404 for missing
//     entities, but a request that names a device_id under /v1/me/player
//     404s for a device Spotify cannot see (aria.fm-siet).
func classifyError(path string, apiErr *APIError) error {
	if apiErr.Reason == "NO_ACTIVE_DEVICE" {
		return ErrNoActiveDevice
	}
	if apiErr.Status == http.StatusNotFound && deviceScoped(path) {
		return ErrDeviceNotFound
	}
	return apiErr
}

// deviceScoped reports whether path is a player call that names a target
// device — /v1/me/player[/...] with a non-empty device_id query value.
func deviceScoped(path string) bool {
	u, err := url.Parse(path)
	if err != nil {
		return false
	}
	if u.Path != "/v1/me/player" && !strings.HasPrefix(u.Path, "/v1/me/player/") {
		return false
	}
	return u.Query().Get("device_id") != ""
}

// isRetryable returns true for status codes where another attempt is
// likely to succeed — 5xx (transient upstream issues) and 429 (rate
// limit). 4xx other than 429 are deterministic and would just reprint
// the same error.
func isRetryable(status int) bool {
	if status >= 500 && status < 600 {
		return true
	}
	if status == 429 {
		return true
	}
	return false
}

func parseError(raw []byte, status int) *APIError {
	var env struct {
		Error APIError `json:"error"`
	}
	if err := json.Unmarshal(raw, &env); err != nil || env.Error.Status == 0 {
		return &APIError{Status: status, Message: string(raw)}
	}
	return &env.Error
}
