package window

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/internal/report"
	"aria.fm/internal/theme"
)

func init() { registerOverlay("report", (*Shell).reportOverlay) }

// The bug report form (aria.fm-gxdu.5, docs/bug-reports.md "What the
// listener sees"). It has no TSX source: it is a new surface, built from the
// parts the playlist dialogs and Preferences already use (dialogInput,
// dialogLabel, toggleSwitch, the Library's tabPill), and PARITY.md says so.
//
// What it can attach is gathered when it opens and shown scrubbed, so what
// the listener approves is exactly what is sent. The log and what was
// playing are off until switched on; the address goes only with "You can
// email me". What was typed is kept in a draft file across closing the form
// and restarting the app, and dropped once the report is filed.

// reportCategories are the service's, in the order the form offers them,
// with the names the form shows.
var reportCategories = []struct{ id, name string }{
	{"playback", "Playback"},
	{"library", "Library"},
	{"signin", "Sign-in"},
	{"looks", "Looks wrong"},
	{"other", "Something else"},
}

type reportForm struct {
	open  bool
	draft report.Draft
	// att is what the report can carry, once GatherReport has answered.
	att      *app.ReportAttachments
	view     string // "", "system", "log" or "playing": the attachment shown in full
	sending  bool
	receipt  *report.Receipt
	failure  string // the last failure, in a sentence for the listener
	failed   bool   // a send failed: the button offers Retry
	contact  bool   // "You can email me about this report"
	copied   bool
	draftSet bool // the draft file has been read for this opening
	// shot is the window as it was when the form was asked for, fitted to
	// the service's limit, and shotBmp its preview; shotErr says why there
	// is none (aria.fm-gxdu.6).
	shot    []byte
	shotBmp *ui.Bitmap
	shotErr error
	// shotPending: the window is captured and being fitted; the row keeps
	// its place and its words meanwhile.
	shotPending bool
}

func reportState(s *Shell) *reportForm {
	return featureState(s, "report", func() *reportForm { return &reportForm{} })
}

func (s *Shell) reportOpen() bool { return reportState(s).open }

// openReport opens the form; a category, when given, is chosen for the
// listener (the held-playback toast's Playback).
//
// The window is captured first, so the screenshot is what the listener was
// looking at and not the form. It must never be shown bare on the way
// (aria.fm-gxdu.6): the recording of the first build had Preferences and
// its blur vanish for three frames while the capture ran. So Preferences
// stays up until one turn of the main loop, which drains the updates
// posted during it before any frame is drawn, closes it, captures (MyGo
// builds the frame the capture reads without drawing it) and opens the
// form. The next frame drawn has the form where Preferences was. Fitting
// and decoding the capture run in the background after.
func (s *Shell) openReport(category string) {
	capture := s.captureWindow
	if capture == nil {
		s.preferencesOpen = false
		s.showReport(category, nil, nil, errors.New("no window to capture"))
		return
	}
	s.update(func() {
		s.preferencesOpen = false
		s.update(func() {
			start := time.Now()
			raw, err := capture()
			// On the main thread: how long the form waited for it.
			uiLog.Info("report screenshot", "took", time.Since(start).Round(time.Millisecond))
			s.showReport(category, nil, nil, nil)
			f := reportState(s)
			if err != nil {
				logQuiet("report screenshot", err)
				f.shotErr = err
				return
			}
			f.shotPending = true
			background(func() {
				var img image.Image
				fitted, err := report.FitScreenshot(raw, report.LimitScreenshot)
				if err == nil {
					img, err = png.Decode(bytes.NewReader(fitted))
				}
				if err != nil {
					logQuiet("report screenshot", err)
					fitted, img = nil, nil
				}
				s.update(func() {
					if !f.open {
						return
					}
					f.shotPending, f.shot, f.shotErr = false, fitted, err
					if img != nil {
						f.shotBmp = ui.NewBitmap(img)
					}
				})
			})
		})
	})
}

