package window

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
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
	att         *app.ReportAttachments
	view        string // "", "system", "log" or "playing": the attachment shown in full
	sending     bool
	receipt     *report.Receipt
	failure     string // the last failure, in a sentence for the listener
	failed      bool   // a send failed: the button offers Retry
	contact     bool   // "You can email me about this report"
	copiedUntil time.Time
	draftSet    bool // the draft file has been read for this opening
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

func (s *Shell) reportOverlay() {
	c := ui.Current()
	f := reportState(s)
	k := &s.k
	ui.Show(s.when(func() bool { return f.open }), func() {
		ui.Overlay(func() {
			s.opened(underToasts)
			// Modal: Tab goes round the dialog, the page behind is inert to
			// the pointer and assistive technology, and the focus goes back
			// where it was as it closes (aria.fm-qt5w).
			modal := ui.Box().Key("report-modal").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).Modal()
			s.modalKeys(modal)
			modal.Children(func() {
				// The scrim and the centered dialog, as Preferences draws them.
				scrim := ui.ButtonBase().Key("report-scrim").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).
					Label("Close the report").TabStop(false) // the pointer's; Escape is the keyboard's
				backdropBlur(scrim, 8, theme.WithAlpha(k.Scrim, 0.75), 0)
				scrim.OnClick(s.act(s.closeReport))
				scrim.OverlayShortcut(0, ui.KeyEscape, s.act(func() {
					if f.view != "" {
						f.view = ""
					} else {
						s.closeReport()
					}
				}))
				s.body(ui.Row()).Key("report-center").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Justify(style.Center), style.Align(style.Center)).PassThrough(true).Children(func() {
					keepsPresses(ui.Column().Key("report")).Label("Report a problem").Style(
						style.Width(bind(s, func() float32 { return min(560, s.winW*0.9) })),
						style.MaxHeight(func() float32 { return c.Size().Get().Height * 0.9 }),
						style.Radius(rounded), style.Background(s.color(func() style.Color { return k.Card })),
						style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border })),
						style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)}),
						style.Overflow(style.Clip)).Children(func() {
						// The form, until the report is filed; then its receipt.
						ui.DynamicOn(bind(s, func() bool { return f.receipt != nil }), func(sent bool) {
							if sent {
								s.reportSent(f)
								return
							}
							s.reportHeader()
							ui.ScrollView().Key("report-body").Style(style.Grow(1), style.MinHeight(0), style.Padding(16, 20, 16, 20)).Children(func() {
								ui.Column().Style(style.Gap(20)).Children(func() { s.reportFields(f) })
							})
							s.reportFooter(f)
						})
					})
				})
			})
		})
	})
}

func (s *Shell) reportHeader() {
	k := &s.k
	ui.Row().Key("report-head").Style(style.NoShrink(true), style.Padding(14, 20, 14, 20), style.Gap(12), style.Align(style.Start), style.BorderColor(s.color(func() style.Color { return k.Border })), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			textSM.on(ui.Text("Report a problem")).Style(style.FontWeight(500), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
			textXS.on(ui.Text("It goes to aria.fm's issue tracker and nowhere else. No account needed.")).
				Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })))
		})
		s.glyphPad("report-close", "x", "Close the report", 16, 4, s.tokenAlpha(&k.MutedForeground, 0.8)).OnClick(s.act(s.closeReport))
	})
}

func (s *Shell) reportFields(f *reportForm) {
	ui.Column().Key("category").Style(style.Gap(6)).Children(func() {
		s.dialogLabel("What is it about?")
		ui.Row().Style(style.Gap(4), style.Wrap(true)).Children(func() {
			for _, cat := range reportCategories {
				// The pills are sized for the dialog, not the window: at the
				// window's width they take tracking-widest and wrap one onto a
				// row of its own.
				on := s.when(func() bool { return f.draft.Category == cat.id })
				s.tabPill("cat-"+cat.id, cat.name, on, bind(s, func() float32 { return min(560, s.winW*0.9) })).Role(ui.RoleRadio).
					Checked(on).OnClick(s.act(func() {
					f.draft.Category = cat.id
				}))
			}
		})
	})
	// The inputs edit signals that stand for the draft's fields, which the
	// draft read in the background may still fill (fieldSignal).
	ui.Column().Key("what").Style(style.Gap(4)).Children(func() {
		s.dialogLabel("What happened?")
		s.dialogInput(textSM.on(ui.TextAreaBase(fieldSignal(s, &f.draft.What)).Lines(4, 8).
			Placeholder("What did you expect, and what did aria.fm do instead?").Key("what-in").
			Label("What happened?")))
	})
	ui.Column().Key("doing").Style(style.Gap(4)).Children(func() {
		s.dialogLabel("What were you doing?")
		s.dialogInput(textSM.on(ui.TextAreaBase(fieldSignal(s, &f.draft.Doing)).Lines(2, 4).
			Placeholder("Optional").Key("doing-in").
			Label("What were you doing?")))
	})
	s.reportAttachments(f)
	s.reportContact(f)
}

