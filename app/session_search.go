package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"aria.fm/pkg/types"
)

// Search through the session (aria.fm-q0ea, stage 2): pathfinder's persisted
// search queries, POSTed through the engine's signed request, so a search
// needs no Client ID and spends none of the Web API's quota.
//
// Policy: the session is asked first and the Web API only when the session
// cannot answer. One session request answers every kind at once, where a
// Client ID on the Personal tier needs a Web API request per ten results
// (aria.fm-gq6v); an own Client ID is refused or rate limited on more and
// more of the Web API, and the session is what the rest of the epic moves
// to. The Web API stays behind it while this path is unproven live: it
// answers when the engine is too old to sign requests, the session is not
// up, every hash is retired, the service is rate limiting the session, or an
// answer is not a search result. Only when both fail does the listener see
// "Search is unavailable right now", never an empty result standing in for
// "no matches". ARIA_SEARCH=session or ARIA_SEARCH=webapi asks one path
// alone, for checking each on its own.

// searchQuery is one persisted query: its operation and the hashes it has
// had, newest first. The service retires a hash every few months and then
// answers it with 412; the next one is tried. The current ones are in its
// web player bundle (xpui: `"searchDesktop","query","<hash>"`).
type searchQuery struct {
	op     string
	hashes []string
}

// searchDesktop answers every kind in one answer: what a search of several
// kinds asks, and a kind's own query falls back to.
var searchDesktop = searchQuery{"searchDesktop", []string{
	"eef7cc54888d91bdd6802623477873caa3948ae173a0c34fd86827b267e94c03", // xpui 1.3.12
	"fcad5a3e0d5af727fb76966f06971c19cfa2275e6ff7671196753e008611873c",
	"3c9d3f60dac5dea3876b6db3f534192b1c1d90032c4233c1bbaba526db41eb31",
	"4801118d4a100f756e833d33984436a3899cff359c532f8fd3aaf174b60b3b49",
	"db61238974d27839a136c9dc02bfdbe3fab7635f21cf85976ebff9a1ee281345", // xpui 1.2.96
}}

// searchKindQueries are the kinds' own queries: an answer a tenth the size
// of searchDesktop's, with a next offset to read on from.
var searchKindQueries = map[string]searchQuery{
	"track": {"searchTracks", []string{
		"b02683192a98dde7966b5e6655a79eeb62713eab703eda9902c932818dd52751", // xpui 1.3.12
		"59ee4a659c32e9ad894a71308207594a65ba67bb6b632b183abe97303a51fa55", // xpui 1.2.96
	}},
	"album": {"searchAlbums", []string{
		"202cb3305e31e5a0767ba7925f28bd728cf8f8b0217e6da43909056071cd70e9",
		"64ae1fe6df380b038c0a65a2606d3361bc270de6870b2fdc99cf0848b1efa6d3",
	}},
	"artist": {"searchArtists", []string{
		"7bf95d754fdbe32c8b161fbbe54d1ae50974900df4dce4c8f1afcbcad153224d",
		"270905851ba5c7faca81cfe053c2dbd8ceb4f156a0e0ef4b385af75ab69ffd13",
	}},
	"playlist": {"searchPlaylists", []string{
		"d520014e748f9ea44f7707d8df1819867ac1205e8b7f3e28f22fe5fc858921b1",
	}},
	"show": {"searchPodcasts", []string{
		"0195d9f61b43606d490bca64c3456e3593528cea6cc05c7e822c7c42beed0f4e",
	}},
	"episode": {"searchEpisodes", []string{
		"dbc56e15e7c1254f11d499e8647343bbf28a5594e14a8f5c8b1e7eee67a55740",
		"c9ee277c533bd3f191f9f09bee04f8e4e81bdc48f4d2fadbf67e504c75dc3fe1",
	}},
}

// pathfinderPlatform is the platform the engine's version string belongs to.
const pathfinderPlatform = "Win32_x86_64"

// searchRetiredPause is how long a query whose every hash was refused is
// left alone before it is tried again, so each keystroke does not walk the
// whole list.
const searchRetiredPause = 30 * time.Minute

// searchLimitedDefault is the wait after a 429 that names none.
const searchLimitedDefault = 30 * time.Second

