package window

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/internal/report"
)

// openReportForm opens the form the way Preferences → About does.
func openReportForm(t *testing.T, w, h int) (*Shell, *ui.Tester, *fixture) {
	t.Helper()
	s, tt, _ := newTestShell(t, w, h, false)
	s.reportDraftPath = filepath.Join(t.TempDir(), report.DraftName)
	handled(s, tt, func() { s.openReport("") })
	settle(tt)
	return s, tt, s.b.(*fixture)
}

func typeInto(t *testing.T, tt *ui.Tester, label, text string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Type(text)
	settle(tt)
}

func TestAboutOpensTheReportForm(t *testing.T) {
	s, tt, _ := openPrefs(t, 1280, 800)
	handled(s, tt, func() { s.prefs().tab = "about" })
	settle(tt)
	tap(t, tt, "Report a problem")
	settle(tt)
	for _, want := range []string{"What happened?", "What were you doing?", "INCLUDE WITH THIS REPORT", "Send anonymously"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in the form: %q", want, tt.Texts())
		}
	}
	if s.preferencesOpen {
		t.Error("Preferences stayed open under the form")
	}
	shot(t, tt, "report-empty-1280")
}

func TestSendIsHeldUntilThereIsEnoughToRead(t *testing.T) {
	_, tt, f := openReportForm(t, 1280, 800)
	tap(t, tt, "Playback")
	typeInto(t, tt, "What happened?", "short")
	tap(t, tt, "Send")
	settle(tt)
	if len(f.reportsSent()) != 0 {
		t.Fatal("a 5-character report was sent")
	}
	if !tt.HasText("Describe what happened in at least 10 characters.") {
		t.Errorf("no word on why it did not send: %q", tt.Texts())
	}
}

func TestAReportIsSentAndItsReferenceShown(t *testing.T) {
	_, tt, f := openReportForm(t, 1280, 800)
	tap(t, tt, "Playback")
	typeInto(t, tt, "What happened?", "Songs skip after a second.")
	typeInto(t, tt, "What were you doing?", "Playing an album")
	shot(t, tt, "report-filled-1280")
	tap(t, tt, "Send")
	settleUntil(tt, func() bool { return tt.HasText("R-7KQ2M") })
	sent := f.reportsSent()
	if len(sent) != 1 {
		t.Fatalf("%d reports sent", len(sent))
	}
	r := sent[0]
	if r.Category != "playback" || r.What != "Songs skip after a second." || r.Doing != "Playing an album" {
		t.Errorf("sent %+v", r)
	}
	// Off by default: what reveals listening or the machine goes only when asked.
	if r.Log != "" || r.Playing != "" || r.Email != "" {
		t.Errorf("sent what was not asked for: log %q playing %q email %q", r.Log, r.Playing, r.Email)
	}
	if r.System.Version == "" {
		t.Error("no system with the report")
	}
	shot(t, tt, "report-sent-1280")
	clickOn(t, tt, "Copy reference") // tap would run the clock on
	saysCopied(t, tt)
	if got := tt.Clipboard(); got != "R-7KQ2M" {
		t.Errorf("clipboard %q", got)
	}
	tap(t, tt, "Done")
	settle(tt)
	if tt.HasText("What happened?") || tt.HasText("R-7KQ2M") {
		t.Error("the form is still up after Done")
	}
}

func TestTheLogAndWhatWasPlayingGoOnlyWhenSwitchedOn(t *testing.T) {
	_, tt, f := openReportForm(t, 1280, 800)
	tap(t, tt, "Something else")
	typeInto(t, tt, "What happened?", "The window went blank.")
	tap(t, tt, "View the recent log")
	settle(tt)
	if !tt.HasText(fixtureReportLog) {
		t.Errorf("View does not show the log that would go: %q", tt.Texts())
	}
	shot(t, tt, "report-view-log-1280")
	tap(t, tt, "Include the recent log")
	tap(t, tt, "Include what was playing")
	tap(t, tt, "Send")
	settleUntil(tt, func() bool { return len(f.reportsSent()) == 1 })
	r := f.reportsSent()[0]
	if r.Log != fixtureReportLog || r.Playing != fixtureReportPlaying {
		t.Errorf("log %q, playing %q", r.Log, r.Playing)
	}
}

