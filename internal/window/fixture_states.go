package window

import (
	"errors"

	"aria.fm/app"
	"aria.fm/internal/whatsnew"
	"aria.fm/pkg/types"
)

// The fixture's answers for the app's states and dialogs (aria.fm-epux.8):
// the account, the two connectivity axes, the release notes and one track's
// credits.

// session and reach are what the fixture reports; a test sets them before
// the shell asks.
type fixtureConn struct {
	session app.SessionStatePayload
	reach   app.ReachStatePayload
	// creditsFail and creditsNone stand in for the two ways the credits
	// endpoint answers other than with credits.
	creditsFail, creditsNone bool
	// notes is what PendingWhatsNew offers, nil for a version with none.
	notes *whatsnew.Notes
	// signInErr is what SignIn fails with, nil for a sign-in that works.
	signInErr error
	// clientID is the listener's own, and clientIDErr what signing in with
	// one fails with; clientIDWait holds it at the browser until closed.
	clientID     string
	clientIDErr  error
	clientIDWait chan struct{}
	// clientIDCheck answers for a Client ID; nil, each one exists.
	clientIDCheck func(id string) (bool, error)
	// signInWait holds the plain sign-in there the same way.
	signInWait chan struct{}
}

func (f *fixture) GetSessionState() app.SessionStatePayload { return f.conn.session }
func (f *fixture) GetReachState() app.ReachStatePayload     { return f.conn.reach }

func (f *fixture) SignIn() error {
	f.record("sign-in")
	if f.conn.signInWait != nil {
		<-f.conn.signInWait
	}
	return f.conn.signInErr
}
func (f *fixture) OwnClientID() string { return f.conn.clientID }
func (f *fixture) CancelSignIn()       { f.record("cancel-sign-in") }
func (f *fixture) CheckClientID(id string) (bool, error) {
	if f.conn.clientIDCheck != nil {
		return f.conn.clientIDCheck(id)
	}
	return true, nil
}
func (f *fixture) SignInWithClientID(id string) error {
	f.record("sign-in-with " + id)
	if f.conn.clientIDWait != nil {
		<-f.conn.clientIDWait
	}
	if !errors.Is(f.conn.clientIDErr, app.ErrClientID) {
		f.conn.clientID = id
	}
	return f.conn.clientIDErr
}
func (f *fixture) SignOut() error      { f.record("sign-out"); return nil }
func (f *fixture) RetryConnect() error { f.record("retry-connect"); return nil }

func (f *fixture) PendingWhatsNew() *whatsnew.Notes { return f.conn.notes }
func (f *fixture) GetWhatsNew() *whatsnew.Notes     { return fixtureNotes }
func (f *fixture) DismissWhatsNew() error           { f.record("dismiss-whats-new"); return nil }

func (f *fixture) GetTrackCredits(string) (*types.TrackCredits, error) {
	f.record("credits")
	switch {
	case f.conn.creditsFail:
		return nil, errors.New("spotify 503: credits unavailable")
	case f.conn.creditsNone:
		return nil, nil
	}
	return fixtureCredits, nil
}

// fixtureNotes is one release's announcement, authored as the real notes
// are: "emoji headline — detail", with the emoji and the dash both optional.
var fixtureNotes = &whatsnew.Notes{
	Version: "v0.5.0",
	Bullets: []string{
		"🎚️ Ten-band equalizer — presets for the usual rooms, and the gains stay where you leave them.",
		"📻 Radio from anything — start a station from a song, an album or an artist, and the queue keeps going.",
		"Lyrics scroll with the song.",
	},
	ChangelogURL: "https://aria.fm/changelog",
}

// fixtureCredits is Pale Moonlight's, with a contributor carrying subroles
// and a label line, so both narrow paths draw.
var fixtureCredits = &types.TrackCredits{
	TrackTitle: "Pale Moonlight",
	TrackURI:   "spotify:track:fx-1-Pale Moonlight",
	Roles: []types.CreditRole{
		{Title: "Performers", Artists: []types.CreditArtist{
			{Name: "Dayseeker", URI: "spotify:artist:ar-dayseeker"},
			{Name: "Rory Rodriguez"},
		}},
		{Title: "Writers", Artists: []types.CreditArtist{
			{Name: "Rory Rodriguez"},
			{Name: "Gino Sgambelluri"},
		}},
		{Title: "Producers", Artists: []types.CreditArtist{
			{Name: "Daniel Braunstein", Subroles: []string{"producer", "vocal producer"}},
		}},
	},
	SourceNames: []string{"Spinefarm Records", "2022"},
}