// searchMaxLimit is the most of a kind one answer is asked for.
const searchMaxLimit = 50

// errSearchRetired is every hash of a query refused.
var errSearchRetired = errors.New("search query retired")

// errSearchShape is an answer that came back 200 but is not a search result.
var errSearchShape = errors.New("answer is not a search result")

// searchLimitedError is the service rate limiting the session's searches.
type searchLimitedError struct{ until time.Time }

func (e *searchLimitedError) Error() string {
	return "search rate limited until " + e.until.Format(time.RFC3339)
}

// SearchUnavailableError is what the listener reads when neither the session
// nor the Web API could search: the reason is logged, the copy is the same.
type SearchUnavailableError struct{ wait time.Duration }

func (e *SearchUnavailableError) Error() string {
	if e.wait <= 0 {
		return "Search is unavailable right now. Try again later."
	}
	if e.wait < time.Minute {
		return fmt.Sprintf("Search is unavailable right now. Try again in %d seconds.", int(e.wait.Seconds()+0.5))
	}
	return fmt.Sprintf("Search is unavailable right now. Try again in %d minutes.", int(e.wait.Minutes()+0.5))
}

// requester sends one signed request through the session.
type requester func(method, url string, headers map[string]string, body []byte) (status int, answer []byte, retryAfter time.Duration, err error)

// pathSearch searches through pathfinder, remembering each query's working
// hash, which queries are retired, and a rate limit's end.
type pathSearch struct {
	send requester
	now  func() time.Time

	mu      sync.Mutex
	working map[string]int       // op → index of the hash that last answered
	retired map[string]time.Time // op → when every hash was refused
	limited time.Time            // no request before this
}

func newPathSearch(send requester, now func() time.Time) *pathSearch {
	return &pathSearch{send: send, now: now, working: map[string]int{}, retired: map[string]time.Time{}}
}

// search answers like the Web API's search: kinds (empty means the four
// music kinds), at most limit of each from offset. op is the query that
// answered.
func (p *pathSearch) search(query string, kinds []string, limit, offset int) (r *types.SearchResults, op string, err error) {
	term := searchTerm(query)
	if term == "" {
		return nil, "", errors.New("empty search query")
	}
	if len(kinds) == 0 {
		kinds = []string{"track", "album", "artist", "playlist"}
	}
	limit = min(max(limit, 1), searchMaxLimit)
	offset = max(offset, 0)
	vars := map[string]any{
		"searchTerm":                    term,
		"offset":                        offset,
		"limit":                         limit,
		"numberOfTopResults":            5,
		"includeAudiobooks":             false,
		"includeArtistHasConcertsField": false,
		"includePreReleases":            false,
		"includeLocalConcertsField":     false,
		"includeAuthors":                false,
	}
	var data *searchV2
	if q, ok := searchKindQueries[kinds[0]]; ok && len(kinds) == 1 {
		data, err = p.ask(q, vars)
		op = q.op
		var limited *searchLimitedError
		if err != nil && !errors.As(err, &limited) {
			appLog.Warn("search: kind's own query failed, asking searchDesktop", "op", q.op, "err", err)
			data, err = nil, nil
		}
	}
	if data == nil && err == nil {
		data, err = p.ask(searchDesktop, vars)
		op = searchDesktop.op
	}
	if err != nil {
		return nil, op, err
	}
	return data.results(kinds, offset, limit), op, nil
}