func (s *Shell) showReport(category string, shot []byte, img image.Image, shotErr error) {
	f := reportState(s)
	*f = reportForm{open: true, shot: shot, shotErr: shotErr}
	if img != nil {
		f.shotBmp = ui.NewBitmap(img)
	}
	f.draft.Category = category
	logPath, draftPath := s.reportLogPath, s.reportDraftPath
	background(func() {
		att := s.b.GatherReport(logPath)
		d, ok := report.Draft{}, false
		if draftPath != "" {
			d, ok = report.LoadDraft(draftPath)
		}
		s.update(func() {
			if !f.open {
				return
			}
			f.att = &att
			if ok && !f.draftSet {
				if category != "" {
					d.Category = category
				}
				f.draft = mergeDraft(f.draft, d)
				f.contact = d.Email != ""
			}
			f.draftSet = true
		})
	})
}

// mergeDraft keeps what was typed while the draft was being read, and takes
// the rest from the file.
func mergeDraft(now, saved report.Draft) report.Draft {
	if now.What == "" {
		now.What = saved.What
	}
	if now.Doing == "" {
		now.Doing = saved.Doing
	}
	if now.Email == "" {
		now.Email = saved.Email
	}
	if now.Category == "" {
		now.Category = saved.Category
	}
	now.Log = now.Log || saved.Log
	now.Screenshot = now.Screenshot || saved.Screenshot
	now.Playing = now.Playing || saved.Playing
	return now
}

// closeReport closes the form, keeping what was typed unless the report
// was filed.
func (s *Shell) closeReport() {
	f := reportState(s)
	if !f.open {
		return
	}
	f.open = false
	path, d, filed := s.reportDraftPath, f.draft, f.receipt != nil
	if !f.contact {
		d.Email = ""
	}
	if path == "" {
		return
	}
	background(func() {
		var err error
		if filed || d.Empty() {
			err = report.ClearDraft(path)
		} else {
			err = report.SaveDraft(path, d)
		}
		if err != nil {
			logQuiet("report draft", err)
		}
	})
}

func (s *Shell) sendReport() {
	f := reportState(s)
	if f.sending || f.att == nil {
		return
	}
	r := report.Report{
		Category: f.draft.Category,
		What:     strings.TrimSpace(f.draft.What),
		Doing:    strings.TrimSpace(f.draft.Doing),
		System:   f.att.System,
	}
	if f.contact {
		r.Email = strings.TrimSpace(f.draft.Email)
	}
	if f.draft.Log {
		r.Log = f.att.Log
	}
	if f.draft.Playing {
		r.Playing = f.att.Playing
	}
	if f.draft.Screenshot && f.shot != nil {
		r.Screenshot = f.shot
	}
	// The checks the service makes, made here first, so a short description
	// says so at once rather than after the proof of work.
	if msg := reportProblem(r, f.contact); msg != "" {
		f.failure, f.failed = msg, false
		return
	}
	f.sending, f.failure = true, ""
	path := s.reportDraftPath
	background(func() {
		rec, err := s.b.SendReport(context.Background(), r)
		if err == nil && path != "" {
			if cerr := report.ClearDraft(path); cerr != nil {
				logQuiet("report draft", cerr)
			}
		}
		s.update(func() {
			f.sending = false
			if err != nil {
				f.failure, f.failed = reportFailureWords(err), true
				return
			}
			f.receipt, f.failed = &rec, false
		})
	})
}

// reportProblem is what stops a report before it is sent, in the words the
// service's own failure would use.
func reportProblem(r report.Report, contact bool) string {
	field := ""
	switch {
	case r.Category == "":
		field = "category"
	case len([]rune(r.What)) < report.LimitWhatMin:
		field = "what"
	case contact && r.Email == "":
		field = "email"
	}
	if field == "" {
		return ""
	}
	return (&report.Failure{Kind: report.FailInvalid, Field: field}).Message()
}

func reportFailureWords(err error) string {
	var f *report.Failure
	if errors.As(err, &f) {
		return f.Message()
	}
	return (&report.Failure{Kind: report.FailServer}).Message()
}

