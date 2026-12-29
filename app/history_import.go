package app

import (
	"bufio"
	"os"
	"strings"
	"time"

	"aria.fm/internal/history"
	"aria.fm/internal/tick"
)

// Bringing a history in from files (aria.fm-wl67.5): the provider's own
// export of it, or aria.fm's from another machine.
const (
	// detailsBatch is how many tracks one request asks about, which is the
	// most the provider takes.
	detailsBatch = 50
	// detailsEvery is the time between batches: about an hour for twenty
	// thousand tracks, at one request each time.
	detailsEvery = 10 * time.Second
	// detailsStale is how long "no such track" is taken at its word.
	detailsStale = 30 * 24 * time.Hour
	// detailsRest is how long asking rests after a failure.
	detailsRest = 10 * time.Minute
)

// ImportHistory adds the plays in the files at paths that the history does
// not have yet: the provider's export, as a zip, a folder or JSON files, or
// one file of aria.fm's own export. It works with recording switched off,
// since the listener asked for it by name.
func (a *App) ImportHistory(paths []string) (history.ImportResult, error) {
	h, err := a.playLog()
	if err != nil {
		return history.ImportResult{}, err
	}
	var res history.ImportResult
	if len(paths) == 1 && ownExport(paths[0]) {
		res, err = importOwn(h, paths[0])
	} else {
		a.historyMu.Lock()
		provider := a.historyProvider
		a.historyMu.Unlock()
		var st history.Streams
		if st, err = history.ReadStreams(paths, provider); err == nil {
			res, err = h.ImportStreams(st)
		}
	}
	if res.Added > 0 {
		a.emitEvent(PlayRecorded{})
	}
	if err != nil {
		historyLog.Warn("import failed", "added", res.Added, "err", err)
		return res, err
	}
	historyLog.Info("imported", "read", res.Read, "added", res.Added, "unread", res.Unread)
	return res, nil
}

// ownExport reports whether the file at path begins as aria.fm's export
// does: with an object on its first line, where the provider's is a list.
func ownExport(path string) bool {
	if strings.EqualFold(pathExt(path), ".zip") {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	b, err := bufio.NewReader(f).ReadByte()
	return err == nil && b == '{'
}

func importOwn(h *history.Store, path string) (res history.ImportResult, err error) {
	f, err := os.Open(path)
	if err != nil {
		return res, err
	}
	defer func() { _ = f.Close() }()
	res.Read, res.Added, err = h.Import(f)
	return res, err
}

// HistoryImported is what the log holds of the provider's export.
func (a *App) HistoryImported() (history.Imported, error) {
	h, err := a.playLog()
	if err != nil {
		return history.Imported{}, err
	}
	return h.Imported()
}

// detailsLoop fills in imported plays for as long as the app runs.
func (a *App) detailsLoop() {
	tick.Run(a.ctx, historyLog, tick.Tick{Name: "detailsLoop", Every: detailsEvery, Run: func() {
		if n, err := a.learnDetails(); err != nil {
			historyLog.Warn("imported plays were not looked up", "err", err)
		} else if n > 0 {
			historyLog.Info("imported plays looked up", "tracks", n)
		}
	}})
}

// learnDetails asks the provider for the album and artists of up to
// detailsBatch tracks an import only named, and fills them in. It returns
// how many tracks it settled, and does nothing when learnGenres would not.
func (a *App) learnDetails() (int, error) {
	h, err := a.playLog()
	if err != nil {
		return 0, nil
	}
	a.mu.RLock()
	connected := a.sessionState == SessionConnected
	a.mu.RUnlock()
	now := a.now()
	a.historyMu.Lock()
	resting, provider := now.Before(a.detailsRestUntil), a.historyProvider
	a.historyMu.Unlock()
	if !connected || resting || !a.auth.IsSignedIn() {
		return 0, nil
	}
	refs, err := h.TracksWithoutDetails(provider, now.Add(-detailsStale), detailsBatch)
	if err != nil || len(refs) == 0 {
		return 0, err
	}
	ids := make([]string, len(refs))
	refOf := make(map[string]string, len(refs))
	for i, ref := range refs {
		ids[i] = ref[strings.LastIndex(ref, ":")+1:]
		refOf[ids[i]] = ref
	}
	tracks, err := a.api.GetTracks(a.ctx, ids)
	if err != nil {
		a.historyMu.Lock()
		a.detailsRestUntil = now.Add(detailsRest)
		a.historyMu.Unlock()
		return 0, err
	}
	found := make([]history.TrackDetails, 0, len(tracks))
	for i, t := range tracks {
		ref := refOf[t.ID]
		if ref == "" && len(tracks) == len(refs) {
			// The answers are in the order asked. One under another id is
			// the same recording, as it is released where the account is.
			ref = refs[i]
		}
		d := history.TrackDetails{TrackRef: ref, AlbumRef: t.Album.URI, AlbumName: t.Album.Name, DurationMs: int64(t.DurationMs)}
		for _, ar := range t.Artists {
			d.Artists = append(d.Artists, history.Artist{Ref: ar.URI, Name: ar.Name})
		}
		found = append(found, d)
	}
	if err := h.SetTrackDetails(provider, refs, found, now); err != nil {
		return 0, err
	}
	if len(refs) < detailsBatch {
		// The last of them: an open Stats page reads the finished log.
		a.emitEvent(PlayRecorded{})
	}
	return len(refs), nil
}
