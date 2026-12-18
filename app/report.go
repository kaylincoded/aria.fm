package app

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"aria.fm/internal/report"
)

// The in-app bug report's sending side (aria.fm-gxdu.4, design in
// docs/bug-reports.md). The window gathers the attachments when the form
// opens, shows the listener exactly what would go, and calls SendReport off
// its thread.

// reportBase is the report service; tests point it at a fake.
var reportBase = report.DefaultBase

// reportSendTimeout bounds a whole send: the challenge, the work and the
// report. The work is about a million hashes, well under a second.
const reportSendTimeout = 60 * time.Second

// ReportAttachments is what a report can carry beyond what the listener
// types, already scrubbed. The form shows each before it is sent.
type ReportAttachments struct {
	System  report.System
	Log     string
	LogErr  error // why there is no log, for the form to say
	Playing string
}

// GatherReport collects the attachments, with the log read from logPath.
// It reads the log file, so it runs off the window's thread.
func (a *App) GatherReport(logPath string) ReportAttachments {
	sc := a.reportScrubber()
	att := ReportAttachments{System: report.ThisSystem(Version())}
	if log, err := report.Tail(logPath, report.LimitLog); err != nil {
		att.LogErr = err
	} else {
		att.Log = sc.Scrub(log)
	}
	att.Playing = sc.Scrub(a.reportPlaying())
	return att
}

func (a *App) reportScrubber() report.Scrubber {
	a.mu.RLock()
	uid := a.spotifyUserID
	a.mu.RUnlock()
	host, _ := os.Hostname()
	home, _ := os.UserHomeDir()
	return report.Scrubber{UserID: uid, Hostname: host, DeviceName: connectDeviceName(), Home: home}
}

// reportPlaying describes what was playing for a report: the song, where it
// was, and where it played from, without the playlist's id (it leads to its
// owner) or the device's name (it carries the hostname).
func (a *App) reportPlaying() string {
	a.mu.RLock()
	ps, own := a.lastState, a.ariaDeviceID
	a.mu.RUnlock()
	if ps == nil || ps.Item == nil {
		return ""
	}
	t := ps.Item
	var artists []string
	for _, ar := range t.Artists {
		artists = append(artists, ar.Name)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s by %s", t.Name, strings.Join(artists, ", "))
	if t.Album.Name != "" {
		fmt.Fprintf(&b, ", from %s", t.Album.Name)
	}
	fmt.Fprintf(&b, "\n%s\n", t.URI)
	state := "paused"
	if ps.IsPlaying {
		state = "playing"
	}
	fmt.Fprintf(&b, "%s of %s, %s", clockTime(ps.ProgressMs), clockTime(t.DurationMs), state)
	if ps.Context != nil {
		switch ps.Context.Type {
		case "collection":
			b.WriteString(", from Liked Songs")
		case "album", "artist":
			fmt.Fprintf(&b, ", from an %s (%s)", ps.Context.Type, ps.Context.URI)
		case "":
		default:
			fmt.Fprintf(&b, ", from a %s", ps.Context.Type)
		}
	}
	where := "on another device"
	if own != "" && ps.Device.ID == own {
		where = "on this device"
	}
	fmt.Fprintf(&b, ", %s", where)
	fmt.Fprintf(&b, "\nshuffle %s, repeat %s", onOff(ps.ShuffleState), orOff(ps.RepeatState))
	return b.String()
}

func clockTime(ms int) string {
	s := ms / 1000
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func orOff(s string) string {
	if s == "" {
		return "off"
	}
	return s
}

// SendReport files r with the report service. It blocks for the proof of
// work and the round trips, so it never runs on the window's thread; every
// error is a *report.Failure, whose Message is for the listener.
func (a *App) SendReport(ctx context.Context, r report.Report) (report.Receipt, error) {
	ctx, cancel := context.WithTimeout(ctx, reportSendTimeout)
	defer cancel()
	rec, err := report.Client{Base: reportBase}.Send(ctx, r)
	if err != nil {
		appLog.Warn("bug report not sent", "err", err)
		return rec, err
	}
	appLog.Info("bug report sent", "reference", rec.Reference, "emailSaved", rec.EmailSaved)
	return rec, nil
}