func (s *Shell) reportOverlay(c *ui.Context, w float32) {
	f := reportState(s)
	if !f.open {
		return
	}
	k := &s.k
	_, h := c.Size()
	ui.Overlay(c, func() {
		// The scrim and the centered dialog, as Preferences draws them.
		scrim := ui.ButtonBase(c.Key("report-scrim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Label("Close the report")
		backdropBlur(scrim, 8, theme.WithAlpha(k.Scrim, 0.75), 0)
		if scrim.Clicked() {
			s.closeReport()
		}
		if scrim.OverlayShortcut(0, ui.KeyEscape) {
			if f.view != "" {
				f.view = ""
			} else {
				s.closeReport()
			}
		}
		s.body(ui.Row(c)).Key("report-center").Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Justify(ui.Center).AlignItems(ui.Center).PassThrough().Children(func() {
			ui.Column(c).Key("report").Label("Report a problem").Width(min(560, w*0.9)).MaxHeight(h*0.9).
				Radius(rounded).Background(k.Card).BorderWidth(1).BorderColor(k.Border).
				Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, 0.25)).Clip().Children(func() {
				if f.receipt != nil {
					s.reportSent(c, f)
					return
				}
				s.reportHeader(c)
				ui.Scroll(c).Key("report-body").Grow(1).MinHeight(0).PaddingX(20).PaddingY(16).Children(func() {
					ui.Column(c).Gap(20).Children(func() { s.reportFields(c, f, w) })
				})
				s.reportFooter(c, f)
			})
		})
	})
}

func (s *Shell) reportHeader(c *ui.Context) {
	k := &s.k
	ui.Row(c).Key("report-head").Shrink(0).PaddingX(20).PaddingY(14).Gap(12).AlignItems(ui.Start).
		BorderWidth(0, 0, 1, 0).BorderColor(k.Border).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			textSM.on(ui.Text(c, "Report a problem")).FontWeight(500).TextColor(theme.WithAlpha(k.Foreground, 0.9))
			textXS.on(ui.Text(c, "It goes to aria.fm's issue tracker and nowhere else. No account needed.")).
				TextColor(theme.WithAlpha(k.MutedForeground, 0.8))
		})
		if s.glyphPad(c, "report-close", "x", "Close the report", 16, 4, theme.WithAlpha(k.MutedForeground, 0.8)).Clicked() {
			s.closeReport()
		}
	})
}

func (s *Shell) reportFields(c *ui.Context, f *reportForm, w float32) {
	ui.Column(c).Key("category").Gap(6).Children(func() {
		s.dialogLabel(c, "What is it about?")
		ui.Row(c).Gap(4).Wrap().Children(func() {
			for _, cat := range reportCategories {
				// The pills are sized for the dialog, not the window: at the
				// window's width they take tracking-widest and wrap one onto a
				// row of its own.
				if s.tabPill(c, "cat-"+cat.id, cat.name, f.draft.Category == cat.id, min(560, w*0.9)).Role(ui.RoleRadio).
					Checked(f.draft.Category == cat.id).Clicked() {
					f.draft.Category = cat.id
				}
			}
		})
	})
	ui.Column(c).Key("what").Gap(4).Children(func() {
		s.dialogLabel(c, "What happened?")
		s.dialogInput(textSM.on(ui.TextAreaBase(c.Key("what-in"), &f.draft.What).Lines(4, 8).
			Label("What happened?").Placeholder("What did you expect, and what did aria.fm do instead?")))
	})
	ui.Column(c).Key("doing").Gap(4).Children(func() {
		s.dialogLabel(c, "What were you doing?")
		s.dialogInput(textSM.on(ui.TextAreaBase(c.Key("doing-in"), &f.draft.Doing).Lines(2, 4).
			Label("What were you doing?").Placeholder("Optional")))
	})
	s.reportAttachments(c, f)
	s.reportContact(c, f)
}

