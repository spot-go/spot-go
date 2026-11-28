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

// ownTimeout is how long a command waits for each answer of spot-go's own
// Soloist, which runs on this computer and answers at once.
const ownTimeout = 3 * time.Second

var (
	errNothingPlaying = errors.New("nothing is playing")
	errNoDevice       = errors.New("Spotify plays on no device: play something with spot-go or a Spotify app first")

	// settleEvery is how often -v asks Spotify what plays after a change,
	// and settlePolls how many times at most: Spotify takes a moment to
	// report a change.
	settleEvery = 250 * time.Millisecond
	settlePolls = 12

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
// plays, as status does.
func changePlayback(cmd *cobra.Command, change playbackChange, verbose bool) error {
	own, err := changeOwnPlayback(cmd.Context(), change)
	if err != nil || own.done && !verbose {
		return err
	}
	return spotifyRun(cmd, func(ctx context.Context, client *spotify.Client) error {
		var (
			status spotify.Status
			err    error
		)
		if own.done {
			status, err = settledStatus(ctx, client, own.playing)
		} else {
			status, err = changeSpotifyPlayback(ctx, client, change, own.runs, verbose)
		}
		if err != nil || !verbose {
			return err
		}
		return writeStatus(colorWriter(cmd.OutOrStdout(), os.Environ()), status)
	})
}

// changeOwnPlayback makes the change on spot-go's own Soloist, on this
// computer, when Spotify plays there. When Spotify plays elsewhere, or on
// nothing, or Soloist doesn't tell, it leaves the change to the Web API,
// which knows: it fails only when Soloist fails the change.
func changeOwnPlayback(ctx context.Context, change playbackChange) (ownChange, error) {
	stateCtx, cancel := context.WithTimeout(ctx, ownTimeout)
	state, err := ownSoloist.State(stateCtx)
	cancel()
	if errors.Is(err, soloist.ErrNotRunning) {
		return ownChange{}, nil
	}
	own := ownChange{runs: true}
	if err != nil || !state.Active || state.Status == soloist.Idle {
		return own, nil
	}

	own.done = true
	own.playing = wantsPlaying(change, state.Playing())
	if own.playing == state.Playing() {
		return own, nil
	}
	ctx, cancel = context.WithTimeout(ctx, ownTimeout)
	defer cancel()
	if own.playing {
		err = ownSoloist.Play(ctx)
	} else {
		err = ownSoloist.Pause(ctx)
	}
	if err != nil {
		return own, fmt.Errorf("fail to %s on spot-go's device: %w", verb(own.playing), err)
	}
	return own, nil
}

// changeSpotifyPlayback makes the change through the Web API, on the device
// Spotify plays on. When Spotify plays on no device, a play goes to
// spot-go's own device, when ownRuns. It returns what Spotify plays then,
// when settle, once Spotify reports the change, or else as it was.
func changeSpotifyPlayback(ctx context.Context, client *spotify.Client, change playbackChange, ownRuns, settle bool) (spotify.Status, error) {
	status, err := client.Status(ctx)
	if err != nil {
		return status, fmt.Errorf("fail to ask Spotify what plays: %w", err)
	}
	playing := wantsPlaying(change, status.Playing)
	switch {
	case playing == status.Playing:
		if !playing && (status.Device == nil || status.Item == nil && status.Kind == "") {
			return status, errNothingPlaying
		}
		return status, nil
	case playing:
		var target libspotify.ID
		if status.Device == nil {
			id := ownDevice()
			if !ownRuns || id == "" {
				return status, errNoDevice
			}
			// With no active device, Spotify plays only where it is told.
			target = libspotify.ID(id)
		}
		err = client.ResumePlayback(ctx, target)
	default:
		var device libspotify.ID
		if status.Device != nil {
			device = status.Device.ID
		}
		err = client.PauseOn(ctx, device)
	}
	if err != nil {
		return status, fmt.Errorf("fail to %s: %w", verb(playing), err)
	}
	if !settle {
		return status, nil
	}
	return settledStatus(ctx, client, playing)
}

// settledStatus is what Spotify plays once it reports the change, which
// left it playing or not. When Spotify doesn't report it after settlePolls
// asks, it is what Spotify reported last.
func settledStatus(ctx context.Context, client *spotify.Client, playing bool) (spotify.Status, error) {
	var status spotify.Status
	for i := range settlePolls {
		if i > 0 {
			if err := wait(ctx, settleEvery); err != nil {
				return status, err
			}
		}
		var err error
		if status, err = client.Status(ctx); err != nil {
			return status, fmt.Errorf("fail to ask Spotify what plays: %w", err)
		}
		if status.Playing == playing {
			break
		}
	}
	return status, nil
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
