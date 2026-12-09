package config

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/kirsle/configdir"
	"github.com/spot-go/spot-go/internal/path"

	"golang.org/x/oauth2"
)

type (
	Auth struct {
		Token  *oauth2.Token `json:"oauth2Token"`
		Scopes []string      `json:"scopes"`
		// ClientID is the Client ID of the Spotify app Token is of. The
		// logins spot-go saved before it took other apps than its own have
		// none.
		ClientID string `json:"clientID,omitempty"`
	}

	Settings struct {
		Auth *Auth `json:"auth"`
	}
)

const (
	appName = "spot-go"
)

var (
	Path = configdir.LocalConfig(appName)
	// CachePath has what spot-go keeps to answer faster, which it can find
	// out again, such as what spot-go status --line shows.
	CachePath   = configdir.LocalCache(appName)
	configFile  = filepath.Join(Path, "settings.json")
	LibraryFile = filepath.Join(Path, "library.json")
	// lockFile is locked while a run of spot-go refreshes the Spotify
	// token: see LockLogin.
	lockFile = filepath.Join(Path, "settings.lock")

	AppSettings *Settings
	Hostname    string

	saveMu sync.Mutex
)

func Load() error {
	var err error
	Hostname, err = os.Hostname()
	if err != nil {
		return fmt.Errorf("fail to get hostname: %w", err)
	}

	// Only the user may open the folder, which has the Spotify login. spot-go
	// made it and settings.json readable to every user of the computer
	// before, so they are made private here too when they already exist.
	if err := os.MkdirAll(Path, 0700); err != nil {
		return fmt.Errorf("fail to create config dir: %w", err)
	}
	if err := os.Chmod(Path, 0700); err != nil {
		return fmt.Errorf("fail to protect config dir: %w", err)
	}

	if path.Exists(configFile) {
		if err := os.Chmod(configFile, 0600); err != nil {
			return fmt.Errorf("fail to protect config file: %w", err)
		}
		b, err := os.ReadFile(configFile)
		if err != nil {
			return fmt.Errorf("fail to read config file: %w", err)
		}

		// Ignore invalid json
		err = json.Unmarshal(b, &AppSettings)
		if err == nil {
			return nil
		}
	}

	AppSettings = &Settings{Auth: &Auth{}}
	return AppSettings.Save()
}

// ErrNoSettings is the error of Read when spot-go saved no settings, or
// settings.json doesn't hold them.
var ErrNoSettings = errors.New("spot-go saved no settings")

// Read loads the settings spot-go saved, as Load does, for the commands that
// only read them, such as spot-go status. Unlike Load, it makes no file and
// writes none: without settings.json, or with one that isn't JSON, it fails
// with ErrNoSettings. As Load does, it makes the config folder and
// settings.json private, when spot-go made them readable to every user
// before.
func Read() error {
	var err error
	Hostname, err = os.Hostname()
	if err != nil {
		return fmt.Errorf("fail to get hostname: %w", err)
	}
	b, err := os.ReadFile(configFile)
	if errors.Is(err, os.ErrNotExist) {
		return ErrNoSettings
	}
	if err != nil {
		return fmt.Errorf("fail to read config file: %w", err)
	}
	if err := os.Chmod(Path, 0700); err != nil {
		return fmt.Errorf("fail to protect config dir: %w", err)
	}
	if err := os.Chmod(configFile, 0600); err != nil {
		return fmt.Errorf("fail to protect config file: %w", err)
	}
	var s Settings
	if err := json.Unmarshal(b, &s); err != nil {
		return ErrNoSettings
	}
	AppSettings = &s
	return nil
}

func (s *Settings) Save() error {
	saveMu.Lock()
	defer saveMu.Unlock()

	return s.save()
}

// SaveAuth saves t, a new token of the Spotify app clientID with scopes,
// in place of the login saved before.
func SaveAuth(t *oauth2.Token, scopes []string, clientID string) error {
	saveMu.Lock()
	defer saveMu.Unlock()

	if AppSettings.Auth == nil {
		AppSettings.Auth = &Auth{}
	}
	AppSettings.Auth.Token = t
	AppSettings.Auth.Scopes = scopes
	AppSettings.Auth.ClientID = clientID
	return AppSettings.save()
}

func SaveToken(t *oauth2.Token) error {
	saveMu.Lock()
	defer saveMu.Unlock()

	AppSettings.Auth.Token = t
	return AppSettings.save()
}

// SavedAuth reads the Spotify login saved in settings.json, which another
// run of spot-go may have changed since Load, as when it refreshed the
// token. It is nil when none is saved.
func SavedAuth() (*Auth, error) {
	b, err := os.ReadFile(configFile)
	if err != nil {
		return nil, err
	}
	var s Settings
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	return s.Auth, nil
}

// UseToken makes t the token of the login spot-go loaded, without saving
// it: another run of spot-go saved it.
func UseToken(t *oauth2.Token) {
	saveMu.Lock()
	defer saveMu.Unlock()

	if AppSettings != nil && AppSettings.Auth != nil {
		AppSettings.Auth.Token = t
	}
}

// ErrLoginLocked is why LockLogin failed: another run of spot-go held the
// lock all the time it waited.
var ErrLoginLocked = errors.New("another spot-go is refreshing the Spotify login")

// LockLogin locks the Spotify login saved, until the function it returns
// runs, so the runs of spot-go that share it, such as spot-go status while
// spot-go runs, refresh its token one at a time. It waits up to timeout for
// another run to unlock it, or until ctx ends. A run that ends, even when it
// crashes, unlocks it.
func LockLogin(ctx context.Context, timeout time.Duration) (func(), error) {
	unlock, err := path.Lock(ctx, lockFile, timeout)
	switch {
	case errors.Is(err, path.ErrLocked):
		return nil, ErrLoginLocked
	case err != nil && ctx.Err() == nil:
		return nil, fmt.Errorf("fail to lock the login: %w", err)
	}
	return unlock, err
}

func (s *Settings) save() error {
	b, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("fail to marshal json: %+v", err)
	}

	// A new file takes the token, so whoever opened settings.json while
	// others could read it doesn't get the new one.
	err = path.WriteFile(configFile, b)
	if err != nil {
		return fmt.Errorf("fail to write file: %+v", err)
	}

	return nil
}

func (s Settings) NeedsAuthenticateWebSpotify(currentScopes []string) bool {
	return s.Auth == nil ||
		s.Auth.Token == nil ||
		!slices.Equal(s.Auth.Scopes, currentScopes)
}
