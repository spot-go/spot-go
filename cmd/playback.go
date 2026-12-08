package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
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

	// spotifyChange is what changeSpotifyPlayback did.
	spotifyChange struct {
		// status is what Spotify played before the change, and playing
		// whether the change leaves it playing.
		status  spotify.Status
		playing bool
		// sent is true when it sent the change, which it doesn't when
		// Spotify already plays, or is paused, as asked.
		sent bool
		// left is why spot-go couldn't start in the background on the
		// Soloist it started for the play, if it did: see playOnNewSoloist.
		left error
	}

	// ownStarter starts spot-go's own Soloist, on this computer, for a play
	// while Spotify plays on no device and that Soloist doesn't run, as
	// spot-go does as it starts: see playOnNewSoloist.
	ownStarter interface {
		// Launch starts Soloist, and calls use with its device ID once it
		// logged in, or stops it when use fails: see soloist.Launch.
		Launch(ctx context.Context, use func(device string) error) error
		// Err is why Soloist stopped, or nil while it runs.
		Err() error
		// Leave leaves Soloist playing once the command ends, with spot-go
		// in the background on it, as the player does when it quits and
		// keeps the music playing. The error is why spot-go couldn't start
		// in the background.
		Leave() error
	}

	// soloistStarter is the ownStarter of spot-go's own Soloist.
	soloistStarter struct{}
)

const (
	playChange playbackChange = iota
	pauseChange
	toggleChange
)

var (
	errNothingPlaying = errors.New("nothing is playing")
	errNoDevice       = errors.New("Spotify plays on no device: play something with spot-go or a Spotify app first")
	errNotSetUp       = errors.New("Spotify plays on no device, and Soloist isn't set up to play on this computer: run spot-go to set it up, or play something on a Spotify app first")
	errOwnNotListed   = errors.New("Soloist started, but it didn't show up in your Spotify devices")

	// ownTimeout is how long a command waits for each answer of spot-go's
	// own Soloist, which runs on this computer and answers at once.
	ownTimeout = 3 * time.Second

	// settleEvery is how often -v asks Spotify what plays after a change,
	// and settlePolls how many times at most: Spotify takes a moment to
	// report a change, and a few seconds when Soloist plays again after a
	// long pause. That is 10 seconds, as for spot-go in the background.
	settleEvery = 500 * time.Millisecond
	settlePolls = 21

	// listEvery is how often a play asks Spotify for the devices of the
	// account, once it started spot-go's own Soloist, until Spotify lists
	// it, and listAsks how many times at most: that is 20 seconds, as for
	// spot-go as it starts. listTries is how many times in a row Spotify may
	// fail to list them.
	listEvery = 500 * time.Millisecond
	listAsks  = 41
	listTries = 3

	// playEvery is how often a play asks the Soloist it started whether it
	// plays, once Spotify took the play, and playPolls how many times at
	// most: that is 5 seconds.
	playEvery = 200 * time.Millisecond
	playPolls = 26

	// ownSoloist, ownDevice and ownStart are spot-go's own Soloist, its
	// device ID and what starts it, and waitStart is soloist.WaitStart,
	// which the tests fake.
	ownSoloist ownPlayer  = soloist.Control{}
	ownDevice             = soloist.DeviceID
	ownStart   ownStarter = soloistStarter{}
	waitStart             = soloist.WaitStart
	// spotifyRun is withSpotify, which the tests fake, with no timeout of
	// its own: each step of a change has one, and Soloist takes longer to
	// start than Spotify to answer.
	spotifyRun = func(cmd *cobra.Command, run func(context.Context, *spotify.Client) error) error {
		return withSpotifyFor(cmd, 0, run)
	}
)

func (soloistStarter) Launch(ctx context.Context, use func(string) error) error {
	return soloist.Launch(ctx, use)
}
func (soloistStarter) Err() error   { return soloist.Err() }
func (soloistStarter) Leave() error { return quitSoloist(true, 0) }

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
// devices, the Web API does. A play while Spotify plays on no device goes to
// spot-go's own device, as in the player, which it starts when it doesn't
// run: see playOnNewSoloist. With verbose, it then writes what Spotify
// plays, as status does. Once the change took effect, failing to tell what
// Spotify plays is only a warning, so the command doesn't seem to fail the
// change.
func changePlayback(cmd *cobra.Command, change playbackChange, verbose bool) error {
	err := changePlaybackOnce(cmd, change, verbose)
	if errors.Is(err, soloist.ErrRunning) {
		// Another run of spot-go, such as a play a moment before, started
		// spot-go's own Soloist meanwhile: the change goes to that one, as
		// if it came once that run ended.
		err = changePlaybackOnce(cmd, change, verbose)
	}
	return err
}

