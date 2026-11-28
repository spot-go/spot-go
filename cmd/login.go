package cmd

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/spot-go/spot-go/internal/config"
	"github.com/spot-go/spot-go/internal/spotify"
	"golang.org/x/oauth2"
)

const (
	// refreshTimeout is how long a refresh of the Spotify token can take.
	// It is long, and doesn't end with the command, as Spotify may have
	// given a new token by then, and an answer cut short loses it.
	refreshTimeout = 30 * time.Second
	// requestTimeout is how long a command waits for Spotify to answer.
	requestTimeout = 15 * time.Second
)

var errLoggedOut = errors.New("spot-go isn't logged in to Spotify: run spot-go to log in")

// spotifyClient logs in to the Spotify Web API with the login spot-go saved,
// for the commands that ask Spotify for something, such as status. Unlike
// spot-go itself, it leaves spot-go in the background and Soloist alone, so
// the commands run while spot-go runs too. They share the login with it: see
// spotify.Login.
func spotifyClient() (*spotify.Client, error) {
	if err := config.Load(); err != nil {
		return nil, err
	}
	resp := spotify.Login(context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Timeout: refreshTimeout}))
	if errors.Is(resp.Err, spotify.ErrNeedsAuth) {
		return nil, errLoggedOut
	}
	return resp.Client, resp.Err
}