func TestTheEmailGoesOnlyWhenTheListenerSaysSo(t *testing.T) {
	_, tt, f := openReportForm(t, 1280, 800)
	tap(t, tt, "Library")
	typeInto(t, tt, "What happened?", "Liked songs are missing.")
	if tt.HasText("Email address") {
		t.Fatal("the email field shows before it is asked for")
	}
	// The contact choice sits below the attachments; at 800 tall the
	// listener scrolls the form to reach it.
	tt.Scroll(ui.Point{X: 640, Y: 400}, 0, 600)
	settle(tt)
	tap(t, tt, "You can email me about this report")
	typeInto(t, tt, "Email address", "me@example.com")
	if !tt.HasText("Your email is kept only with this report") {
		t.Errorf("no word on how the address is kept: %q", tt.Texts())
	}
	shot(t, tt, "report-email-1280")
	tap(t, tt, "Send anonymously")
	tap(t, tt, "Send")
	settleUntil(tt, func() bool { return len(f.reportsSent()) == 1 })
	if e := f.reportsSent()[0].Email; e != "" {
		t.Errorf("anonymous report carried %q", e)
	}
}

func TestAFailedSendSaysWhyAndKeepsEverything(t *testing.T) {
	s, tt, f := openReportForm(t, 1280, 800)
	f.setReportErr(&report.Failure{Kind: report.FailRateLimited})
	tap(t, tt, "Looks wrong")
	typeInto(t, tt, "What happened?", "The lyrics card is half empty.")
	tap(t, tt, "Send")
	msg := (&report.Failure{Kind: report.FailRateLimited}).Message()
	settleUntil(tt, func() bool { return tt.HasText(msg) })
	// A text area's contents are its value, not a text node: read it there.
	if got := reportState(s).draft.What; got != "The lyrics card is half empty." || !tt.HasText("Retry") {
		t.Errorf("after a failure: typed %q, retry shown %v", got, tt.HasText("Retry"))
	}
	shot(t, tt, "report-failed-1280")
	f.setReportErr(nil)
	tap(t, tt, "Retry")
	settleUntil(tt, func() bool { return tt.HasText("R-7KQ2M") })
}

func TestADraftSurvivesClosingTheForm(t *testing.T) {
	s, tt, _ := openReportForm(t, 1280, 800)
	path := s.reportDraftPath
	tap(t, tt, "Sign-in")
	typeInto(t, tt, "What happened?", "Sign-in loops back to the start.")
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if tt.HasText("What happened?") {
		t.Fatal("Escape left the form up")
	}
	settleUntil(tt, func() bool { d, ok := report.LoadDraft(path); return ok && d.What != "" })

	s2, tt2, _ := newTestShell(t, 1280, 800, false)
	s2.reportDraftPath = path
	s2.openReport("")
	settleUntil(tt2, func() bool { return reportState(s2).draft.What == "Sign-in loops back to the start." })
	if got := reportState(s2).draft.Category; got != "signin" {
		t.Errorf("category %q came back, want signin", got)
	}
}

func TestASentReportLeavesNoDraft(t *testing.T) {
	s, tt, _ := openReportForm(t, 1280, 800)
	tap(t, tt, "Playback")
	typeInto(t, tt, "What happened?", "Songs skip after a second.")
	tap(t, tt, "Send")
	settleUntil(tt, func() bool { return tt.HasText("R-7KQ2M") })
	settleUntil(tt, func() bool { _, ok := report.LoadDraft(s.reportDraftPath); return !ok })
}

func TestTheHeldPlaybackToastOffersAReportAfterTheOutageCheck(t *testing.T) {
	old := openLink
	openLink = func(string) {}
	t.Cleanup(func() { openLink = old })
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.reportDraftPath = filepath.Join(t.TempDir(), report.DraftName)
	e := &emitter{update: func(fn func()) { testUpdates <- fn }, s: s}
	e.Emit(app.PlaybackHeld{})
	settle(tt)
	if tt.HasText("Report a problem") {
		t.Fatal("the report is offered before the outage check")
	}
	tap(t, tt, "Check for outages")
	if !tt.HasText("Spotify looks fine?") {
		t.Fatalf("no follow-up toast: %+v", s.toasts.items)
	}
	shot(t, tt, "report-toast-followup")
	tap(t, tt, "Report a problem")
	settle(tt)
	if !tt.HasText("What happened?") {
		t.Fatal("the form did not open")
	}
	if got := reportState(s).draft.Category; got != "playback" {
		t.Errorf("category %q, want playback prefilled", got)
	}
}

