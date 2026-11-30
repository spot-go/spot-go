package cmd

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/spot-go/spot-go/internal/config"
	"github.com/spot-go/spot-go/internal/spotify"
)

// requestTimeout is how long a command waits for Spotify to answer.
const requestTimeout = 15 * time.Second

var (
	errLoggedOut   = errors.New("spot-go isn't logged in to Spotify: run spot-go to log in")
	errInterrupted = errors.New("interrupted")

	// interruptSignals interrupt a command: ctrl+c, a kill, and the terminal
	// closing.
	interruptSignals = []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP}

	// spotifyLogin is spotify.Login, which the tests fake.
	spotifyLogin = spotify.Login
)

// withSpotify runs run, for a command that asks Spotify for something, such
// as status, with a client of the Spotify Web API logged in with the login
// spot-go saved. Unlike spot-go itself, it leaves spot-go in the background
// and Soloist alone, so the commands run while spot-go runs too. They share
// the login with it: see spotify.Login. It saves nothing but the token it
// refreshes: with no login saved, it fails with errLoggedOut.
//
// The context of run ends after requestTimeout, or once a signal, as from
// ctrl+c, interrupts the command. The signal ends the command at once, but
// for a refresh of the token going on: Spotify may have given a new token,
// and taken back the one before, by then, and a refresh cut short would lose
// the login, for every run of spot-go. Then the command ends once the
// refresh does, and saved the new token. It ends of the signal, as if it
// didn't catch it, so a shell that runs it in a loop stops the loop too.
func withSpotify(cmd *cobra.Command, run func(context.Context, *spotify.Client) error) error {
	return withSpotifyFor(cmd, requestTimeout, run)
}

// withSpotifyFor is withSpotify, but the context of run ends after timeout
// instead, or, when timeout is 0, only once a signal interrupts the command:
// for a command that gives each of its steps a timeout of its own.
func withSpotifyFor(cmd *cobra.Command, timeout time.Duration, run func(context.Context, *spotify.Client) error) error {
	sig, err := interruptible(cmd.Context(), func(ctx context.Context) error {
		if err := config.Read(); errors.Is(err, config.ErrNoSettings) {
			return errLoggedOut
		} else if err != nil {
			return err
		}
		resp := spotifyLogin(ctx)
		if errors.Is(resp.Err, spotify.ErrNeedsAuth) {
			return errLoggedOut
		}
		if resp.Err != nil {
			return resp.Err
		}
		if timeout > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, timeout)
			defer cancel()
		}
		return run(ctx, resp.Client)
	})
	if sig != nil {
		die(sig)
		return errInterrupted
	}
	return err
}

// interruptible runs fn with a context that ends once one of
// interruptSignals arrives, and returns that signal, if one arrived, with
// what fn returned. fn goes on until it returns. The signals spot-go started
// out ignoring, as nohup ignores SIGHUP, stay ignored: a handler would end
// that.
func interruptible(parent context.Context, fn func(context.Context) error) (os.Signal, error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	var caught []os.Signal
	for _, s := range interruptSignals {
		if !signal.Ignored(s) {
			caught = append(caught, s)
		}
	}
	if len(caught) == 0 {
		// signal.Notify with no signals would take them all.
		return nil, fn(ctx)
	}

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, caught...)
	got := make(chan os.Signal, 1)
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		select {
		case s := <-signals:
			got <- s
			cancel()
		case <-done:
		}
	})

	err := fn(ctx)
	signal.Stop(signals)
	close(done)
	wg.Wait()
	select {
	case s := <-got:
		return s, err
	case s := <-signals:
		return s, err
	default:
		return nil, err
	}
}

// die ends spot-go of sig, as if it didn't catch it, so the program that ran
// it knows that sig ended it.
func die(sig os.Signal) {
	s, ok := sig.(syscall.Signal)
	if !ok {
		return
	}
	signal.Reset(s)
	_ = syscall.Kill(os.Getpid(), s)
	// The signal ends spot-go meanwhile.
	time.Sleep(time.Second)
}
