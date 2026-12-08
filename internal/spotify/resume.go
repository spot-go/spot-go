package spotify

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/zmb3/spotify/v2"
)

// ErrNothingToResume is the error of ResumePlayback when the device has
// nothing to resume, and Spotify lists no song you played lately to play
// there instead.
var ErrNothingToResume = errors.New("Spotify has nothing to resume, and no song you played lately to play instead")

var (
	// startEvery is how often playLast asks Spotify what plays, once it took
	// the play of a song from its playlist, until Spotify reports it, and
	// startPolls how many times at most: that is 2 seconds, about as long as
	// the player waits for a play from a tab to show.
	startEvery = 250 * time.Millisecond
	startPolls = 9
)

type (
	// lastPlay is the song you played last, as recently played lists it.
	lastPlay struct {
		track spotify.URI
		// album is the album of track.
		album spotify.URI
		// context is what track played from, such as a playlist, or nil
		// when it played alone.
		context *playbackContext
	}
)

// ResumePlayback resumes what Spotify plays, on deviceID, or on the device
// it plays on when deviceID is empty. When Spotify plays on no device, it
// takes up on deviceID what played last. When the device has nothing to
// resume, as one that became the device Spotify plays on with nothing
// loaded, Spotify refuses with "Restriction violated", and ResumePlayback
// plays there what you played last instead: see playLast.
func (c Client) ResumePlayback(ctx context.Context, deviceID spotify.ID) error {
	opt := &spotify.PlayOptions{}
	if deviceID != "" {
		opt.DeviceID = &deviceID
	}
	err := c.PlayOpt(ctx, opt)
	if !refused(err) {
		return err
	}
	if loaded, stateErr := c.loaded(ctx); stateErr != nil || loaded {
		return err
	}
	return c.playLast(ctx, deviceID)
}

// loaded reports whether Spotify reports something loaded where it plays:
// a song or an episode, or an ad, which it reports with no item. Spotify
// refuses a resume of what plays already, as one that started elsewhere a
// moment before, as it does one where nothing is loaded; what is loaded
// then stays.
func (c Client) loaded(ctx context.Context) (bool, error) {
	resp, err := c.player(ctx)
	return resp.Item != nil || resp.CurrentlyPlayingType == "ad", err
}

// refused reports whether err is Spotify refusing a command, as a 403
// "Player command failed: Restriction violated": it answers that to a
// resume on a device with nothing loaded, which it then reports with no
// item, and with resuming among the actions it disallows.
func refused(err error) bool {
	var apiErr spotify.Error
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusForbidden &&
		strings.Contains(strings.ToLower(apiErr.Message), "restriction violated")
}

// playLast plays on deviceID, or on the device Spotify plays on when
// deviceID is empty, the song you played last, as recently played lists it:
// from the playlist, album or Liked Songs it played from, so the rest of it
// follows, or alone when it played alone, or from an artist. Spotify takes
// the play of a song from a playlist that doesn't have it, as one that
// played after the playlist ended, and then plays nothing; so when Spotify
// doesn't report it plays within startPolls asks, or refuses the playlist,
// playLast plays the song alone. It fails with ErrNothingToResume when
// Spotify lists no song you played lately.
func (c Client) playLast(ctx context.Context, deviceID spotify.ID) error {
	last, ok, err := c.lastPlay(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNothingToResume
	}
	if from, sure, ok := last.from(); ok {
		err := c.PlayContextFrom(ctx, deviceID, from, last.track)
		switch {
		case err == nil && (sure || c.started(ctx)):
			return nil
		case err != nil && ctx.Err() != nil:
			return err
		}
	}
	return c.PlayItem(ctx, deviceID, last.track, 0)
}

// lastPlay returns the song you played last, as recently played lists it,
// or false when it lists none.
func (c Client) lastPlay(ctx context.Context) (lastPlay, bool, error) {
	query := url.Values{"limit": {"1"}}
	var resp recentlyPlayedResponse
	if err := c.getJSON(ctx, c.baseURL+"me/player/recently-played?"+query.Encode(), &resp); err != nil {
		return lastPlay{}, false, err
	}
	for _, item := range resp.Items {
		if t := item.Track; t != nil && t.URI != "" {
			last := lastPlay{track: t.URI, context: item.Context}
			if t.Album != nil {
				last.album = t.Album.URI
			}
			return last, true, nil
		}
	}
	return lastPlay{}, false, nil
}

// from is the context the song can play from, so the rest of it follows: a
// playlist, an album or Liked Songs, which can start from one of their
// songs. sure is true when the song is in it for sure, as in its own album;
// a playlist may no longer have it, or never had it, when it played after
// the playlist ended.
func (l lastPlay) from() (from spotify.URI, sure, ok bool) {
	if uri, ok := l.context.uriOf("album"); ok {
		return uri, uri == l.album, true
	}
	if uri, ok := l.context.uriOf("playlist"); ok {
		return uri, false, true
	}
	if uri, ok := l.context.likedSongs(); ok {
		return uri, false, true
	}
	return "", false, false
}

// started reports whether Spotify reports it plays something, asking every
// startEvery, startPolls times at most, as it takes a moment to report a
// play. When it can't tell, as when Spotify fails to answer, the play
// counts as started, so it doesn't start again.
func (c Client) started(ctx context.Context) bool {
	for i := range startPolls {
		if i > 0 && sleep(ctx, startEvery) != nil {
			return true
		}
		state, err := c.Playback(ctx)
		if err != nil || state.Item != "" {
			return true
		}
	}
	return false
}