// reportAttachments is "Include with this report": each thing the report
// can carry, its switch, and a View that shows exactly what would go.
func (s *Shell) reportAttachments(c *ui.Context, f *reportForm) {
	ui.Column(c).Key("include").Gap(10).Children(func() {
		s.dialogLabel(c, "Include with this report")
		// Until GatherReport answers, the rows stand in their places with
		// their usual words, so the form does not grow when it does
		// (aria.fm-gxdu.6).
		att, loading := f.att, f.att == nil
		if loading {
			att = &app.ReportAttachments{}
		}
		sys := att.System
		sysText, sysValue := reportSystemText(sys), sys.Version+" · "+sys.OS+" "+sys.OSVersion+" · "+sys.Arch
		if loading {
			sysText, sysValue = "", "Reading…"
		}
		s.reportAttachment(c, f, "system", "App version and system", sysValue, "Always included.", nil, sysText)
		// It names the songs played, so it says so, as "What was playing" does.
		logDesc := "The last 200 KB of aria.log, songs played included. Your account, computer and addresses are taken out."
		if !loading && (att.LogErr != nil || att.Log == "") {
			logDesc = "No log was found on this computer."
		}
		s.reportAttachment(c, f, "log", "Recent log", "", logDesc, &f.draft.Log, att.Log)
		playDesc := "The song and where it was playing from. It shows what you listen to, so it is off."
		if !loading && att.Playing == "" {
			playDesc = "Nothing is playing."
		}
		s.reportAttachment(c, f, "playing", "What was playing", "", playDesc, &f.draft.Playing, att.Playing)
		s.reportScreenshot(c, f)
	})
}

// reportScreenshot is the screenshot's row: the window as it was when the
// form was asked for, previewed by View, sent only when switched on.
func (s *Shell) reportScreenshot(c *ui.Context, f *reportForm) {
	k := &s.k
	desc := "aria.fm's window as it was when you opened this form. It can show what you were playing."
	if f.shot == nil && !f.shotPending {
		desc = "Couldn't capture the window."
		f.draft.Screenshot = false
	}
	ui.Column(c).Key("att-screenshot").Gap(6).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					textSM.on(ui.Text(c, "Screenshot of this window")).TextColor(theme.WithAlpha(k.Foreground, 0.9))
					if f.shotBmp != nil {
						s.reportViewButton(c, f, "screenshot")
					}
				})
				textXS.on(ui.Text(c, desc)).TextColor(theme.WithAlpha(k.MutedForeground, 0.7))
			})
			if f.shot == nil {
				ui.Box(c).Opacity(0.4).Children(func() { _ = s.toggleSwitch(c, "sw-screenshot", false, "Include the screenshot") })
			} else if s.toggleSwitch(c, "sw-screenshot", f.draft.Screenshot, "Include the screenshot") {
				f.draft.Screenshot = !f.draft.Screenshot
			}
		})
		if f.view == "screenshot" && f.shotBmp != nil {
			ui.Image(c, f.shotBmp).Height(220).Fit(ui.Contain).Radius(roundSM).
				BorderWidth(1).BorderColor(k.Border).Label("The screenshot that would be sent")
		}
	})
}

// reportViewButton is an attachment's View / Hide.
func (s *Shell) reportViewButton(c *ui.Context, f *reportForm, id string) {
	k := &s.k
	label := "View"
	if f.view == id {
		label = "Hide"
	}
	b := ui.ButtonBase(c.Key("view-" + id)).Label(reportViewLabel(id, f.view == id))
	if b.Clicked() {
		if f.view == id {
			f.view = ""
		} else {
			f.view = id
		}
	}
	b.Children(func() {
		l := textXS.on(ui.Text(c, label)).TextColor(k.Primary)
		if b.Hovered() {
			l.Underline()
		}
	})
}

func reportSystemText(s report.System) string {
	return "version: " + s.Version + "\nos: " + s.OS + "\nos version: " + s.OSVersion + "\narch: " + s.Arch
}

