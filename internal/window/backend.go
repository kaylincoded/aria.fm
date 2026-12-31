package window

import (
	"context"
	"time"

	"aria.fm/app"
	"aria.fm/internal/audio/eq"
	"aria.fm/internal/history"
	"aria.fm/internal/report"
	"aria.fm/internal/settings"
	"aria.fm/internal/updater"
	"aria.fm/internal/webapi"
	"aria.fm/internal/whatsnew"
	"aria.fm/pkg/types"
	sdk "aria.fm/sdk/schema/v1alpha1"
)

// Backend is every app.App method the UI calls (the set the 0.8.x app called
// through lib/backend.ts), with App's own signatures, so the live app satisfies it as it is and a
// test can stand in for it. Calls may block on the network: make them off
// the main thread (shell.run, load).
type Backend interface {
	ActiveAutoplay() (on bool, name string)
	ActiveRadioSeed() string
	AddToQueue(uri string) error
	AddTracksToPlaylist(playlistID string, uris []string) error
	ApplyUpdate(downloadURL string) error
	ChangePlaylistDetails(playlistID, name, description string, public bool) error
	CheckFollowingArtists(ids []string) ([]bool, error)
	CheckForUpdate() (*updater.UpdateInfo, error)
	GetUpdateChannel() string
	SetUpdateChannel(channel string) error
	GetInstallSource() updater.InstallSource
	CheckSavedAlbums(ids []string) ([]bool, error)
	CheckSavedPlaylist(playlistID string) (bool, error)
	CheckSavedTracks(ids []string) ([]bool, error)
	ClearCache() error
	CreatePlaylist(name, description string) (*types.Playlist, error)
	Devices() (*app.Devices, error)
	DismissWhatsNew() error
	FollowArtists(ids []string) error
	FollowPlaylist(playlistID string) error
	GetAccountProfile() (*webapi.CurrentUser, error)
	GetAlbum(id string) (*types.Album, error)
	GetAlbumTracksAll(id string, offset int) ([]types.Track, error)
	GetAlbums(ids []string) ([]types.Album, error)
	GetArtist(id string) (*types.Artist, error)
	GetArtistAlbums(id, includeGroups string, limit, offset int) (*types.AlbumsPage, error)
	GetArtistMonthlyListeners(id string) (int64, error)
	GetArtistAbout(id string) (*types.ArtistAbout, error)
	GetArtistRelated(id string) []types.Artist
	GetArtistTopTracks(id string) ([]types.Track, error)
	GetArtists(ids []string) ([]types.Artist, error)
	GetCacheStats() types.CacheStats
	GetCurrentUserID() (string, error)
	GetEQBands() []float64
	GetEQPresets() []eq.Preset
	GetFollowedArtistsAll() ([]types.Artist, error)
	GetLocalVolume() int
	GetLyrics(trackURI string) (*types.Lyrics, error)
	GetMyPlaylistsAll() ([]types.Playlist, error)
	CurrentPlaybackSnapshot() (*types.PlaybackState, error)
	GetPlaylist(id string) (*types.Playlist, error)
	GetPlaylistTracksAll(id string, offset, total int) ([]types.PlaylistTrack, error)
	GetQueue() (*types.Queue, error)
	GetReachState() app.ReachStatePayload
	GetSavedAlbumsAll() ([]types.Album, error)
	GetSavedTracks(limit, offset int) (*types.SavedTracksPage, error)
	GetSavedTracksAll() ([]types.SavedTrack, error)
	GetSessionState() app.SessionStatePayload
	GetSettings() settings.Settings
	// SetAllowExplicit stores whether songs marked explicit are played
	// (aria.fm-0hrx.14).
	SetAllowExplicit(on bool) error
	GetStation(seedURI string) (*types.StationView, error)
	GetTrackCredits(trackURI string) (*types.TrackCredits, error)
	// Podcasts and episodes (aria.fm-4ppe). kind is "show" or "episode".
	GetShow(id string) (*types.Show, error)
	GetShowEpisodes(id string, limit, offset int) (*types.EpisodesPage, error)
	GetLockedEpisodes(showID string, limit, offset int) ([]string, error)
	GetEpisode(id string) (*types.Episode, error)
	EpisodesInProgress() ([]types.Episode, error)
	ClearEpisodeProgress(id string, at int) error
	RestoreEpisodeProgress(id string) error
	GetSavedShowsAll() ([]types.Show, error)
	GetSavedEpisodesAll() ([]types.Episode, error)
	CheckPodcasts(kind string, ids []string) ([]bool, error)
	SavePodcasts(kind string, ids []string) error
	RemovePodcasts(kind string, ids []string) error
	// SetLibraryTabHidden takes a tab off the Library page.
	SetLibraryTabHidden(tab string, hidden bool) error
	GetTrack(id string) (*types.Track, error)
	GetVersion() string
	GetWhatsNew() *whatsnew.Notes
	HasMediaControls() bool
	IsManagedInstall() bool
	IsSignedIn() bool
	// Soloist is how far along Soloist is, and the rest its setup
	// (aria.fm-hlxw.1).
	Soloist() app.SoloistState
	SetUpSoloist(key string) error
	RetrySoloist()
	SkipSoloist() error
	RemoveSoloist()
	// AllowSoloist lets the network through the firewall for its setup.
	AllowSoloist() error
	Next() error
	Pause() error
	PendingWhatsNew() *whatsnew.Notes
	Play(req types.PlayRequest) error
	PlayOn(deviceID string) error
	PlayFromLibrary(trackURI string) error
	PlayQueueAt(uri string) error
	// EditQueue sets the songs the listener queued, by id or URI
	// (panel_queue_edit.go, aria.fm-0hrx.9).
	EditQueue(entries []string) error
	PlayStation(seedURI string, trackURIs []string) error
	QueueTracks(tracks []types.Track) (int, error)
	Previous() error
	RemoveSavedAlbums(ids []string) error
	RemoveSavedTracks(ids []string) error
	Resume() error
	RetryConnect() error
	SaveAlbums(ids []string) error
	// SaveEQCurve keeps the equalizer's gains under a name and chooses
	// them; DeleteEQCurve forgets a kept curve (aria.fm-0hrx.19).
	SaveEQCurve(name string, gains []float64) error
	DeleteEQCurve(name string) error
	SaveTracks(ids []string) error
	Search(query string, kinds []string, limit, offset int) (*sdk.SearchResponse, error)
	Seek(positionMs int) error
	SetAutoCheckUpdates(on bool) error
	SetAutoplay(mode string) error
	// SetCrossfade is how many seconds one song fades into the next, 0 for
	// none; CrossfadeNote why it can't work here, "" when it can
	// (aria.fm-0hrx.12).
	SetCrossfade(seconds int) error
	CrossfadeNote() string
	SetEQ(enabled bool, preset string, gains []float64) error
	SetHotkeyHints(mode string) error
	// SetMonoAudio plays the mean of the two channels in both
	// (aria.fm-0hrx.17).
	SetMonoAudio(on bool) error
	SetMediaControls(on bool) error
	SetNormalisation(mode string) error
	SetRepeat(state string) error
	SetShuffle(on bool) error
	SetTheme(ref string) error
	// SetCoverColor is whether the window takes its colors from the cover
	// playing (aria.fm-kw5t.1).
	SetCoverColor(on bool) error
	// SetVolumeLevel is how loud normalization aims: "loud", "normal" or
	// "quiet" (aria.fm-0hrx.17).
	SetVolumeLevel(level string) error
	SetVolume(percent int) error
	SetWhatsNewAutoShow(on bool) error
	SettingsPath() string
	ShuffleLibrary() error
	SignIn() error
	// The sign-in with the listener's own Client ID, and giving up on one
	// that is waiting for the browser (aria.fm-gq6v).
	OwnClientID() string
	CheckClientID(id string) (bool, error)
	SignInWithClientID(id string) error
	CancelSignIn()
	SignOut() error
	StartRadio(seedURI string) error
	StatsOverview(q history.OverviewQuery) (*history.Overview, error)
	StatsTop(q history.TopQuery) (*history.TopPage, error)
	StatsGenres(q history.GenresQuery) (*history.Genres, error)
	StatsGenre(q history.GenreQuery) (*history.GenrePage, error)
	StatsArtist(q history.ArtistQuery) (*history.ArtistPage, error)
	StatsRecents(q history.Query, loc *time.Location) (*history.RecentsPage, error)
	StatsRecap(q history.RecapQuery) (*history.Recap, error)
	StatsOwn(q history.OwnQuery) (*history.Own, error)
	StatsTrackPlays(refs []string) (map[string]int, error)
	StatsFirstPlay() (int64, error)
	SetKeepHistory(on bool) error
	// Connections (aria.fm-becq, aria.fm-o7x6).
	IntegrationsStatus() app.IntegrationsStatus
	ConnectLastFM() (string, error)
	CancelLastFM()
	ConnectListenBrainz(token, server string) (string, error)
	DisconnectScrobble(service string) error
	SetScrobblePaused(service string, paused bool) error
	ScrobbleBacklog(service string) (int, error)
	SendScrobbleBacklog(service string) (int, error)
	DismissScrobbleBacklog(service string) error
	SetDiscordPresence(on bool) error
	HistoryCount() (int, error)
	ExportHistory(path string) (int, error)
	ImportHistory(paths []string) (history.ImportResult, error)
	HistoryImported() (history.Imported, error)
	DeleteHistory() error
	HistoryCountBetween(fromMs, toMs int64) (int, error)
	DeleteHistoryBetween(fromMs, toMs int64) (int, error)
	RemoveFromHistory(playID int64) error
	UnfollowArtists(ids []string) error
	UnfollowPlaylist(playlistID string) error
	UpdateCacheLimit(bytes uint64) error
	// The bug report (aria.fm-gxdu): what it can carry, scrubbed, and
	// sending it.
	GatherReport(logPath string) app.ReportAttachments
	SendReport(ctx context.Context, r report.Report) (report.Receipt, error)
}

var _ Backend = (*app.App)(nil)
