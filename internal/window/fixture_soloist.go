package window

import (
	"strings"

	"aria.fm/app"
	"aria.fm/internal/soloist"
)

// The fixture's Soloist: what it is told, and the stage a test puts it at.

func (f *fixture) Soloist() app.SoloistState { return f.solo }

func (f *fixture) SetUpSoloist(key string) error {
	if !soloist.ValidKey(strings.TrimSpace(key)) {
		return soloist.ErrKey
	}
	f.record("set-up-soloist:" + key)
	return nil
}

func (f *fixture) RetrySoloist() { f.record("retry-soloist") }

func (f *fixture) SkipSoloist() error { f.record("skip-soloist"); return nil }

func (f *fixture) AllowSoloist() error { f.record("allow-soloist"); return f.soloWallErr }

func (f *fixture) RemoveSoloist() { f.record("remove-soloist") }