// reportAttachments is "Include with this report": each thing the report
// can carry, its switch, and a View that shows exactly what would go.
func (s *Shell) reportAttachments(f *reportForm) {
	ui.Column().Key("include").Style(style.Gap(10)).Children(func() {
		s.dialogLabel("Include with this report")
		// Until GatherReport answers, the rows stand in their places with
		// their usual words, so the form does not grow when it does
		// (aria.fm-gxdu.6): what they say follows the answer in place.
		att := func() *app.ReportAttachments {
			if f.att == nil {
				return &app.ReportAttachments{}
			}
			return f.att
		}
		loading := func() bool { return f.att == nil }
		sysValue := s.text(func() string {
			if loading() {
				return "Reading…"
			}
			sys := att().System
			return sys.Version + " · " + sys.OS + " " + sys.OSVersion + " · " + sys.Arch
		})
		sysText := s.text(func() string {
			if loading() {
				return ""
			}
			return reportSystemText(att().System)
		})
		s.reportAttachment(f, "system", "App version and system", sysValue, func() string { return "Always included." }, nil, sysText)
		// It names the songs played, so it says so, as "What was playing" does.
		logDesc := s.text(func() string {
			if a := att(); !loading() && (a.LogErr != nil || a.Log == "") {
				return "No log was found on this computer."
			}
			return "The last 200 KB of aria.log, songs played included. Your account, computer and addresses are taken out."
		})
		s.reportAttachment(f, "log", "Recent log", func() string { return "" }, logDesc, &f.draft.Log, s.text(func() string { return att().Log }))
		playDesc := s.text(func() string {
			if !loading() && att().Playing == "" {
				return "Nothing is playing."
			}
			return "The song and where it was playing from. It shows what you listen to, so it is off."
		})
		s.reportAttachment(f, "playing", "What was playing", func() string { return "" }, playDesc, &f.draft.Playing, s.text(func() string { return att().Playing }))
		s.reportScreenshot(f)
	})
}

// reportScreenshot is the screenshot's row: the window as it was when the
// form was asked for, previewed by View, sent only when switched on.
func (s *Shell) reportScreenshot(f *reportForm) {
	k := &s.k
	missing := s.when(func() bool { return f.shot == nil && !f.shotPending })
	// No capture, nothing to send: the switch stays off.
	ui.Watch(missing, func(gone, _ bool) {
		if gone {
			f.draft.Screenshot = false
		}
	})
	desc := s.text(func() string {
		if missing() {
			return "Couldn't capture the window."
		}
		return "aria.fm's window as it was when you opened this form. It can show what you were playing."
	})
	previewed := s.when(func() bool { return f.shotBmp != nil })
	ui.Column().Key("att-screenshot").Style(style.Gap(6)).Children(func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Start)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					textSM.on(ui.Text("Screenshot of this window")).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
					ui.Show(previewed, func() { s.reportViewButton(f, "screenshot") })
				})
				textXS.on(ui.Text(desc)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.7) })))
			})
			// With no capture in hand the switch shows off and does nothing.
			none := s.when(func() bool { return f.shot == nil })
			ui.Box().Style(ui.LiveOpacity(func() float32 { return dim(none(), 0.4) })).Children(func() {
				s.toggleSwitch("sw-screenshot", func() bool { return f.shot != nil && f.draft.Screenshot }, "Include the screenshot", func() {
					if f.shot != nil {
						f.draft.Screenshot = !f.draft.Screenshot
					}
				})
			})
		})
		ui.Show(s.when(func() bool { return f.view == "screenshot" && f.shotBmp != nil }), func() {
			ui.Image(f.shotBmp).Fit(ui.Contain).Style(style.Width(style.Fill), style.Height(220), style.Radius(roundSM), style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border }))).Label("The screenshot that would be sent")
		})
	})
}

// reportViewButton is an attachment's View / Hide.
func (s *Shell) reportViewButton(f *reportForm, id string) {
	k := &s.k
	b := ui.ButtonBase().Key("view-" + id).Label(s.text(func() string { return reportViewLabel(id, f.view == id) }))
	b.OnClick(s.act(func() {
		if f.view == id {
			f.view = ""
		} else {
			f.view = id
		}
	}))
	// The accent, underlined under the pointer.
	b.Style(style.TextColor(s.color(func() style.Color { return k.Primary })), style.Hover(style.Underline(true)))
	b.Children(func() {
		textXS.on(ui.Text(s.text(func() string {
			if f.view == id {
				return "Hide"
			}
			return "View"
		})))
	})
}