// reportAttachment is one row of "Include with this report". on is nil for
// what always goes; content is what View shows, and with none there is
// nothing to switch on.
func (s *Shell) reportAttachment(c *ui.Context, f *reportForm, id, title, value, desc string, on *bool, content string) {
	k := &s.k
	ui.Column(c).Key("att-" + id).Gap(6).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					textSM.on(ui.Text(c, title)).TextColor(theme.WithAlpha(k.Foreground, 0.9))
					if content != "" {
						s.reportViewButton(c, f, id)
					}
				})
				if value != "" {
					textXS.on(ui.Text(c, value).Font(fontMono)).TextColor(theme.WithAlpha(k.MutedForeground, 0.9))
				}
				textXS.on(ui.Text(c, desc)).TextColor(theme.WithAlpha(k.MutedForeground, 0.7))
			})
			if on != nil {
				label := map[string]string{"log": "Include the recent log", "playing": "Include what was playing"}[id]
				if content == "" {
					*on = false
					// Nothing to send: the switch shows off and does nothing.
					ui.Box(c).Opacity(0.4).Children(func() { _ = s.toggleSwitch(c, "sw-"+id, false, label) })
				} else if s.toggleSwitch(c, "sw-"+id, *on, label) {
					*on = !*on
				}
			}
		})
		if f.view == id && content != "" {
			ui.Scroll(c).Key("shown-" + id).MaxHeight(180).Padding(10).Radius(roundSM).
				Background(theme.WithAlpha(k.Secondary, 0.4)).BorderWidth(1).BorderColor(k.Border).Children(func() {
				textXS.on(ui.Text(c, content).Font(fontMono)).TextColor(theme.WithAlpha(k.Foreground, 0.85)).Selectable()
			})
		}
	})
}

func reportViewLabel(id string, open bool) string {
	what := map[string]string{"system": "the app version and system", "log": "the recent log", "playing": "what was playing", "screenshot": "the screenshot"}[id]
	if open {
		return "Hide " + what
	}
	return "View " + what
}

// reportContact is "Can we contact you?": anonymous by default, and an
// address only when the listener says so, with how it is kept beside it.
func (s *Shell) reportContact(c *ui.Context, f *reportForm) {
	k := &s.k
	ui.Column(c).Key("contact").Gap(8).Children(func() {
		s.dialogLabel(c, "Can we contact you?")
		s.reportChoice(c, "anon", "Send anonymously", !f.contact, func() { f.contact = false })
		s.reportChoice(c, "email", "You can email me about this report", f.contact, func() { f.contact = true })
		if f.contact {
			s.dialogInput(textSM.on(ui.TextInputBase(c.Key("email-in"), &f.draft.Email).
				Label("Email address").Placeholder("you@example.com"))).AutoFocus()
			textXS.on(ui.Text(c, "Your email is kept only with this report, in a private project only aria.fm's maintainer can read. It's erased when the report is closed, or after 90 days at the latest, and never used for anything else.")).
				LineHeight(1.5).TextColor(theme.WithAlpha(k.MutedForeground, 0.8))
		} else {
			textXS.on(ui.Text(c, "Anonymous means no email, no account and no computer name: only what you see above.")).
				LineHeight(1.5).TextColor(theme.WithAlpha(k.MutedForeground, 0.8))
		}
		textXS.on(ui.Link(c, "How reports are handled", prefsPrivacyURL)).TextColor(k.Primary)
	})
}

// reportChoice is one of the two contact choices: a radio dot and its words.
func (s *Shell) reportChoice(c *ui.Context, key, label string, on bool, pick func()) {
	k := &s.k
	b := ui.ButtonBase(c.Key("choice-" + key)).Role(ui.RoleRadio).Checked(on).Label(label).
		AlignSelf(ui.Start).Gap(8)
	if b.Clicked() {
		pick()
	}
	ink := theme.WithAlpha(k.Foreground, 0.85)
	if b.Hovered() {
		ink = k.Foreground
	}
	b.Row().AlignItems(ui.Center).Children(func() {
		ring := ui.Box(c).Size(16, 16).Shrink(0).Radius(roundFull).BorderWidth(1)
		if on {
			ring.BorderColor(k.Primary)
		} else {
			ring.BorderColor(theme.WithAlpha(k.MutedForeground, 0.6))
		}
		ring.Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			if on {
				ui.Box(c).Size(8, 8).Radius(roundFull).Background(k.Primary)
			}
		})
		textSM.on(ui.Text(c, label)).TextColor(ink)
	})
}