// ask runs q from its working hash on, moving to the next on a 412.
func (p *pathSearch) ask(q searchQuery, vars map[string]any) (*searchV2, error) {
	p.mu.Lock()
	now := p.now()
	if now.Before(p.limited) {
		until := p.limited
		p.mu.Unlock()
		return nil, &searchLimitedError{until}
	}
	if at, ok := p.retired[q.op]; ok && now.Sub(at) < searchRetiredPause {
		p.mu.Unlock()
		return nil, fmt.Errorf("%s: %w", q.op, errSearchRetired)
	}
	start := p.working[q.op]
	p.mu.Unlock()

	for step := range q.hashes {
		i := (start + step) % len(q.hashes)
		body, _ := json.Marshal(map[string]any{
			"variables":     vars,
			"operationName": q.op,
			"extensions":    map[string]any{"persistedQuery": map[string]any{"version": 1, "sha256Hash": q.hashes[i]}},
		})
		status, raw, retry, err := p.send(http.MethodPost, pathfinderBase+"/v2/query", map[string]string{
			"content-type": "application/json;charset=UTF-8",
			"accept":       "application/json",
			"app-platform": pathfinderPlatform,
		}, body)
		if err != nil {
			return nil, err
		}
		switch {
		case status == http.StatusTooManyRequests:
			if retry <= 0 {
				retry = searchLimitedDefault
			}
			until := p.now().Add(retry)
			p.mu.Lock()
			p.limited = until
			p.mu.Unlock()
			appLog.Warn("search: rate limited", "op", q.op, "retry_after", retry)
			return nil, &searchLimitedError{until}
		case status == http.StatusPreconditionFailed || status == http.StatusOK && persistedQueryMissing(raw):
			appLog.Warn("search: hash retired, trying the next", "op", q.op, "hash", q.hashes[i][:8], "status", status)
			continue
		case status != http.StatusOK:
			return nil, fmt.Errorf("%s: status %d", q.op, status)
		}
		data, err := parseSearchV2(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", q.op, err)
		}
		p.mu.Lock()
		p.working[q.op] = i
		delete(p.retired, q.op)
		p.mu.Unlock()
		return data, nil
	}
	p.mu.Lock()
	p.retired[q.op] = p.now()
	p.mu.Unlock()
	appLog.Error("search: every hash retired", "op", q.op, "hashes", len(q.hashes))
	return nil, fmt.Errorf("%s: %w", q.op, errSearchRetired)
}

// persistedQueryMissing is the 200 a GET of a retired hash answers.
func persistedQueryMissing(raw []byte) bool {
	var resp struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if json.Unmarshal(raw, &resp) != nil {
		return false
	}
	for _, e := range resp.Errors {
		if strings.Contains(e.Message, "PersistedQueryNotFound") {
			return true
		}
	}
	return false
}

// searchTerm is query as free text: pathfinder takes no Web API field
// filters (track:"x", artist:y), so their words are kept and the names
// dropped.
func searchTerm(query string) string {
	words := strings.Fields(strings.ReplaceAll(query, `"`, " "))
	out := words[:0]
	for _, w := range words {
		for _, f := range []string{"track:", "artist:", "album:", "isrc:", "year:", "genre:"} {
			w = strings.TrimPrefix(w, f)
		}
		if w != "" {
			out = append(out, w)
		}
	}
	return strings.Join(out, " ")
}

// searchOrder says which paths a search asks, from ARIA_SEARCH.
func searchOrder() (session, webAPI bool) {
	switch os.Getenv("ARIA_SEARCH") {
	case "session":
		return true, false
	case "webapi":
		return false, true
	}
	return true, true
}

// pathSearcher is the session's search, nil when the engine cannot sign
// requests.
func (a *App) pathSearcher() *pathSearch {
	eng := a.librespot
	if eng == nil || !eng.CanAuthedRequest() {
		return nil
	}
	a.pathSearchOnce.Do(func() {
		a.pathSearch = newPathSearch(eng.AuthedRequest, time.Now)
	})
	return a.pathSearch
}

// searchResults asks the session, then the Web API (the policy above).
func (a *App) searchResults(query string, kinds []string, limit, offset int) (*types.SearchResults, error) {
	useSession, useWeb := searchOrder()
	start := time.Now()
	var sessionErr error
	if p := a.pathSearcher(); useSession && p != nil {
		r, op, err := p.search(query, kinds, limit, offset)
		if err == nil {
			appLog.Info("search answered", "by", "session", "op", op, "kinds", len(kinds), "ms", time.Since(start).Milliseconds())
			return r, nil
		}
		sessionErr = err
		appLog.Warn("search: session could not answer", "op", op, "err", err, "web_api_next", useWeb)
	} else if useSession {
		sessionErr = errors.New("engine cannot sign requests")
	}
	if !useWeb {
		return nil, unavailable(sessionErr, time.Now())
	}
	r, err := a.api.Search(a.ctx, query, kinds, limit, offset)
	if err == nil {
		appLog.Info("search answered", "by", "webapi", "kinds", len(kinds), "ms", time.Since(start).Milliseconds())
		return r, nil
	}
	appLog.Warn("search: Web API could not answer", "err", err, "session_err", sessionErr)
	var limited *searchLimitedError
	if errors.Is(sessionErr, errSearchRetired) || errors.As(sessionErr, &limited) {
		return nil, unavailable(sessionErr, time.Now())
	}
	return nil, err
}