func reportSystemText(s report.System) string {
	return "version: " + s.Version + "\nos: " + s.OS + "\nos version: " + s.OSVersion + "\narch: " + s.Arch
}

// reportAttachment is one row of "Include with this report". on is nil for
// what always goes; content is what View shows, and with none there is
// nothing to switch on. value, desc and content are bindings, which follow
// the attachments as they arrive.
func (s *Shell) reportAttachment(f *reportForm, id, title string, value, desc func() string, on *bool, content func() string) {
	k := &s.k
	empty := s.when(func() bool { return content() == "" })
	ui.Column().Key("att-" + id).Style(style.Gap(6)).Children(func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Start)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
					textSM.on(ui.Text(title)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
					ui.Show(func() bool { return !empty() }, func() { s.reportViewButton(f, id) })
				})
				ui.Show(s.when(func() bool { return value() != "" }), func() {
					textXS.on(ui.Text(value)).Style(style.Font(fontMono)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.9) })))
				})
				textXS.on(ui.Text(desc)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.7) })))
			})
			if on != nil {
				label := map[string]string{"log": "Include the recent log", "playing": "Include what was playing"}[id]
				// Nothing to send: the switch shows off and does nothing.
				ui.Watch(empty, func(none, _ bool) {
					if none {
						*on = false
					}
				})
				ui.Box().Style(ui.LiveOpacity(func() float32 { return dim(empty(), 0.4) })).Children(func() {
					s.toggleSwitch("sw-"+id, func() bool { return !empty() && *on }, label, func() {
						if content() != "" {
							*on = !*on
						}
					})
				})
			}
		})
		ui.Show(s.when(func() bool { return f.view == id && content() != "" }), func() {
			ui.ScrollView().Key("shown-"+id).Style(style.MaxHeight(180), style.Padding(10), style.Radius(roundSM), style.Background(s.color(func() style.Color { return theme.WithAlpha(k.Secondary, 0.4) })), style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border }))).Children(func() {
				textXS.on(ui.Text(content)).Style(style.Font(fontMono)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.85) }))).Selectable()
			})
		})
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
func (s *Shell) reportContact(f *reportForm) {
	k := &s.k
	note := s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })
	ui.Column().Key("contact").Style(style.Gap(8)).Children(func() {
		s.dialogLabel("Can we contact you?")
		s.reportChoice("anon", "Send anonymously", func() bool { return !f.contact }, func() { f.contact = false })
		s.reportChoice("email", "You can email me about this report", func() bool { return f.contact }, func() { f.contact = true })
		ui.Show(s.when(func() bool { return f.contact }), func() {
			s.dialogInput(textSM.on(ui.TextInputBase(fieldSignal(s, &f.draft.Email)).
				Placeholder("you@example.com").Key("email-in").
				Label("Email address"))).AutoFocus()
			textXS.on(ui.Text("Your email is kept only with this report, in a private project only aria.fm's maintainer can read. It's erased when the report is closed, or after 90 days at the latest, and never used for anything else.")).
				Style(style.LineHeight(1.5), style.TextColor(note))
		}, func() {
			textXS.on(ui.Text("Anonymous means no email, no account and no computer name: only what you see above.")).
				Style(style.LineHeight(1.5), style.TextColor(note))
		})
		textXS.on(ui.Link("How reports are handled", prefsPrivacyURL)).Style(style.TextColor(s.color(func() style.Color { return k.Primary })))
	})
}

// reportChoice is one of the two contact choices: a radio dot and its words.
func (s *Shell) reportChoice(key, label string, on func() bool, pick func()) {
	k := &s.k
	chosen := s.when(on)
	b := ui.ButtonBase().Key("choice-"+key).Role(ui.RoleRadio).Checked(chosen).Label(label).
		Style(style.AlignSelf(style.Start), style.Gap(8), style.Direction(style.Horizontal), style.Align(style.Center))
	b.OnClick(s.act(pick))
	b.Style(s.inkHover(func() style.Color { return theme.WithAlpha(k.Foreground, 0.85) }, func() style.Color { return k.Foreground }))
	b.Children(func() {
		ring := ui.Box().Style(style.Width(16), style.Height(16), style.NoShrink(true), style.Radius(roundFull), style.BorderWidth(1),
			style.BorderColor(s.color(func() style.Color {
				if chosen() {
					return k.Primary
				}
				return theme.WithAlpha(k.MutedForeground, 0.6)
			})))
		ring.Style(style.Justify(style.Center), style.Align(style.Center)).Children(func() {
			ui.Show(chosen, func() {
				ui.Box().Style(style.Width(8), style.Height(8), style.Radius(roundFull), style.Background(s.color(func() style.Color { return k.Primary })))
			})
		})
		textSM.on(ui.Text(label))
	})
}