func changePlaybackOnce(cmd *cobra.Command, change playbackChange, verbose bool) error {
	// While another run, such as a play a moment before, starts spot-go's
	// own Soloist, the change waits for it, and then goes to that Soloist.
	if err := waitStart(cmd.Context()); err != nil {
		return fmt.Errorf("fail to wait for Soloist: %w", err)
	}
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
		left     error
	)
	err = spotifyRun(cmd, func(ctx context.Context, client *spotify.Client) error {
		if !took {
			c, err := changeSpotifyPlayback(ctx, client, own.change, own.runs)
			if err != nil {
				return err
			}
			status, playing, left, took = c.status, c.playing, c.left, true
			if !verbose || !c.sent {
				reported = true
				return nil
			}
		}
		ctx, cancel := context.WithTimeout(ctx, requestTimeout)
		defer cancel()
		var err error
		status, reported, err = settledStatus(ctx, client, playing)
		return err
	})
	if left != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: the media keys won't reach the music Soloist plays: %v\n", left)
	}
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
// spot-go's own device, as in the player: to the Soloist that runs on this
// computer, when ownRuns, or else to one it starts, with playOnNewSoloist.
// Asking Spotify what plays, and making the change, take requestTimeout at
// most, but for starting Soloist.
func changeSpotifyPlayback(ctx context.Context, client *spotify.Client, change playbackChange, ownRuns bool) (spotifyChange, error) {
	askCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	status, err := client.Status(askCtx)
	c := spotifyChange{status: status}
	if err != nil {
		return c, fmt.Errorf("fail to ask Spotify what plays: %w", err)
	}
	c.playing = wantsPlaying(change, status.Playing)
	switch {
	case c.playing == status.Playing:
		if !c.playing && nothingPlays(status) {
			return c, errNothingPlaying
		}
		return c, nil
	case c.playing && status.Device == nil && !ownRuns:
		if c.left, err = playOnNewSoloist(ctx, client); err != nil {
			return c, err
		}
	case c.playing:
		var target libspotify.ID
		if status.Device == nil {
			id := ownDevice()
			if id == "" {
				return c, errNoDevice
			}
			// With no active device, Spotify plays only where it is told.
			target = libspotify.ID(id)
		}
		err = client.ResumePlayback(askCtx, target)
	default:
		// A play Spotify doesn't report yet has no active device: the pause
		// goes where the play went.
		var device libspotify.ID
		if status.Device != nil {
			device = status.Device.ID
		}
		err = client.PauseOn(askCtx, device)
	}
	if err != nil {
		return c, fmt.Errorf("fail to %s: %w", verb(c.playing), err)
	}
	c.sent = true
	return c, nil
}

// playOnNewSoloist plays on spot-go's own device, on this computer, as space
// does in the player, when Spotify plays on no device and spot-go's own
// Soloist doesn't run: it starts Soloist, as spot-go does as it starts, and
// once Spotify lists it, resumes there what Spotify played last. Soloist
// then keeps playing once the command ends, with spot-go in the background
// on it, as when the player quits and keeps the music playing: left is why
// spot-go couldn't start in the background. When the play fails, or the
// command is interrupted before Spotify took it, Soloist stops. When
// another run of spot-go started Soloist meanwhile, it fails with
// soloist.ErrRunning, and changes nothing.
func playOnNewSoloist(ctx context.Context, client *spotify.Client) (left error, err error) {
	return startOwn(ctx, func(id string) error {
		return playOn(ctx, client, id)
	}, errNotSetUp)
}