// unavailable is the listener's copy for a session failure that has no
// Web API behind it: a retired query or a rate limit says search is
// unavailable (with the wait when the service named one); anything else is
// passed on as it is.
func unavailable(err error, now time.Time) error {
	var limited *searchLimitedError
	switch {
	case errors.As(err, &limited):
		return &SearchUnavailableError{wait: limited.until.Sub(now)}
	case errors.Is(err, errSearchRetired):
		return &SearchUnavailableError{}
	}
	return err
}

// searchV2 is the part of a search answer read here. Each kind's section is
// nil when the answer has none.
type searchV2 struct {
	Tracks    *searchSection[searchTrackItem] `json:"tracksV2"`
	Albums    *searchSection[searchWrapped]   `json:"albumsV2"`
	Artists   *searchSection[searchWrapped]   `json:"artists"`
	Playlists *searchSection[searchWrapped]   `json:"playlists"`
	Podcasts  *searchSection[searchWrapped]   `json:"podcasts"`
	Episodes  *searchSection[searchWrapped]   `json:"episodes"`
}

type searchSection[T any] struct {
	Total  int `json:"totalCount"`
	Paging *struct {
		Next *int `json:"nextOffset"`
	} `json:"pagingInfo"`
	Items []T `json:"items"`
}

// searchTrackItem wraps a track one level deeper than the other kinds.
type searchTrackItem struct {
	Item searchWrapped `json:"item"`
}

// searchWrapped is one result: its kind (__typename) and its fields, of
// which each kind reads its own. A result the listener cannot have here
// comes as another kind (NotFound, RestrictedContent) and is skipped.
type searchWrapped struct {
	Data searchEntity `json:"data"`
}

type searchEntity struct {
	Typename    string `json:"__typename"`
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Type        string `json:"type"`
	Duration    struct {
		Ms int `json:"totalMilliseconds"`
	} `json:"duration"`
	ContentRating struct {
		Label string `json:"label"`
	} `json:"contentRating"`
	Playability pathfinderPlayability `json:"playability"`
	Artists     struct {
		Items []searchArtistRef `json:"items"`
	} `json:"artists"`
	AlbumOfTrack struct {
		URI      string           `json:"uri"`
		Name     string           `json:"name"`
		CoverArt pathfinderImages `json:"coverArt"`
	} `json:"albumOfTrack"`
	CoverArt pathfinderImages `json:"coverArt"`
	Date     struct {
		Year      int    `json:"year"`
		ISO       string `json:"isoString"`
		Precision string `json:"precision"`
	} `json:"date"`
	ReleaseDate struct {
		ISO       string `json:"isoString"`
		Precision string `json:"precision"`
	} `json:"releaseDate"`
	Profile struct {
		Name string `json:"name"`
	} `json:"profile"`
	Visuals struct {
		AvatarImage pathfinderImages `json:"avatarImage"`
	} `json:"visuals"`
	Images struct {
		Items []pathfinderImages `json:"items"`
	} `json:"images"`
	OwnerV2 struct {
		Data struct {
			Name     string `json:"name"`
			Username string `json:"username"`
			URI      string `json:"uri"`
		} `json:"data"`
	} `json:"ownerV2"`
	Publisher struct {
		Name string `json:"name"`
	} `json:"publisher"`
	PodcastV2 struct {
		Data struct {
			URI      string           `json:"uri"`
			Name     string           `json:"name"`
			CoverArt pathfinderImages `json:"coverArt"`
		} `json:"data"`
	} `json:"podcastV2"`
}

type searchArtistRef struct {
	URI     string `json:"uri"`
	Profile struct {
		Name string `json:"name"`
	} `json:"profile"`
}

