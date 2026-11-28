package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"
	"github.com/spot-go/spot-go/internal/soloist"
	"github.com/spot-go/spot-go/internal/spotify"
	libspotify "github.com/zmb3/spotify/v2"
)

type (
	// playbackChange is what play, pause and toggle change.
	playbackChange int

	// ownPlayer is spot-go's own Soloist, on this computer: see
	// soloist.Control.
	ownPlayer interface {
		State(context.Context) (soloist.State, error)
		Play(context.Context) error
		Pause(context.Context) error
	}

	// ownChange is what changeOwnPlayback did.
	ownChange struct {
		// done is true when Spotify plays on spot-go's own device, which
		// took the change. playing is then what the change left: Spotify
		// playing, or paused.
		done    bool
		playing bool
		// change is the change for the Web API to make otherwise.
		change playbackChange
		// runs reports whether spot-go's own Soloist runs on this
		// computer, where a play goes when Spotify plays on no device.
		runs bool
	}
)

const (
	playChange playbackChange = iota
	pauseChange
	toggleChange
)

var (
	errNothingPlaying = errors.New("nothing is playing")
	errNoDevice       = errors.New("Spotify plays on no device: play something with spot-go or a Spotify app first")

	// ownTimeout is how long a command waits for each answer of spot-go's
	// own Soloist, which runs on this computer and answers at once.
	ownTimeout = 3 * time.Second

	// settleEvery is how often -v asks Spotify what plays after a change,
	// and settlePolls how many times at most: Spotify takes a moment to
	// report a change, and a few seconds when Soloist plays again after a
	// long pause. That is 10 seconds, as for spot-go in the background.
	settleEvery = 500 * time.Millisecond
	settlePolls = 21

	// ownSoloist, ownDevice and spotifyRun are spot-go's own Soloist, its
	// device ID and withSpotify, which the tests fake.
	ownSoloist ownPlayer = soloist.Control{}
	ownDevice            = soloist.DeviceID
	spotifyRun           = withSpotify
)

// playbackCommand makes c, the command play, pause or toggle, change the
// playback with change. It takes no arguments, and -v shows what Spotify
// plays once it changed.
func playbackCommand(c *cobra.Command, change playbackChange) *cobra.Command {
	var verbose bool
	c.Args = cobra.NoArgs
	c.ValidArgsFunction = cobra.NoFileCompletions
	c.SilenceUsage = true
	c.RunE = func(cmd *cobra.Command, args []string) error {
		return changePlayback(cmd, change, verbose)
	}
	c.Flags().BoolVarP(&verbose, "verbose", "v", false, "show what Spotify plays then, as status does")
	return c
}

// changePlayback plays or pauses Spotify with change. While Spotify plays
// on spot-go's own device, on this computer, Soloist itself takes the
// change, through `soloist ctl`, at once and without the Web API; on other
// devices, the Web API does. With verbose, it then writes what Spotify
// plays, as status does. Once the change took effect, failing to tell what
// Spotify plays is only a warning, so the command doesn't seem to fail the
// change.
func changePlayback(cmd *cobra.Command, change playbackChange, verbose bool) error {
	own, err := changeOwnPlayback(cmd.Context(), change)
	if err != nil || own.done && !verbose {
		return err
	}

	// took reports whether the change took effect, or wasn't needed, and
	// playing is then what it left.
	took, playing := own.done, own.playing
	var (
		status   spotify.Status
		reported bool
	)
	err = spotifyRun(cmd, func(ctx context.Context, client *spotify.Client) error {
		if !took {
			var (
				sent bool
				err  error
			)
			status, playing, sent, err = changeSpotifyPlayback(ctx, client, own.change, own.runs)
			if err != nil {
				return err
			}
			took = true
			if !verbose || !sent {
				reported = true
				return nil
			}
		}
		var err error
		status, reported, err = settledStatus(ctx, client, playing)
		return err
	})
	switch {
	case err != nil && took:
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: %s, but fail to show what it plays: %v\n", playingState(playing), err)
		return nil
	case err != nil:
		return err
	case !verbose:
		return nil
	}
	if !reported {
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: Spotify doesn't report the %s yet, so this is what it reported last\n", verb(playing))
	}
	return writeStatus(colorWriter(cmd.OutOrStdout(), os.Environ()), status)
}