// startOwn starts spot-go's own Soloist, on this computer, as spot-go does
// as it starts, and calls use with its device ID once it logged in. Once
// use is done with it, Soloist keeps running once the command ends, with
// spot-go in the background on it, as when the player quits and keeps the
// music playing: left is why spot-go couldn't start in the background. When
// use fails, or the command is interrupted before use is done, Soloist
// stops. When spot-go never set Soloist up, it fails with notSetUp, and when
// another run of spot-go started Soloist meanwhile, with
// soloist.ErrRunning, and changes nothing.
func startOwn(ctx context.Context, use func(id string) error, notSetUp error) (left error, err error) {
	var used error
	err = ownStart.Launch(ctx, func(id string) error {
		used = use(id)
		if used == nil {
			left = ownStart.Leave()
		}
		return used
	})
	switch {
	case err == nil:
		return left, nil
	case err == used:
		return nil, err
	case errors.Is(err, soloist.ErrRunning):
		return nil, err
	case errors.Is(err, soloist.ErrNotSetUp):
		return nil, notSetUp
	case errors.Is(err, soloist.ErrNeedsPairing):
		return nil, fmt.Errorf("%w: run spot-go to connect it", err)
	case errors.Is(err, soloist.ErrExpired):
		return nil, fmt.Errorf("fail to start Soloist: %w: run spot-go to download it", err)
	}
	return nil, fmt.Errorf("fail to start Soloist: %w", err)
}

// playOn resumes what Spotify played last on id, the device of the Soloist
// spot-go started, once Spotify lists it, and waits for that Soloist to
// play: see waitPlaying.
func playOn(ctx context.Context, client *spotify.Client, id string) error {
	if err := waitListed(ctx, client, id); err != nil {
		return err
	}
	askCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	if err := client.ResumePlayback(askCtx, libspotify.ID(id)); err != nil {
		return fmt.Errorf("fail to play: %w", err)
	}
	waitPlaying(ctx)
	return nil
}

// waitPlaying waits, for playPolls asks at most, for spot-go's own Soloist
// to tell it plays, as Spotify took the play a moment before: a command that
// waited for this one, such as a second toggle, then finds it playing, and
// pauses it. Once it waited that long, the play goes on all the same.
func waitPlaying(ctx context.Context) {
	for i := range playPolls {
		if i > 0 && wait(ctx, playEvery) != nil {
			return
		}
		stateCtx, cancel := context.WithTimeout(ctx, ownTimeout)
		state, err := ownSoloist.State(stateCtx)
		cancel()
		if err == nil && state.Active && state.Playing() {
			return
		}
	}
}

// waitListed waits for Spotify to list id, the device of the Soloist spot-go
// started, among the devices of the account, as spot-go does as it starts:
// Spotify plays only on a device it lists. It fails when Soloist stops
// meanwhile.
func waitListed(ctx context.Context, client *spotify.Client, id string) error {
	failures := 0
	for i := range listAsks {
		if i > 0 {
			if err := wait(ctx, listEvery); err != nil {
				return err
			}
		}
		if err := ownStart.Err(); err != nil {
			return fmt.Errorf("fail to start Soloist: %w", err)
		}

		askCtx, cancel := context.WithTimeout(ctx, requestTimeout)
		devices, err := client.PlayerDevices(askCtx)
		cancel()
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case err != nil:
			if failures++; failures == listTries {
				return fmt.Errorf("fail to list your Spotify devices: %w", err)
			}
			continue
		}
		failures = 0
		if slices.ContainsFunc(devices, func(d libspotify.PlayerDevice) bool { return string(d.ID) == id }) {
			return nil
		}
	}
	return errOwnNotListed
}

// nothingPlays reports whether Spotify, which doesn't play, has nothing to
// pause, as status shows it: no device, or no song or episode on it, but
// for an ad.
func nothingPlays(s spotify.Status) bool {
	return s.Device == nil || s.Item == nil && s.Kind != "ad"
}

// settledStatus is what Spotify plays once it reports the change, which
// left it playing or not, and true: see settledStatusWhen.
func settledStatus(ctx context.Context, client *spotify.Client, playing bool) (spotify.Status, bool, error) {
	return settledStatusWhen(ctx, client, func(s spotify.Status) bool { return s.Playing == playing })
}

// settledStatusWhen is what Spotify plays once it reports a change, as
// settled tells, and true. When Spotify doesn't report it after settlePolls
// asks, or fails to answer once it answered, it is what Spotify answered
// last, and false.
func settledStatusWhen(ctx context.Context, client *spotify.Client, settled func(spotify.Status) bool) (spotify.Status, bool, error) {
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
		if status = s; settled(s) {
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
