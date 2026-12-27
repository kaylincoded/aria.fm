package app

import (
	"context"

	"aria.fm/internal/webapi"
)

// directAPI is the service, with the player's own commands sent the way
// Connect devices send them to each other when the listener's Client ID has
// used up its quota (aria.fm-bgo2). Without them nothing new could be
// started until it was back, half a day later. send is the engine's, which is
// a device of the account whether or not it is the one that plays.
type directAPI struct {
	spotifyAPI
	send func(deviceID string, command map[string]any) error
}

// or sends command when err is a used-up quota, and is err otherwise. A
// command that does not arrive either leaves the quota as the reason.
func (d directAPI) or(err error, deviceID string, command map[string]any) error {
	if _, spent := webapi.QuotaUntil(err); !spent {
		return err
	}
	command["logging_params"] = map[string]any{}
	if serr := d.send(deviceID, command); serr != nil {
		playbackLog.Warn("the quota is used up, and the command could not go directly", "command", command["endpoint"], "err", serr)
		return err
	}
	playbackLog.Info("the quota is used up; the command went directly", "command", command["endpoint"], "device", deviceID)
	return nil
}

// web is the service itself, asked first.
func (d directAPI) web() transportQueueAPI { return d.spotifyAPI }

type transportQueueAPI interface {
	transportAPI
	queueAPI
}

func (d directAPI) ForgetQuota() {
	if c, ok := d.web().(interface{ ForgetQuota() }); ok {
		c.ForgetQuota()
	}
}

func (d directAPI) Play(ctx context.Context, opts webapi.PlayOptions) error {
	return d.or(d.web().Play(ctx, opts), opts.DeviceID, playCommand(opts))
}

func (d directAPI) Pause(ctx context.Context, id string) error {
	return d.or(d.web().Pause(ctx, id), id, map[string]any{"endpoint": "pause"})
}

func (d directAPI) Next(ctx context.Context, id string) error {
	return d.or(d.web().Next(ctx, id), id, map[string]any{"endpoint": "skip_next"})
}

func (d directAPI) Previous(ctx context.Context, id string) error {
	return d.or(d.web().Previous(ctx, id), id, map[string]any{"endpoint": "skip_prev"})
}

func (d directAPI) Seek(ctx context.Context, ms int, id string) error {
	return d.or(d.web().Seek(ctx, ms, id), id, map[string]any{"endpoint": "seek_to", "value": ms, "position": ms})
}

func (d directAPI) SetShuffle(ctx context.Context, on bool, id string) error {
	return d.or(d.web().SetShuffle(ctx, on, id), id, map[string]any{"endpoint": "set_shuffling_context", "value": on})
}

func (d directAPI) SetRepeat(ctx context.Context, state, id string) error {
	return d.or(d.web().SetRepeat(ctx, state, id), id, map[string]any{
		"endpoint": "set_options", "repeating_context": state == "context", "repeating_track": state == "track",
	})
}

func (d directAPI) AddToQueue(ctx context.Context, uri, id string) error {
	return d.or(d.web().AddToQueue(ctx, uri, id), id, map[string]any{
		"endpoint": "add_to_queue", "track": map[string]any{"uri": uri, "metadata": map[string]any{"is_queued": "true"}, "provider": "queue"},
	})
}

// playCommand is opts as Connect devices say it, and a resume when it names
// nothing to play.
func playCommand(opts webapi.PlayOptions) map[string]any {
	from := map[string]any{}
	switch {
	case opts.ContextURI != "":
		from["uri"], from["url"] = opts.ContextURI, "context://"+opts.ContextURI
	case len(opts.URIs) > 0:
		tracks := make([]map[string]any, len(opts.URIs))
		for i, uri := range opts.URIs {
			tracks[i] = map[string]any{"uri": uri}
		}
		// A list needs a name of its own. Soloist plays nothing without.
		from["uri"], from["url"] = "spotify:web-api", ""
		from["pages"] = []map[string]any{{"tracks": tracks}}
	default:
		return map[string]any{"endpoint": "resume"}
	}
	options := map[string]any{}
	if o := opts.Offset; o != nil {
		if o.URI != "" {
			options["skip_to"] = map[string]any{"track_uri": o.URI}
		} else {
			options["skip_to"] = map[string]any{"track_index": o.Position}
		}
	}
	if opts.PositionMs > 0 {
		options["seek_to"] = opts.PositionMs
	}
	return map[string]any{
		"endpoint": "play", "context": from, "options": options,
		"play_origin": map[string]any{"feature_identifier": "aria.fm"},
	}
}

// sendDirect hands command to the engine, for the device of that id.
func (a *App) sendDirect(deviceID string, command map[string]any) error {
	if a.librespot == nil {
		return webapi.ErrNoActiveDevice
	}
	if deviceID == unlistedDevice {
		deviceID = "" // the engine's own
	}
	return a.librespot.SendCommand(deviceID, command)
}