// parseSearchV2 reads data.searchV2, refusing a 200 that is not a search
// result: GraphQL errors with no data, or data without searchV2.
func parseSearchV2(raw []byte) (*searchV2, error) {
	var resp struct {
		Data *struct {
			SearchV2 *searchV2 `json:"searchV2"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("%w: %v", errSearchShape, err)
	}
	if resp.Data == nil || resp.Data.SearchV2 == nil {
		if len(resp.Errors) > 0 {
			return nil, fmt.Errorf("%w: %s", errSearchShape, resp.Errors[0].Message)
		}
		return nil, errSearchShape
	}
	return resp.Data.SearchV2, nil
}

// results maps the answer onto the Web API's search results, one page per
// kind asked. A page's next is set from the kind's own paging, or, in
// searchDesktop's answer, which has none, from its total.
func (d *searchV2) results(kinds []string, offset, limit int) *types.SearchResults {
	out := &types.SearchResults{}
	for _, k := range kinds {
		switch k {
		case "track":
			p := &types.TracksPage{Items: []types.Track{}, Offset: offset, Limit: limit}
			if s := d.Tracks; s != nil {
				for _, it := range s.Items {
					if t, ok := it.Item.Data.track(); ok {
						p.Items = append(p.Items, t)
					}
				}
				p.Total, p.Next = s.Total, sectionNext(s.Paging, s.Total, offset, len(s.Items))
			}
			out.Tracks = p
		case "album":
			p := &types.AlbumsPage{Items: []types.Album{}, Offset: offset, Limit: limit}
			if s := d.Albums; s != nil {
				for _, it := range s.Items {
					if al, ok := it.Data.album(); ok {
						p.Items = append(p.Items, al)
					}
				}
				p.Total, p.Next = s.Total, sectionNext(s.Paging, s.Total, offset, len(s.Items))
			}
			out.Albums = p
		case "artist":
			p := &types.ArtistsPage{Items: []types.Artist{}, Offset: offset, Limit: limit}
			if s := d.Artists; s != nil {
				for _, it := range s.Items {
					if ar, ok := it.Data.artist(); ok {
						p.Items = append(p.Items, ar)
					}
				}
				p.Total, p.Next = s.Total, sectionNext(s.Paging, s.Total, offset, len(s.Items))
			}
			out.Artists = p
		case "playlist":
			p := &types.PlaylistsPage{Items: []types.Playlist{}, Offset: offset, Limit: limit}
			if s := d.Playlists; s != nil {
				for _, it := range s.Items {
					if pl, ok := it.Data.playlist(); ok {
						p.Items = append(p.Items, pl)
					}
				}
				p.Total, p.Next = s.Total, sectionNext(s.Paging, s.Total, offset, len(s.Items))
			}
			out.Playlists = p
		case "show":
			p := &types.ShowsPage{Items: []types.Show{}, Offset: offset, Limit: limit}
			if s := d.Podcasts; s != nil {
				for _, it := range s.Items {
					if sh, ok := it.Data.show(); ok {
						p.Items = append(p.Items, sh)
					}
				}
				p.Total, p.Next = s.Total, sectionNext(s.Paging, s.Total, offset, len(s.Items))
			}
			out.Shows = p
		case "episode":
			p := &types.EpisodesPage{Items: []types.Episode{}, Offset: offset, Limit: limit}
			if s := d.Episodes; s != nil {
				for _, it := range s.Items {
					if ep, ok := it.Data.episode(); ok {
						p.Items = append(p.Items, ep)
					}
				}
				p.Total, p.Next = s.Total, sectionNext(s.Paging, s.Total, offset, len(s.Items))
			}
			out.Episodes = p
		}
	}
	return out
}

// sectionNext is where the kind's list reads on, as the Web API writes a
// next link (only its offset is read), or "" at its end.
func sectionNext(paging *struct {
	Next *int `json:"nextOffset"`
}, total, offset, n int) string {
	at := 0
	switch {
	case paging != nil && paging.Next != nil:
		at = *paging.Next
	case paging == nil && n > 0 && offset+n < total:
		at = offset + n
	}
	if at <= offset {
		return ""
	}
	return "search?offset=" + strconv.Itoa(at)
}

func searchArtists(refs []searchArtistRef) []types.Artist {
	out := make([]types.Artist, 0, len(refs))
	for _, r := range refs {
		out = append(out, types.Artist{ID: lastPart(r.URI), URI: r.URI, Name: r.Profile.Name})
	}
	return out
}

func (e *searchEntity) track() (types.Track, bool) {
	if e.Typename != "Track" || e.URI == "" || e.Name == "" {
		return types.Track{}, false
	}
	al := e.AlbumOfTrack
	return types.Track{
		ID: lastPart(e.URI), URI: e.URI, Name: e.Name, DurationMs: e.Duration.Ms,
		Explicit: e.ContentRating.Label == "EXPLICIT", IsPlayable: e.Playability.Playable,
		Artists: searchArtists(e.Artists.Items),
		Album:   types.Album{ID: lastPart(al.URI), URI: al.URI, Name: al.Name, Images: largestFirst(al.CoverArt.Sources)},
	}, true
}

func (e *searchEntity) album() (types.Album, bool) {
	if e.Typename != "Album" || e.URI == "" || e.Name == "" {
		return types.Album{}, false
	}
	r := pathfinderRelease{ID: lastPart(e.URI), URI: e.URI, Name: e.Name, Type: e.Type, CoverArt: e.CoverArt}
	r.Date.ISO, r.Date.Precision = e.Date.ISO, e.Date.Precision
	al := r.album()
	if al.ReleaseDate == "" && e.Date.Year > 0 {
		al.ReleaseDate, al.ReleaseDatePrecision = strconv.Itoa(e.Date.Year), "year"
	}
	al.Artists = searchArtists(e.Artists.Items)
	return al, true
}

func (e *searchEntity) artist() (types.Artist, bool) {
	if e.Typename != "Artist" || e.URI == "" || e.Profile.Name == "" {
		return types.Artist{}, false
	}
	return types.Artist{ID: lastPart(e.URI), URI: e.URI, Name: e.Profile.Name, Images: largestFirst(e.Visuals.AvatarImage.Sources)}, true
}

func (e *searchEntity) playlist() (types.Playlist, bool) {
	if e.Typename != "Playlist" || e.URI == "" || e.Name == "" {
		return types.Playlist{}, false
	}
	o := e.OwnerV2.Data
	p := types.Playlist{
		ID: lastPart(e.URI), URI: e.URI, Name: e.Name, Description: e.Description,
		Owner: types.UserRef{ID: o.Username, DisplayName: o.Name, URI: o.URI},
	}
	if p.Owner.DisplayName == "" {
		p.Owner.DisplayName = o.Username
	}
	if len(e.Images.Items) > 0 {
		p.Images = largestFirst(e.Images.Items[0].Sources)
	}
	return p, true
}

func (e *searchEntity) show() (types.Show, bool) {
	if e.Typename != "Podcast" || e.URI == "" || e.Name == "" {
		return types.Show{}, false
	}
	return types.Show{ID: lastPart(e.URI), URI: e.URI, Name: e.Name, Publisher: e.Publisher.Name, Images: largestFirst(e.CoverArt.Sources)}, true
}

func (e *searchEntity) episode() (types.Episode, bool) {
	if e.Typename != "Episode" || e.URI == "" || e.Name == "" {
		return types.Episode{}, false
	}
	ep := types.Episode{
		ID: lastPart(e.URI), URI: e.URI, Name: e.Name, Description: e.Description,
		DurationMs: e.Duration.Ms, Explicit: e.ContentRating.Label == "EXPLICIT",
		Images: largestFirst(e.CoverArt.Sources), IsPlayable: e.Playability.Playable,
	}
	if iso := e.ReleaseDate.ISO; iso != "" {
		precision := strings.ToLower(e.ReleaseDate.Precision)
		n := map[string]int{"year": 4, "month": 7}[precision]
		if n == 0 {
			n, precision = 10, "day"
		}
		ep.ReleaseDate, ep.ReleaseDatePrecision = iso[:min(n, len(iso))], precision
	}
	if s := e.PodcastV2.Data; s.URI != "" {
		ep.Show = &types.Show{ID: lastPart(s.URI), URI: s.URI, Name: s.Name, Images: largestFirst(s.CoverArt.Sources)}
	}
	return ep, true
}
