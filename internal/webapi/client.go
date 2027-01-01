// Package webapi is the Spotify Web API client.
package webapi

import (
	"aria.fm/internal/upstream"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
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

// HostPort is where the service answers.
var HostPort = baseURL[len("https://"):] + ":443"

// TokenSource hands out a fresh Spotify access token. auth.Manager
// satisfies this. Decoupling lets webapi be tested with a stub source.
type TokenSource interface {
	GetAccessToken(ctx context.Context) (string, error)
}

// TokenRenewer is a TokenSource that can replace a token the service refused
// before its time.
type TokenRenewer interface {
	RenewAccessToken(ctx context.Context, refused string) (string, error)
}

// ErrNoActiveDevice is returned when Spotify rejects a playback control
// call because no device is currently active. The UI should prompt the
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

// Error codes an error carries (ErrorCode) so the UI can pick copy by kind
// rather than by sniffing the message (aria.fm-n7mc). formatError in
// cmd/aria.fm/format.go is what reads them.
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
	// RetryAt is when a used-up quota is back (quota.go).
	RetryAt time.Time `json:"-"`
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

	quota quotaGate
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
// hydrate Album on each so the UI can render via the standard
// track row. Albums longer than that need GetAlbumTracks pagination —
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
// pageConcurrency. Returns nil when nothing remains.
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
// batched form is what a UI's hover warming funnels into to stay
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
// inline track lists that bloat the response). A caller that batches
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
	// Hydrate the embedded tracks on each album so the UI doesn't
	// re-derive Track.Album from the parent.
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
	status, err := c.doRaw(ctx, http.MethodGet, "/v1/me/player?additional_types=track,episode", nil, &ps)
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
// this app's own librespot session).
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
	status, err := c.doRaw(ctx, http.MethodGet, "/v1/me/player/currently-playing?additional_types=track,episode", nil, &resp)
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
func (c *Client) GetSavedAlbumsAll(ctx context.Context) ([]types.Album, error) {
	first, err := c.GetSavedAlbums(ctx, libraryPageSize, 0)
	if err != nil {
		return nil, err
	}
	// /v1/me/albums inlines each album's first ~50-track page (~12-20KB
	// apiece) and no library consumer reads it — the grids match on
	// name/artists and the album page refetches via GetAlbum. Drop it here
	// so the library holds no track lists it never shows.
	// A saved album Spotify no longer has comes back as "album": null,
	// an empty Album here: dropped, or the library shows a blank card that
	// can't be opened.
	out := make([]types.Album, 0, first.Total)
	for _, it := range first.Items {
		a := it.Album
		if a.ID == "" {
			continue
		}
		a.Tracks = nil
		out = append(out, a)
	}
	rest, err := collectPaged(ctx, libraryPageSize, first.Total, libraryPageSize,
		func(ctx context.Context, off int) ([]types.Album, error) {
			p, err := c.GetSavedAlbums(ctx, libraryPageSize, off)
			if err != nil {
				return nil, err
			}
			albums := make([]types.Album, 0, len(p.Items))
			for _, it := range p.Items {
				if it.Album.ID == "" {
					continue // null, as above
				}
				a := it.Album
				a.Tracks = nil
				albums = append(albums, a)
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

// GetPlaylistTracks returns one page of /v1/playlists/{id}/items. Used
// for playlists longer than the inline first page from GetPlaylist.
// Spotify caps this endpoint at 100 items per call (higher than the
// 50 most library endpoints accept).
func (c *Client) GetPlaylistTracks(ctx context.Context, id string, limit, offset int) (*types.PlaylistTracksPage, error) {
	q := url.Values{}
	q.Set("limit", strconv.Itoa(clampPlaylistLimit(limit)))
	q.Set("offset", strconv.Itoa(clampOffset(offset)))
	path := "/v1/playlists/" + url.PathEscape(id) + "/items?" + q.Encode()
	var page types.PlaylistTracksPage
	if err := c.do(ctx, http.MethodGet, path, nil, &page); err != nil {
		return nil, err
	}
	return &page, nil
}

// GetPlaylistTracksAll returns every playlist track from fromOffset up to
// total in one call, fetching the remaining pages concurrently (bounded by
// pageConcurrency). total is the caller's known Playlist.Tracks.Total.
// Returns nil when nothing remains.
func (c *Client) GetPlaylistTracksAll(ctx context.Context, id string, fromOffset, total int) ([]types.PlaylistTrack, error) {
	const pageSize = 100 // /v1/playlists/{id}/items caps at 100 per call.
	return collectPaged(ctx, fromOffset, total, pageSize, func(ctx context.Context, off int) ([]types.PlaylistTrack, error) {
		page, err := c.GetPlaylistTracks(ctx, id, pageSize, off)
		if err != nil {
			return nil, err
		}
		return page.Items, nil
	})
}

// clampPlaylistLimit honors the 100-per-call window /v1/playlists/{id}/
// items accepts (vs the 50 most other endpoints use). Zero or negative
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
// validate so a typo in a caller surfaces locally rather than as an
// opaque 400 from Spotify.
var validSearchKinds = map[string]struct{}{
	"track": {}, "album": {}, "artist": {}, "playlist": {},
	"show": {}, "episode": {},
}

// Search queries Spotify's catalog. kinds is the list of "type" values
// (track, album, artist, playlist, show, episode). Empty kinds
// defaults to the first four.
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

	limit, offset = clampLimit(limit), clampOffset(offset)
	if offset < searchDepth {
		limit = min(limit, searchDepth-offset)
	}
	page := func(ctx context.Context, at, n int) (*types.SearchResults, error) {
		qs := url.Values{}
		qs.Set("q", q)
		qs.Set("type", strings.Join(kinds, ","))
		qs.Set("limit", strconv.Itoa(n))
		qs.Set("offset", strconv.Itoa(at))
		var sr types.SearchResults
		if err := c.do(ctx, http.MethodGet, "/v1/search?"+qs.Encode(), nil, &sr); err != nil {
			return nil, err
		}
		return &sr, nil
	}

	first, err := page(ctx, offset, min(limit, searchPageMax))
	if err != nil {
		return nil, err
	}
	// The rest of what was asked for, unless every kind has already run out.
	// Neither total nor next is asked: for a client id on the Personal tier
	// both said a search was over with full pages still to come
	// (aria.fm-gq6v).
	end := offset + limit
	if !searchFilled(first, searchPageMax) {
		end = offset
	}
	rest, err := collectPaged(ctx, offset+searchPageMax, end, searchPageMax, func(ctx context.Context, at int) ([]*types.SearchResults, error) {
		sr, err := page(ctx, at, min(searchPageMax, offset+limit-at))
		if err != nil {
			return nil, err
		}
		return []*types.SearchResults{sr}, nil
	})
	if err != nil {
		return nil, err
	}
	for _, sr := range rest {
		joinSearchResults(first, sr)
	}
	// A full page has more after it, whatever its next says.
	if at := offset + limit; at < searchDepth {
		more := "/v1/search?offset=" + strconv.Itoa(at)
		if p := first.Tracks; p != nil && p.Next == "" && len(p.Items) >= limit {
			p.Next = more
		}
		if p := first.Albums; p != nil && p.Next == "" && len(p.Items) >= limit {
			p.Next = more
		}
		if p := first.Artists; p != nil && p.Next == "" && len(p.Items) >= limit {
			p.Next = more
		}
		if p := first.Playlists; p != nil && p.Next == "" && len(p.Items) >= limit {
			p.Next = more
		}
		if p := first.Shows; p != nil && p.Next == "" && len(p.Items) >= limit {
			p.Next = more
		}
		if p := first.Episodes; p != nil && p.Next == "" && len(p.Items) >= limit {
			p.Next = more
		}
	}
	compactSearchResults(first)
	return first, nil
}

// searchDepth is as far into a search as /v1/search goes.
const searchDepth = 1000

// searchPageMax is the most results of a kind /v1/search returns at once to
// a client id on the Personal tier (aria.fm-gq6v).
const searchPageMax = 10

// searchFilled is whether any kind has n results, so may have more.
func searchFilled(sr *types.SearchResults, n int) bool {
	return sr.Tracks != nil && len(sr.Tracks.Items) >= n ||
		sr.Albums != nil && len(sr.Albums.Items) >= n ||
		sr.Artists != nil && len(sr.Artists.Items) >= n ||
		sr.Playlists != nil && len(sr.Playlists.Items) >= n ||
		sr.Shows != nil && len(sr.Shows.Items) >= n ||
		sr.Episodes != nil && len(sr.Episodes.Items) >= n
}

// joinSearchResults adds the page that follows into's, so into reads as the
// one longer page: its next is the later page's, and its total the larger.
func joinSearchResults(into, page *types.SearchResults) {
	if a, b := into.Tracks, page.Tracks; a != nil && b != nil {
		a.Items, a.Limit, a.Next, a.Total = append(a.Items, b.Items...), a.Limit+b.Limit, b.Next, max(a.Total, b.Total)
	}
	if a, b := into.Albums, page.Albums; a != nil && b != nil {
		a.Items, a.Limit, a.Next, a.Total = append(a.Items, b.Items...), a.Limit+b.Limit, b.Next, max(a.Total, b.Total)
	}
	if a, b := into.Artists, page.Artists; a != nil && b != nil {
		a.Items, a.Limit, a.Next, a.Total = append(a.Items, b.Items...), a.Limit+b.Limit, b.Next, max(a.Total, b.Total)
	}
	if a, b := into.Playlists, page.Playlists; a != nil && b != nil {
		a.Items, a.Limit, a.Next, a.Total = append(a.Items, b.Items...), a.Limit+b.Limit, b.Next, max(a.Total, b.Total)
	}
	if a, b := into.Shows, page.Shows; a != nil && b != nil {
		a.Items, a.Limit, a.Next, a.Total = append(a.Items, b.Items...), a.Limit+b.Limit, b.Next, max(a.Total, b.Total)
	}
	if a, b := into.Episodes, page.Episodes; a != nil && b != nil {
		a.Items, a.Limit, a.Next, a.Total = append(a.Items, b.Items...), a.Limit+b.Limit, b.Next, max(a.Total, b.Total)
	}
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
	if sr.Shows != nil {
		sr.Shows.Items = filterByID(sr.Shows.Items, func(p types.Show) string { return p.ID })
	}
	if sr.Episodes != nil {
		sr.Episodes.Items = filterByID(sr.Episodes.Items, func(p types.Episode) string { return p.ID })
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
	// The list can hold an entry that is nothing: after the newest episode
	// of a podcast it ends in one, which was a blank row of 0:00
	// (aria.fm-4ppe.5).
	q.Queue = slices.DeleteFunc(q.Queue, func(t types.Track) bool { return t.Name == "" })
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
// Liked songs, saved albums, followed artists and saved playlists are one
// library, addressed by URI at /v1/me/library. The older call
// per kind is refused to client ids on the Personal tier (aria.fm-gq6v).
// ----------------------------------------------------------------------

// libraryBatch is the most URIs /v1/me/library takes in one call.
const libraryBatch = 40

// libraryPaths are the calls for ids of one kind, each within libraryBatch.
func libraryPaths(path, kind string, ids []string) []string {
	var out []string
	for part := range slices.Chunk(ids, libraryBatch) {
		uris := make([]string, len(part))
		for i, id := range part {
			uris[i] = "spotify:" + kind + ":" + id
		}
		out = append(out, path+"?"+url.Values{"uris": {strings.Join(uris, ",")}}.Encode())
	}
	return out
}

func (c *Client) libraryContains(ctx context.Context, kind string, ids []string) ([]bool, error) {
	var out []bool
	for _, path := range libraryPaths("/v1/me/library/contains", kind, ids) {
		var part []bool
		if err := c.do(ctx, http.MethodGet, path, nil, &part); err != nil {
			return nil, err
		}
		out = append(out, part...)
	}
	return out, nil
}

func (c *Client) libraryChange(ctx context.Context, method, kind string, ids []string) error {
	for _, path := range libraryPaths("/v1/me/library", kind, ids) {
		if err := c.do(ctx, method, path, nil, nil); err != nil {
			return err
		}
	}
	return nil
}

// CheckSavedTracks reports whether each track is in the user's Liked Songs, in the order of
// ids. Max 50 ids per call.
func (c *Client) CheckSavedTracks(ctx context.Context, ids []string) ([]bool, error) {
	if len(ids) > 50 {
		return nil, fmt.Errorf("webapi: CheckSavedTracks: %d ids exceeds batch cap of 50", len(ids))
	}
	return c.libraryContains(ctx, "track", ids)
}

// SaveTracks adds tracks to the user's Liked Songs. Max 50 ids per call.
func (c *Client) SaveTracks(ctx context.Context, ids []string) error {
	if len(ids) > 50 {
		return fmt.Errorf("webapi: SaveTracks: %d ids exceeds batch cap of 50", len(ids))
	}
	return c.libraryChange(ctx, http.MethodPut, "track", ids)
}

// RemoveSavedTracks removes tracks from Liked Songs. Max 50 ids per call.
func (c *Client) RemoveSavedTracks(ctx context.Context, ids []string) error {
	if len(ids) > 50 {
		return fmt.Errorf("webapi: RemoveSavedTracks: %d ids exceeds batch cap of 50", len(ids))
	}
	return c.libraryChange(ctx, http.MethodDelete, "track", ids)
}

// CheckSavedAlbums reports whether each album is in the user's library, in the order of
// ids. Max 20 ids per call.
func (c *Client) CheckSavedAlbums(ctx context.Context, ids []string) ([]bool, error) {
	if len(ids) > 20 {
		return nil, fmt.Errorf("webapi: CheckSavedAlbums: %d ids exceeds batch cap of 20", len(ids))
	}
	return c.libraryContains(ctx, "album", ids)
}

// SaveAlbums adds albums to the user's library. Max 20 ids per call.
func (c *Client) SaveAlbums(ctx context.Context, ids []string) error {
	if len(ids) > 20 {
		return fmt.Errorf("webapi: SaveAlbums: %d ids exceeds batch cap of 20", len(ids))
	}
	return c.libraryChange(ctx, http.MethodPut, "album", ids)
}

// RemoveSavedAlbums removes albums from the user's library. Max 20 ids per call.
func (c *Client) RemoveSavedAlbums(ctx context.Context, ids []string) error {
	if len(ids) > 20 {
		return fmt.Errorf("webapi: RemoveSavedAlbums: %d ids exceeds batch cap of 20", len(ids))
	}
	return c.libraryChange(ctx, http.MethodDelete, "album", ids)
}

// CheckFollowingArtists reports whether each artist is followed by the user, in the order of
// ids. Max 50 ids per call.
func (c *Client) CheckFollowingArtists(ctx context.Context, ids []string) ([]bool, error) {
	if len(ids) > 50 {
		return nil, fmt.Errorf("webapi: CheckFollowingArtists: %d ids exceeds batch cap of 50", len(ids))
	}
	return c.libraryContains(ctx, "artist", ids)
}

// FollowArtists adds artists to the user's followed list. Max 50 ids per call.
func (c *Client) FollowArtists(ctx context.Context, ids []string) error {
	if len(ids) > 50 {
		return fmt.Errorf("webapi: FollowArtists: %d ids exceeds batch cap of 50", len(ids))
	}
	return c.libraryChange(ctx, http.MethodPut, "artist", ids)
}

// UnfollowArtists removes artists from the user's followed list. Max 50 ids per call.
func (c *Client) UnfollowArtists(ctx context.Context, ids []string) error {
	if len(ids) > 50 {
		return fmt.Errorf("webapi: UnfollowArtists: %d ids exceeds batch cap of 50", len(ids))
	}
	return c.libraryChange(ctx, http.MethodDelete, "artist", ids)
}

// CheckSavedPlaylist reports whether the signed-in user has the playlist in
// their library.
func (c *Client) CheckSavedPlaylist(ctx context.Context, playlistID string) (bool, error) {
	if playlistID == "" {
		return false, errors.New("webapi: empty playlist id")
	}
	out, err := c.libraryContains(ctx, "playlist", []string{playlistID})
	return len(out) > 0 && out[0], err
}

// FollowPlaylist saves a playlist to the user's library. The call has
// no public flag, so whether it shows on the user's profile is not ours to
// say.
func (c *Client) FollowPlaylist(ctx context.Context, playlistID string) error {
	if playlistID == "" {
		return errors.New("webapi: empty playlist id")
	}
	return c.libraryChange(ctx, http.MethodPut, "playlist", []string{playlistID})
}

// UnfollowPlaylist removes a playlist from the user's library. For
// playlists the user owns, this is also Spotify's "delete playlist"
// mechanism — the API has no separate DELETE /v1/playlists/{id} verb.
func (c *Client) UnfollowPlaylist(ctx context.Context, playlistID string) error {
	if playlistID == "" {
		return errors.New("webapi: empty playlist id")
	}
	return c.libraryChange(ctx, http.MethodDelete, "playlist", []string{playlistID})
}

// AddTracksToPlaylist appends track/episode URIs to a playlist
// (POST /v1/playlists/{id}/items). Spotify caps a single call at 100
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
	path := "/v1/playlists/" + url.PathEscape(playlistID) + "/items"
	return c.do(ctx, http.MethodPost, path, body, nil)
}

// CreatePlaylist creates a playlist owned by the signed-in user and returns
// it (POST /v1/me/playlists). public=false makes a private playlist;
// description may be empty.
func (c *Client) CreatePlaylist(ctx context.Context, name, description string, public bool) (*types.Playlist, error) {
	if name == "" {
		return nil, errors.New("webapi: empty playlist name")
	}
	body := map[string]any{"name": name, "public": public}
	if description != "" {
		body["description"] = description
	}
	var p types.Playlist
	if err := c.do(ctx, http.MethodPost, "/v1/me/playlists", body, &p); err != nil {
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
// UI's toast already promises a friendly "try again" message.
const maxAttempts = 2

// maxRetryAfter caps how long a Retry-After will be honored (aria.fm-j71).
// Every call here is behind a waiting click, and blocking it for the 30s
// Spotify sometimes asks for is worse than failing it, so past the cap the
// request returns the 429 immediately.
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
// Retrying sooner than the server asked turns a 429 into a longer 429, so a
// Retry-After is obeyed, but never below the fixed backoff (a zero, past or
// sub-second HTTP-date must not mean hammering). Past maxRetryAfter there is
// no retry (aria.fm-j71).
func retryWait(retryAfter time.Duration) (time.Duration, bool) {
	if retryAfter > maxRetryAfter {
		return 0, false
	}
	if retryAfter < retryDelay {
		return retryDelay, true
	}
	return retryAfter, true
}

// doRaw issues the request, logging every attempt and retrying once on
// transient server errors (5xx) and rate-limit (429). The request body is
// marshaled once outside the retry loop so each attempt sends an identical
// payload.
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
		if _, spent := QuotaUntil(err); spent || !isRetryable(status) || attempt == maxAttempts {
			return status, err
		}

		delay, retry := retryWait(retryAfter)
		if !retry {
			webapiLog.Warn("Retry-After exceeds the cap; not retrying",
				"method", method, "path", path, "status", status, "retry_after", retryAfter, "cap", maxRetryAfter)
			return status, err
		}

		// Honor ctx cancellation so a shutdown doesn't wait out the
		// backoff.
		select {
		case <-ctx.Done():
			return status, ctx.Err()
		case <-time.After(delay):
		}
	}
	return lastStatus, lastErr
}

// doOnce performs a single HTTP attempt, no retry. Logs one line per call
// so a post-mortem on any Spotify issue starts from a clear timeline.
// The second return is the server's Retry-After as a duration, or 0 when it
// sent none — doRaw needs the header, and a status code cannot carry it.
func (c *Client) doOnce(ctx context.Context, method, path string, body []byte, out any) (int, time.Duration, error) {
	// Zero until a response arrives; every early return below predates one.
	var retryAfter time.Duration
	ep := endpoint(method, path)
	if spent := c.quota.check(ep, time.Now()); spent != nil {
		return spent.Status, time.Until(spent.RetryAt), spent
	}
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
	req.Header.Set("Authorization", bearer+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	start := time.Now()
	resp, err := c.send(req, token)
	dur := time.Since(start).Round(time.Millisecond)
	if err != nil {
		webapiLog.Warn(method+" "+path+" → ERR", "dur", dur, "err", err)
		return 0, retryAfter, fmt.Errorf("webapi: %s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	// Read it here, before any branch: a Retry-After is worth honoring on a
	// 503 as much as on a 429, and both land below.
	if d, ok := parseRetryAfter(resp.Header.Get("Retry-After"), time.Now()); ok {
		retryAfter = d
	}

	rawResp, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		webapiLog.Warn(method+" "+path+" → read failed", "status", resp.StatusCode, "dur", dur, "err", readErr)
		return resp.StatusCode, retryAfter, readErr
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		webapiLog.Info(method+" "+path, "status", resp.StatusCode, "dur", dur)
		if out == nil || resp.StatusCode == http.StatusNoContent || len(rawResp) == 0 {
			return resp.StatusCode, retryAfter, nil
		}
		if err := json.Unmarshal(rawResp, out); err != nil {
			return resp.StatusCode, retryAfter, fmt.Errorf("webapi: decode %s %s: %w", method, path, err)
		}
		return resp.StatusCode, retryAfter, nil
	}

	apiErr := parseError(rawResp, resp.StatusCode)
	if apiErr.Status == http.StatusTooManyRequests && apiErr.Reason == reasonQuota {
		if retryAfter <= 0 {
			retryAfter = quotaWaitUnknown
		}
		// Wall clock time: the monotonic clock stops while the computer
		// sleeps, and this wait is hours long (aria.fm-kw5t.6).
		apiErr.RetryAt = time.Now().Add(retryAfter).Round(0)
		c.quota.close(ep, apiErr.RetryAt)
	}
	// Log the full parsed APIError on any non-2xx — message + reason
	// is the post-mortem evidence the UI's toast deliberately hides
	// behind a friendly summary.
	webapiLog.Warn(method+" "+path, "status", resp.StatusCode, "dur", dur, "err", apiErr.Error())

	return resp.StatusCode, retryAfter, classifyError(path, apiErr)
}

const bearer = "Bearer "

// send is c.http.Do, and once more with a new token when the service refuses
// the one req carries. The refusal stands when there is no other to be had.
func (c *Client) send(req *http.Request, token string) (*http.Response, error) {
	resp, err := c.http.Do(req)
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		return resp, err
	}
	r, ok := c.tokens.(TokenRenewer)
	if !ok {
		return resp, nil
	}
	fresh, err := r.RenewAccessToken(req.Context(), token)
	if err != nil {
		webapiLog.Warn("the access token was refused and could not be renewed", "err", err)
		return resp, nil
	}
	if fresh == "" || fresh == token {
		return resp, nil
	}
	again := req.Clone(req.Context())
	if req.GetBody != nil {
		if again.Body, err = req.GetBody(); err != nil {
			return resp, nil
		}
	}
	again.Header.Set("Authorization", bearer+fresh)
	_ = resp.Body.Close()
	webapiLog.Info("the access token was refused; asking again with a new one", "path", req.URL.Path)
	return c.http.Do(again)
}

// classifyError maps a non-2xx Spotify response onto the transient-device
// sentinels where the shape warrants it, and returns the *APIError as-is
// otherwise. Two shapes are recognized:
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
