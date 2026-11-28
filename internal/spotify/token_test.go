package spotify

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/spot-go/spot-go/internal/config"
	"golang.org/x/oauth2"
)

// sharedLogin is a login runs of spot-go share: the settings file, its
// lock, and Spotify, which takes each refresh token once, as it gives a new
// one with each refresh.
type sharedLogin struct {
	t  *testing.T
	mu sync.Mutex
	// saved is the login in the settings file.
	saved *config.Auth
	// valid are the refresh tokens Spotify takes.
	valid     map[string]bool
	refreshed []string
	saves     int
	saveErr   error
	lockErr   error
	locked    sync.Mutex
}

func newSharedLogin(t *testing.T, refreshTokens ...string) *sharedLogin {
	l := &sharedLogin{t: t, valid: map[string]bool{}}
	for _, r := range refreshTokens {
		l.valid[r] = true
	}
	return l
}

func (l *sharedLogin) refresh(t *oauth2.Token) (*oauth2.Token, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if !l.valid[t.RefreshToken] {
		return nil, &oauth2.RetrieveError{ErrorCode: "invalid_grant", ErrorDescription: "Refresh token revoked"}
	}
	delete(l.valid, t.RefreshToken)
	l.refreshed = append(l.refreshed, t.RefreshToken)
	n := strconv.Itoa(len(l.refreshed))
	next := &oauth2.Token{AccessToken: "a" + n, RefreshToken: "r" + n, Expiry: time.Now().Add(time.Hour + time.Duration(len(l.refreshed))*time.Minute)}
	l.valid[next.RefreshToken] = true
	return next, nil
}

func (l *sharedLogin) save(clientID string, t *oauth2.Token) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.saved = &config.Auth{Token: t, ClientID: clientID}
}

// run is a run of spot-go that loaded t, the token of the app clientID.
func (l *sharedLogin) run(clientID string, t *oauth2.Token) *sharedTokenSource {
	return &sharedTokenSource{
		ctx:      context.Background(),
		token:    t,
		clientID: clientID,
		refresh:  l.refresh,
		lock: func(context.Context) (func(), error) {
			if l.lockErr != nil {
				return nil, l.lockErr
			}
			l.locked.Lock()
			return l.locked.Unlock, nil
		},
		saved: func() (*config.Auth, error) {
			l.mu.Lock()
			defer l.mu.Unlock()
			if l.saved == nil {
				return nil, os.ErrNotExist
			}
			a := *l.saved
			return &a, nil
		},
		use: func(*oauth2.Token) {},
		save: func(t *oauth2.Token) error {
			l.mu.Lock()
			defer l.mu.Unlock()
			l.saves++
			if l.saveErr != nil {
				return l.saveErr
			}
			l.saved = &config.Auth{Token: t, ClientID: clientID}
			return nil
		},
	}
}

func expired(access, refresh string) *oauth2.Token {
	return &oauth2.Token{AccessToken: access, RefreshToken: refresh, Expiry: time.Now().Add(-time.Minute)}
}

func wantToken(t *testing.T, s *sharedTokenSource, access string) {
	t.Helper()

	got, err := s.Token()
	if err != nil || got.AccessToken != access {
		t.Fatalf("Token() = %+v, %v, want %s", got, err, access)
	}
}

func TestSharedTokenSourceKeepsAValidToken(t *testing.T) {
	l := newSharedLogin(t, "r0")
	l.lockErr = errors.New("locked the login for a valid token")
	s := l.run(DefaultClientID, &oauth2.Token{AccessToken: "a0", RefreshToken: "r0", Expiry: time.Now().Add(time.Hour)})

	wantToken(t, s, "a0")
	if len(l.refreshed) != 0 || l.saves != 0 {
		t.Fatalf("refreshed %v and saved %d times, want neither", l.refreshed, l.saves)
	}
}

func TestSharedTokenSourceRefreshesAndSaves(t *testing.T) {
	l := newSharedLogin(t, "r0")
	l.save("app", expired("a0", "r0"))
	s := l.run("app", expired("a0", "r0"))

	wantToken(t, s, "a1")
	wantToken(t, s, "a1")
	if fmt.Sprint(l.refreshed) != "[r0]" || l.saves != 1 || l.saved.Token.AccessToken != "a1" {
		t.Fatalf("refreshed %v, saved %d times, saved %+v, want one refresh with r0, saved", l.refreshed, l.saves, l.saved.Token)
	}
}