// changeOwnPlayback makes the change on spot-go's own Soloist, on this
// computer, when Spotify plays there. Otherwise, as when Spotify plays
// elsewhere, or on nothing, or Soloist doesn't tell what it plays, or
// doesn't answer the change in time, it leaves the change to the Web API,
// which knows. It fails when Soloist fails the change.
func changeOwnPlayback(ctx context.Context, change playbackChange) (ownChange, error) {
	own := ownChange{change: change}
	stateCtx, cancel := context.WithTimeout(ctx, ownTimeout)
	state, err := ownSoloist.State(stateCtx)
	cancel()
	if errors.Is(err, soloist.ErrNotRunning) {
		return own, nil
	}
	own.runs = true
	if err != nil || !state.Active || state.Status == soloist.Idle {
		return own, nil
	}

	playing := wantsPlaying(change, state.Playing())
	if playing != state.Playing() {
		ctx, cancel := context.WithTimeout(ctx, ownTimeout)
		defer cancel()
		send := ownSoloist.Pause
		if playing {
			send = ownSoloist.Play
		}
		err := send(ctx)
		switch {
		case err != nil && ctx.Err() != nil:
			// Soloist may take it all the same, late, so the Web API
			// doesn't toggle, but plays or pauses.
			own.change = pauseChange
			if playing {
				own.change = playChange
			}
			return own, nil
		case err != nil:
			// Soloist didn't take it, which Spotify, as it reports
			// Soloist a moment late, may not know.
			return own, fmt.Errorf("fail to %s on spot-go's device: %w", verb(playing), err)
		}
	}
	own.done, own.playing = true, playing
	return own, nil
}

// changeSpotifyPlayback makes the change through the Web API, on the device
// Spotify plays on. When Spotify plays on no device, a play goes to
// spot-go's own device, when ownRuns. It returns what Spotify played before
// the change, whether the change leaves it playing, and whether it sent the
// change, which it doesn't when Spotify already plays, or is paused, as
// asked.
func changeSpotifyPlayback(ctx context.Context, client *spotify.Client, change playbackChange, ownRuns bool) (spotify.Status, bool, bool, error) {
	status, err := client.Status(ctx)
	if err != nil {
		return status, false, false, fmt.Errorf("fail to ask Spotify what plays: %w", err)
	}
	playing := wantsPlaying(change, status.Playing)
	switch {
	case playing == status.Playing:
		if !playing && nothingPlays(status) {
			return status, playing, false, errNothingPlaying
		}
		return status, playing, false, nil
	case playing:
		var target libspotify.ID
		if status.Device == nil {
			id := ""
			if ownRuns {
				id = ownDevice()
			}
			if id == "" {
				return status, playing, false, errNoDevice
			}
			// With no active device, Spotify plays only where it is told.
			target = libspotify.ID(id)
		}
		err = client.ResumePlayback(ctx, target)
	default:
		// A play Spotify doesn't report yet has no active device: the pause
		// goes where the play went.
		var device libspotify.ID
		if status.Device != nil {
			device = status.Device.ID
		}
		err = client.PauseOn(ctx, device)
	}
	if err != nil {
		return status, playing, false, fmt.Errorf("fail to %s: %w", verb(playing), err)
	}
	return status, playing, true, nil
}

// nothingPlays reports whether Spotify, which doesn't play, has nothing to
// pause, as status shows it: no device, or no song or episode on it, but
// for an ad.
func nothingPlays(s spotify.Status) bool {
	return s.Device == nil || s.Item == nil && s.Kind != "ad"
}

// settledStatus is what Spotify plays once it reports the change, which
// left it playing or not, and true. When Spotify doesn't report it after
// settlePolls asks, or fails to answer once it answered, it is what Spotify
// answered last, and false.
func settledStatus(ctx context.Context, client *spotify.Client, playing bool) (spotify.Status, bool, error) {
	var status spotify.Status
	for i := range settlePolls {
		if i > 0 && wait(ctx, settleEvery) != nil {
			break
		}
		s, err := client.Status(ctx)
		if err != nil && i == 0 {
			return s, false, err
		}
		if err != nil {
			break
		}
		if status = s; s.Playing == playing {
			return s, true, nil
		}
	}
	return status, false, nil
}

// wantsPlaying reports whether change leaves Spotify playing, when it plays
// or not before.
func wantsPlaying(change playbackChange, playing bool) bool {
	switch change {
	case playChange:
		return true
	case pauseChange:
		return false
	}
	return !playing
}

func verb(playing bool) string {
	if playing {
		return "play"
	}
	return "pause"
}

// playingState says whether Spotify plays, or is paused.
func playingState(playing bool) string {
	if playing {
		return "Spotify plays"
	}
	return "Spotify is paused"
}

func wait(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