func TestTheFormFitsANarrowWindow(t *testing.T) {
	_, tt, _ := openReportForm(t, 420, 760)
	shot(t, tt, "report-empty-420")
	for _, want := range []string{"What happened?", "Send"} {
		if !tt.HasText(want) {
			t.Errorf("no %q at 420", want)
		}
	}
}

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 25))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestTheScreenshotIsTheWindowAsItWasAndGoesOnlyWhenSwitchedOn(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.reportDraftPath = filepath.Join(t.TempDir(), report.DraftName)
	shotPNG := tinyPNG(t)
	var formUpWhenTaken []bool
	s.captureWindow = func() ([]byte, error) {
		formUpWhenTaken = append(formUpWhenTaken, s.reportOpen())
		return shotPNG, nil
	}
	f := s.b.(*fixture)
	handled(s, tt, func() { s.openReport("") })
	settleUntil(tt, func() bool { return tt.HasText("Screenshot of this window") })
	if len(formUpWhenTaken) != 1 || formUpWhenTaken[0] {
		t.Fatalf("captures %v; want one, taken before the form was up", formUpWhenTaken)
	}
	tap(t, tt, "Looks wrong")
	typeInto(t, tt, "What happened?", "The lyrics card is half empty.")
	tap(t, tt, "View the screenshot")
	settle(tt)
	shot(t, tt, "report-view-screenshot-1280")
	tap(t, tt, "Send")
	settleUntil(tt, func() bool { return len(f.reportsSent()) == 1 })
	if got := f.reportsSent()[0].Screenshot; got != nil {
		t.Errorf("a screenshot went with the switch off (%d bytes)", len(got))
	}

	handled(s, tt, func() { s.openReport("") })
	settleUntil(tt, func() bool { return tt.HasText("Screenshot of this window") })
	tap(t, tt, "Looks wrong")
	typeInto(t, tt, "What happened?", "The lyrics card is half empty.")
	tap(t, tt, "Include the screenshot")
	tap(t, tt, "Send")
	settleUntil(tt, func() bool { return len(f.reportsSent()) == 2 })
	if got := f.reportsSent()[1].Screenshot; !bytes.Equal(got, shotPNG) {
		t.Errorf("sent %d bytes, want the window's %d", len(got), len(shotPNG))
	}
}

func TestAFailedCaptureSaysSoAndCannotBeSent(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.reportDraftPath = filepath.Join(t.TempDir(), report.DraftName)
	s.captureWindow = func() ([]byte, error) { return nil, errors.New("window closed") }
	handled(s, tt, func() { s.openReport("") })
	settleUntil(tt, func() bool { return tt.HasText("Couldn't capture the window.") })
	if tt.HasText("View the screenshot") {
		t.Error("View offered with no screenshot")
	}
}

// The receipt's Done and Copy answer the pointer like every other button
// in the app: the brand pill fades, the outline pill lights its edge.
func TestTheReceiptButtonsAnswerHover(t *testing.T) {
	_, tt, _ := openReportForm(t, 1280, 800)
	tap(t, tt, "Playback")
	typeInto(t, tt, "What happened?", "Songs skip after a second.")
	tap(t, tt, "Send")
	settleUntil(tt, func() bool { return tt.HasText("R-7KQ2M") })
	for _, label := range []string{"Done", "Copy reference"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q on the receipt: %q", label, tt.Texts())
		}
		// The button's own box (its accessible label), inside its
		// padding and clear of the text.
		x, y := int(r.X)+5, int(r.Y+r.H/2)
		tt.MoveTo(ui.Point{X: 20, Y: 20})
		settle(tt)
		rest := tt.Image().RGBAAt(x, y)
		tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		settle(tt)
		shot(t, tt, "report-sent-hover-"+label)
		hover := tt.Image().RGBAAt(x, y)
		d := absDiff(rest.R, hover.R) + absDiff(rest.G, hover.G) + absDiff(rest.B, hover.B)
		t.Logf("%s at rest %v, hovered %v", label, rest, hover)
		if d < 9 {
			t.Errorf("%s looks the same hovered (%v) as at rest (%v)", label, hover, rest)
		}
	}
}