func TestSharedTokenSourceTakesTheTokenAnotherRunRefreshed(t *testing.T) {
	l := newSharedLogin(t, "r0")
	l.save("app", expired("a0", "r0"))
	player := l.run("app", expired("a0", "r0"))
	status := l.run("app", expired("a0", "r0"))
	var used []string
	player.use = func(t *oauth2.Token) { used = append(used, t.AccessToken) }

	wantToken(t, status, "a1")
	// The player would fail with r0, which Spotify took back.
	wantToken(t, player, "a1")

	if fmt.Sprint(l.refreshed) != "[r0]" || l.saves != 1 {
		t.Fatalf("refreshed %v and saved %d times, want one refresh with r0, saved once", l.refreshed, l.saves)
	}
	if fmt.Sprint(used) != "[a1]" {
		t.Fatalf("the player took %v, want a1 as the token of its login", used)
	}
}

func TestSharedTokenSourceRefreshesWithTheRefreshTokenAnotherRunSaved(t *testing.T) {
	l := newSharedLogin(t, "r0")
	player := l.run("app", expired("a0", "r0"))
	status := l.run("app", expired("a0", "r0"))
	wantToken(t, status, "a1")
	// That token expired too, later than the one the player has.
	l.save("app", &oauth2.Token{AccessToken: "a1", RefreshToken: "r1", Expiry: time.Now().Add(-time.Second)})

	wantToken(t, player, "a2")
	if fmt.Sprint(l.refreshed) != "[r0 r1]" {
		t.Fatalf("refreshed with %v, want r0 then r1", l.refreshed)
	}
}

func TestSharedTokenSourceRefreshesOnceForRunsAtOnce(t *testing.T) {
	l := newSharedLogin(t, "r0")
	l.save("app", expired("a0", "r0"))
	runs := make([]*sharedTokenSource, 8)
	for i := range runs {
		runs[i] = l.run("app", expired("a0", "r0"))
	}

	var wg sync.WaitGroup
	errs := make(chan error, 2*len(runs))
	for _, s := range runs {
		for range 2 {
			wg.Go(func() {
				if _, err := s.Token(); err != nil {
					errs <- err
				}
			})
		}
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Errorf("Token() = %v", err)
	}
	if len(l.refreshed) != 1 {
		t.Fatalf("refreshed with %v, want one refresh", l.refreshed)
	}
}

func TestSharedTokenSourceKeepsItsOwnTokenOverOthers(t *testing.T) {
	tests := []struct {
		name  string
		saved *config.Auth
	}{
		{"none saved", nil},
		{"another app", &config.Auth{Token: &oauth2.Token{AccessToken: "other", RefreshToken: "other", Expiry: time.Now().Add(time.Hour)}, ClientID: "other app"}},
		// As when the run failed to save the token it refreshed last.
		{"an older token", &config.Auth{Token: &oauth2.Token{AccessToken: "older", RefreshToken: "older", Expiry: time.Now().Add(-time.Hour)}, ClientID: "app"}},
		{"no refresh token", &config.Auth{Token: &oauth2.Token{AccessToken: "newer", Expiry: time.Now().Add(time.Hour)}, ClientID: "app"}},
		{"no token", &config.Auth{ClientID: "app"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newSharedLogin(t, "r0")
			l.saved = tt.saved
			s := l.run("app", expired("a0", "r0"))

			wantToken(t, s, "a1")
			if fmt.Sprint(l.refreshed) != "[r0]" {
				t.Fatalf("refreshed with %v, want r0", l.refreshed)
			}
		})
	}
}

func TestSharedTokenSourceTakesALoginSavedWithoutItsApp(t *testing.T) {
	l := newSharedLogin(t, "r0")
	// spot-go saved its logins without their app before it logged in with
	// other apps than its own.
	l.saved = &config.Auth{Token: &oauth2.Token{AccessToken: "a1", RefreshToken: "r1", Expiry: time.Now().Add(time.Hour)}}
	s := l.run(DefaultClientID, expired("a0", "r0"))

	wantToken(t, s, "a1")
	if len(l.refreshed) != 0 {
		t.Fatalf("refreshed with %v, want the token saved", l.refreshed)
	}
}