func (s *Shell) reportFooter(f *reportForm) {
	k := &s.k
	ui.Column().Key("report-foot").Style(style.NoShrink(true), style.Padding(12, 20, 12, 20), style.Gap(8), style.BorderColor(s.color(func() style.Color { return k.Border })), style.BorderWidth(1, 0, 0, 0)).Children(func() {
		ui.Show(s.when(func() bool { return f.failure != "" }), func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Start)).Children(func() {
				ui.Icon(icon("alert-triangle")).Style(style.FontSize(14), style.NoShrink(true), style.TextColor(s.color(func() style.Color { return k.Destructive })))
				textXS.on(ui.Text(s.text(func() string { return f.failure }))).Style(style.LineHeight(1.5), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
			})
		})
		ui.Row().Style(style.Gap(8), style.Justify(style.End), style.Align(style.Center)).Children(func() {
			cancel := ui.ButtonBase().Key("report-cancel").Style(style.Padding(6, 12, 6, 12)).Label("Cancel")
			cancel.Style(s.inkHover(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) }, func() style.Color { return k.Foreground }))
			cancel.OnClick(s.act(s.closeReport))
			cancel.Children(func() {
				textXS.on(ui.Text("Cancel"))
			})

			label := s.text(func() string {
				switch {
				case f.sending:
					return "Sending…"
				case f.failed:
					return "Retry"
				}
				return "Send"
			})
			off := s.when(func() bool { return f.sending || f.att == nil })
			send := ui.ButtonBase().Key("report-send").Style(style.Padding(6, 16, 6, 16), style.Radius(roundFull)).
				Label(label).Disabled(off).DimDisabled(false)
			send.Style(s.themed(func() style.Attr {
				return style.Of(style.Background(k.Primary), style.Hover(style.Background(theme.WithAlpha(k.Primary, 0.9))))
			}))
			send.OnClick(s.act(s.sendReport))
			send.Style(ui.LiveOpacity(func() float32 { return dim(off(), 0.4) })).Children(func() {
				textXS.on(ui.Text(label)).Style(style.TextColor(s.color(func() style.Color { return k.PrimaryFg })))
			})
		})
	})
}

// reportSent is the form's last state: the reference to quote, with Copy.
// It is made once the report is filed, from its receipt.
func (s *Shell) reportSent(f *reportForm) {
	k := &s.k
	c := ui.Current()
	receipt := f.receipt
	ui.Column().Key("report-sent").Style(style.Padding(24), style.Gap(16)).Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Icon(icon("check")).Style(style.FontSize(16), style.TextColor(s.color(func() style.Color { return k.Primary })))
			textSM.on(ui.Text("Report sent")).Style(style.FontWeight(500), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
		})
		textSM.on(ui.Text("Thanks. If you write about this report again, quote its reference.")).
			Style(style.LineHeight(1.5), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.9) })))
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			textXL.on(ui.Text(receipt.Reference)).Style(style.Font(fontMono)).Style(style.FontFeatures("tnum"), style.TextColor(s.color(func() style.Color { return k.Foreground }))).Selectable()
			b := ui.ButtonBase().Key("copy-ref").Style(style.Padding(4, 12, 4, 12), style.Radius(roundFull), style.BorderWidth(1)).Label("Copy reference")
			// The outline pill's hover, with a faint fill so the small pill
			// reads as answering (aria.fm-gxdu.5).
			b.Style(s.themed(func() style.Attr {
				return style.Of(style.TextColor(theme.WithAlpha(k.Foreground, 0.85)), style.BorderColor(k.Border),
					style.Hover(style.TextColor(k.Foreground), style.BorderColor(theme.WithAlpha(k.MutedForeground, 0.6)), style.Background(theme.WithAlpha(k.Foreground, 0.05))))
			}))
			b.OnClick(s.act(func() {
				s.copyFor(c, receipt.Reference, &f.copiedUntil)
			}))
			b.Children(func() {
				textXS.on(ui.Text(s.text(func() string {
					if f.copiedUntil.After(s.now) {
						return "Copied"
					}
					return "Copy"
				})))
			})
		})
		if f.contact && !receipt.EmailSaved {
			textXS.on(ui.Text("Your report was filed, but your email address could not be kept with it, so we can't reply.")).
				Style(style.LineHeight(1.5), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.9) })))
		}
		ui.Row().Style(style.Justify(style.End)).Children(func() {
			done := s.primaryButton("report-done", "Done", textXS, roundFull, func() bool { return false }).AutoFocus()
			done.OnClick(s.act(s.closeReport))
		})
	})
}