// From Preferences, the form takes Preferences' place with no frame drawn
// between them: the first build showed the bare window, unblurred, for
// three frames while the capture ran (aria.fm-gxdu.6, from a recording).
// The updates are drained as MyGo's main loop drains them, every one
// posted (those posted while draining too) before the next frame.
func TestTheFormTakesPreferencesPlaceWithNoBareFrame(t *testing.T) {
	s, tt, _ := openPrefs(t, 1280, 800)
	s.reportDraftPath = filepath.Join(t.TempDir(), report.DraftName)
	handled(s, tt, func() { s.prefs().tab = "about" })
	settle(tt)
	// What the shell hands to update is posted to its window, as
	// Window.Update posts it to the main loop, so the frame's drain
	// (Tester.Frame) runs every one, those posted while draining too,
	// before it lays out: testUpdates, drained by the test between
	// frames, would leave an update posted by an update to the next one
	// (aria.fm-gt8g).
	s.update = func(fn func()) {
		s.post(func() {
			fn()
			s.touch()
		})
	}
	type seen struct{ prefs, form bool }
	var atCapture []seen
	s.captureWindow = func() ([]byte, error) {
		atCapture = append(atCapture, seen{s.preferencesOpen, s.reportOpen()})
		// A real capture renders the window and encodes it: tens of
		// milliseconds, several frames at 60 Hz.
		time.Sleep(50 * time.Millisecond)
		return tinyPNG(t), nil
	}
	if err := tt.Click("Report a problem"); err != nil {
		t.Fatal(err)
	}
	for frame := 0; frame < 6; frame++ {
		for drained := false; !drained; {
			select {
			case fn := <-testUpdates:
				landUpdate(fn)
			default:
				drained = true
			}
		}
		tt.Frame()
		if !s.preferencesOpen && !s.reportOpen() {
			t.Fatalf("frame %d after the click drew the window with neither Preferences nor the form over it", frame)
		}
		if !tt.HasText("Preferences") && !tt.HasText("Report a problem") {
			t.Fatalf("frame %d shows no overlay: %q", frame, tt.Texts())
		}
	}
	if len(atCapture) != 1 || atCapture[0].prefs || atCapture[0].form {
		t.Fatalf("captures %+v; want one, of the window with nothing over it", atCapture)
	}
	settle(tt)
}

// The form opens at the height it keeps: the first build opened it short,
// "Gathering…", and it grew a third taller in one frame when the
// attachments came (aria.fm-gxdu.6, from a recording).
func TestTheFormDoesNotGrowWhenTheAttachmentsArrive(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.reportDraftPath = filepath.Join(t.TempDir(), report.DraftName)
	s.post(s.act(func() { s.showReport("", tinyPNG(t), nil, nil) }))
	tt.Frame() // GatherReport has not answered
	if reportState(s).att != nil {
		t.Fatal("the attachments were there before the first frame; nothing measured")
	}
	place := func() (top, cancel float32) {
		h, ok := tt.Find("Report a problem")
		c, ok2 := tt.Find("Cancel")
		if !ok || !ok2 {
			t.Fatalf("no title or Cancel: %q", tt.Texts())
		}
		return h.Y, c.Y
	}
	top0, cancel0 := place()
	shot(t, tt, "report-gathering-1280")
	settle(tt)
	if reportState(s).att == nil {
		t.Fatal("the attachments never came")
	}
	top1, cancel1 := place()
	t.Logf("title %v→%v, Cancel %v→%v", top0, top1, cancel0, cancel1)
	if d := cancel1 - top1 - (cancel0 - top0); d > 1 || d < -1 {
		t.Errorf("the form changed height by %v when the attachments arrived", d)
	}
}