func TestSharedTokenSourceFailures(t *testing.T) {
	t.Run("lock", func(t *testing.T) {
		l := newSharedLogin(t, "r0")
		l.lockErr = config.ErrLoginLocked
		s := l.run("app", expired("a0", "r0"))

		if _, err := s.Token(); !errors.Is(err, config.ErrLoginLocked) {
			t.Fatalf("Token() = %v, want %v", err, config.ErrLoginLocked)
		}
		if len(l.refreshed) != 0 {
			t.Fatalf("refreshed with %v without the lock", l.refreshed)
		}
	})

	t.Run("refresh", func(t *testing.T) {
		l := newSharedLogin(t)
		s := l.run("app", expired("a0", "r0"))

		if _, err := s.Token(); !loginEnded(err) {
			t.Fatalf("Token() = %v, want Spotify's error", err)
		}
		// The next call tries again.
		l.valid["r0"] = true
		wantToken(t, s, "a1")
	})

	t.Run("save", func(t *testing.T) {
		l := newSharedLogin(t, "r0")
		l.saveErr = errors.New("disk full")
		s := l.run("app", expired("a0", "r0"))

		// The token works, even if the next run can't take it.
		wantToken(t, s, "a1")
		wantToken(t, s, "a1")
		if l.saves != 1 {
			t.Fatalf("saved %d times, want once", l.saves)
		}
	})
}

func TestSharedTokenSourceStartsNoRefreshOnceItsContextEnded(t *testing.T) {
	// As when a signal interrupted spot-go status.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	l := newSharedLogin(t, "r0")
	s := l.run("app", expired("a0", "r0"))
	s.ctx = ctx
	if _, err := s.Token(); !errors.Is(err, context.Canceled) {
		t.Fatalf("Token() = %v, want context.Canceled", err)
	}
	if len(l.refreshed) != 0 {
		t.Fatalf("refreshed with %v once interrupted", l.refreshed)
	}

	// The token another run refreshed needs no refresh.
	l.save("app", &oauth2.Token{AccessToken: "a1", RefreshToken: "r1", Expiry: time.Now().Add(time.Hour)})
	wantToken(t, s, "a1")
}

func TestSessionClientEndsTheRefreshItStartedOnceItsContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A signal interrupts spot-go status meanwhile.
		cancel()
		time.Sleep(20 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"access_token":"a1","token_type":"Bearer","expires_in":3600,"refresh_token":"r1"}`)
	}))
	defer server.Close()
	cfg := oauthConfig("app")
	cfg.Endpoint.TokenURL = server.URL
	c := newSessionClient(ctx, cfg, expired("a0", "r0"))
	s := c.httpClient.Transport.(*oauth2.Transport).Source.(*sharedTokenSource)
	l := newSharedLogin(t)
	fake := l.run("app", nil)
	s.lock, s.saved, s.use, s.save = fake.lock, fake.saved, fake.use, fake.save

	wantToken(t, s, "a1")
	if l.saved == nil || l.saved.Token.RefreshToken != "r1" {
		t.Fatalf("saved %+v, want the new refresh token r1", l.saved)
	}
}

func TestSessionClientRefreshesWithinTheRefreshTimeout(t *testing.T) {
	answered := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// As when the network goes away in the middle of the refresh.
		<-answered
	}))
	defer server.Close()
	defer close(answered)
	old := refreshTimeout
	refreshTimeout = 50 * time.Millisecond
	t.Cleanup(func() { refreshTimeout = old })
	cfg := oauthConfig("app")
	cfg.Endpoint.TokenURL = server.URL
	// With no HTTP client of its own, as the player's login.
	c := newSessionClient(context.Background(), cfg, expired("a0", "r0"))
	s := c.httpClient.Transport.(*oauth2.Transport).Source.(*sharedTokenSource)
	fake := newSharedLogin(t, "r0").run("app", nil)
	s.lock, s.saved, s.use, s.save = fake.lock, fake.saved, fake.use, fake.save

	done := make(chan error, 1)
	go func() {
		_, err := s.Token()
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Token() = %v, want the refresh to time out", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the refresh still runs after its timeout")
	}
}

func TestSessionClientRefreshesWithItsApp(t *testing.T) {
	var form string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		form = string(b)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"access_token":"a1","token_type":"Bearer","expires_in":3600,"refresh_token":"r1"}`)
	}))
	defer server.Close()
	cfg := oauthConfig("app")
	cfg.Endpoint.TokenURL = server.URL
	c := newSessionClient(context.WithValue(context.Background(), oauth2.HTTPClient, server.Client()), cfg, expired("a0", "r0"))
	s := c.httpClient.Transport.(*oauth2.Transport).Source.(*sharedTokenSource)
	l := newSharedLogin(t)
	fake := l.run("app", nil)
	s.lock, s.saved, s.use, s.save = fake.lock, fake.saved, fake.use, fake.save

	wantToken(t, s, "a1")
	if form != "client_id=app&grant_type=refresh_token&refresh_token=r0" {
		t.Fatalf("refresh sent %q, want the refresh token r0 and the Client ID", form)
	}
	if l.saved == nil || l.saved.Token.RefreshToken != "r1" {
		t.Fatalf("saved %+v, want the new refresh token r1", l.saved)
	}
}
