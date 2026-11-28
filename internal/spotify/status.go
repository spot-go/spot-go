package spotify

import (
	"context"
	"time"

	"github.com/zmb3/spotify/v2"
)

type (
	// Status is what Spotify plays, on any device, as `spot-go status`
	// shows it.
	Status struct {
		Playing bool
		// Progress is how far Item played when Spotify answered.
		Progress time.Duration
		Shuffle  bool
		Repeat   Repeat
		// Device is where Spotify plays, or nil when it plays on no device,
		// as a while after a pause.
		Device *StatusDevice
		// Context is what Item plays from, such as a playlist or an album,
		// or nil when Spotify doesn't say.
		Context *StatusContext
		// Item is the song or episode, or nil when Spotify doesn't name
		// it, as when nothing plays, or for an ad: see Kind.
		Item *StatusItem
		// Kind is what plays: KindTrack, KindEpisode, "ad" or "unknown",
		// as Spotify says.
		Kind string
	}

	StatusDevice struct {
		ID   spotify.ID
		Name string
		// Type is the kind of device, such as Computer or Smartphone.
		Type string
		// Volume is in percent, when SupportsVolume.
		Volume         int
		SupportsVolume bool
	}

	StatusContext struct {
		// Type is playlist, album, artist, show or collection (Liked Songs
		// or Your Episodes).
		Type string
		URI  spotify.URI
	}

	StatusItem struct {
		// Kind is KindTrack for a song and KindEpisode for an episode.
		Kind string
		URI  spotify.URI
		Name string
		// Artists are those of a song. An episode has none.
		Artists []string
		// Album is the album of a song, and Show the podcast of an episode.
		Album    string
		Show     string
		Duration time.Duration
		// Artwork is the URL of the cover: see Playback.Artwork.
		Artwork string
	}
)

const (
	KindTrack   = "track"
	KindEpisode = "episode"
)

// Status returns what Spotify plays, on any device.
func (c Client) Status(ctx context.Context) (Status, error) {
	resp, err := c.player(ctx)
	if err != nil {
		return Status{}, err
	}

	status := Status{
		Playing:  resp.IsPlaying,
		Progress: time.Duration(resp.ProgressMs) * time.Millisecond,
		Shuffle:  resp.ShuffleState,
		Repeat:   resp.RepeatState,
		Kind:     resp.CurrentlyPlayingType,
	}
	if d := resp.Device; d != nil {
		status.Device = &StatusDevice{Name: d.Name, Type: d.Type}
		status.Device.ID, status.Device.Volume, status.Device.SupportsVolume = resp.deviceVolume()
	}
	if c := resp.Context; c != nil && c.URI != "" {
		status.Context = &StatusContext{Type: c.Type, URI: c.URI}
	}
	if i := resp.Item; i != nil {
		item := &StatusItem{
			Kind:     i.Type,
			URI:      i.URI,
			Name:     i.Name,
			Artists:  make([]string, 0, len(i.Artists)),
			Duration: time.Duration(i.DurationMs) * time.Millisecond,
			Artwork:  i.artwork(),
		}
		for _, a := range i.Artists {
			item.Artists = append(item.Artists, a.Name)
		}
		if i.Album != nil {
			item.Album = i.Album.Name
		}
		if i.Show != nil {
			item.Show = i.Show.Name
		}
		if item.Kind == "" {
			item.Kind = status.Kind
		}
		if status.Kind == "" {
			status.Kind = item.Kind
		}
		status.Item = item
	}
	return status, nil
}
