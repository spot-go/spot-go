package cmd

import (
	"context"
	"errors"
	"os/signal"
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
)

// withSpotify runs run, for a command that asks Spotify for something, such
// as status, with a client of the Spotify Web API logged in with the login
// spot-go saved. Unlike spot-go itself, it leaves spot-go in the background
// and Soloist alone, so the commands run while spot-go runs too. They share
// the login with it: see spotify.Login.
//
// The context of run ends after requestTimeout, or once a signal, as from
// ctrl+c, interrupts the command. The signal doesn't end a refresh of the
// token going on meanwhile, nor the command before the refresh ends: Spotify
// may have given a new token, and taken back the one before, by then, and a
// refresh cut short would lose the login, for every run of spot-go.
func withSpotify(cmd *cobra.Command, run func(context.Context, *spotify.Client) error) error {
	ctx, stop := signal.NotifyContext(cmd.Context(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()

	if err := config.Load(); err != nil {
		return err
	}
	resp := spotify.Login(context.Background())
	if errors.Is(resp.Err, spotify.ErrNeedsAuth) {
		return errLoggedOut
	}
	if resp.Err != nil {
		return resp.Err
	}
	if ctx.Err() != nil {
		return errInterrupted
	}

	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	err := run(ctx, resp.Client)
	if err != nil && errors.Is(ctx.Err(), context.Canceled) {
		return errInterrupted
	}
	return err
}