func (s *Shell) reportFooter(c *ui.Context, f *reportForm) {
	k := &s.k
	ui.Column(c).Key("report-foot").Shrink(0).PaddingX(20).PaddingY(12).Gap(8).
		BorderWidth(1, 0, 0, 0).BorderColor(k.Border).Children(func() {
		if f.failure != "" {
			ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
				ui.Icon(c, icon("alert-triangle")).FontSize(14).Shrink(0).TextColor(k.Destructive)
				textXS.on(ui.Text(c, f.failure)).LineHeight(1.5).TextColor(theme.WithAlpha(k.Foreground, 0.9))
			})
		}
		ui.Row(c).Gap(8).Justify(ui.End).AlignItems(ui.Center).Children(func() {
			cancel := ui.ButtonBase(c.Key("report-cancel")).PaddingX(12).PaddingY(6).Label("Cancel")
			ink := theme.WithAlpha(k.MutedForeground, 0.8)
			if cancel.Hovered() {
				ink = k.Foreground
			}
			if cancel.Clicked() {
				s.closeReport()
			}
			cancel.Children(func() { textXS.on(ui.Text(c, "Cancel")).TextColor(ink) })

			label := "Send"
			switch {
			case f.sending:
				label = "Sending…"
			case f.failed:
				label = "Retry"
			}
			send := ui.ButtonBase(c.Key("report-send")).PaddingX(16).PaddingY(6).Radius(roundFull).
				Label(label).Disabled(f.sending || f.att == nil)
			bg := k.Primary
			if send.Hovered() {
				bg = theme.WithAlpha(k.Primary, 0.9)
			}
			if send.Clicked() {
				s.sendReport()
			}
			send.Background(bg).Opacity(dim(f.sending || f.att == nil, 0.4)).Children(func() {
				textXS.on(ui.Text(c, label)).TextColor(k.PrimaryFg)
			})
		})
	})
}

// reportSent is the form's last state: the reference to quote, with Copy.
func (s *Shell) reportSent(c *ui.Context, f *reportForm) {
	k := &s.k
	ui.Column(c).Key("report-sent").Padding(24).Gap(16).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon("check")).FontSize(16).TextColor(k.Primary)
			textSM.on(ui.Text(c, "Report sent")).FontWeight(500).TextColor(theme.WithAlpha(k.Foreground, 0.9))
		})
		textSM.on(ui.Text(c, "Thanks. If you write about this report again, quote its reference.")).
			LineHeight(1.5).TextColor(theme.WithAlpha(k.MutedForeground, 0.9))
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			textXL.on(ui.Text(c, f.receipt.Reference).Font(fontMono)).FontFeatures("tnum").TextColor(k.Foreground).Selectable()
			label := "Copy"
			if f.copied {
				label = "Copied"
			}
			b := ui.ButtonBase(c.Key("copy-ref")).PaddingX(12).PaddingY(4).Radius(roundFull).
				BorderWidth(1).Label("Copy reference")
			// The outline pill's hover, with a faint fill so the small pill
			// reads as answering (aria.fm-gxdu.5).
			ink, edge, fill := theme.WithAlpha(k.Foreground, 0.85), k.Border, ui.Color{}
			if b.Hovered() {
				ink, edge, fill = k.Foreground, theme.WithAlpha(k.MutedForeground, 0.6), theme.WithAlpha(k.Foreground, 0.05)
			}
			if b.Clicked() {
				s.pendingClipboard, f.copied = f.receipt.Reference, true
			}
			b.BorderColor(edge).Background(fill).Children(func() { textXS.on(ui.Text(c, label)).TextColor(ink) })
		})
		if f.contact && !f.receipt.EmailSaved {
			textXS.on(ui.Text(c, "Your report was filed, but your email address could not be kept with it, so we can't reply.")).
				LineHeight(1.5).TextColor(theme.WithAlpha(k.MutedForeground, 0.9))
		}
		ui.Row(c).Justify(ui.End).Children(func() {
			done := s.primaryButton(c, "report-done", "Done", textXS, roundFull, false).AutoFocus()
			if done.Clicked() {
				s.closeReport()
			}
		})
	})
}
