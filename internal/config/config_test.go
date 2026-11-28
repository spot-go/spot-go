package config

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

func useTempFolder(t *testing.T) string {
	t.Helper()

	dir := filepath.Join(t.TempDir(), "Application Support", "spot-go")
	oldPath, oldConfig, oldLibrary, oldLock, oldSettings := Path, configFile, LibraryFile, lockFile, AppSettings
	Path = dir
	configFile = filepath.Join(dir, "settings.json")
	LibraryFile = filepath.Join(dir, "library.json")
	lockFile = filepath.Join(dir, "settings.lock")
	t.Cleanup(func() {
		Path, configFile, LibraryFile, lockFile, AppSettings = oldPath, oldConfig, oldLibrary, oldLock, oldSettings
	})
	return dir
}

// writeOld writes settings.json and its folder as spot-go did before,
// readable by every user.
func writeOld(t *testing.T, content string) {
	t.Helper()

	if err := os.MkdirAll(Path, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configFile, []byte(content), 0755); err != nil {
		t.Fatal(err)
	}
	// os.MkdirAll and os.WriteFile leave out what the umask takes away.
	for _, name := range []string{Path, configFile} {
		if err := os.Chmod(name, 0755); err != nil {
			t.Fatal(err)
		}
	}
}

func checkPerm(t *testing.T, name string, want os.FileMode) {
	t.Helper()

	info, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != want {
		t.Fatalf("%s mode = %o, want %o", filepath.Base(name), perm, want)
	}
}

func savedToken(t *testing.T) string {
	t.Helper()

	b, err := os.ReadFile(configFile)
	if err != nil {
		t.Fatal(err)
	}
	return tokenIn(t, b)
}

func tokenIn(t *testing.T, b []byte) string {
	t.Helper()

	var s *Settings
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatalf("settings.json = %s: %v", b, err)
	}
	return accessToken(s)
}

func accessToken(s *Settings) string {
	if s == nil || s.Auth == nil || s.Auth.Token == nil {
		return ""
	}
	return s.Auth.Token.AccessToken
}

func TestLoadMakesPrivateFiles(t *testing.T) {
	dir := useTempFolder(t)

	if err := Load(); err != nil {
		t.Fatalf("Load() = %v", err)
	}
	checkPerm(t, dir, 0700)
	checkPerm(t, configFile, 0600)

	if err := SaveAuth(&oauth2.Token{AccessToken: "new"}, []string{"scope"}, "client"); err != nil {
		t.Fatalf("SaveAuth() = %v", err)
	}
	checkPerm(t, configFile, 0600)
	if got := savedToken(t); got != "new" {
		t.Fatalf("saved token = %q, want new", got)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "settings.json" {
		t.Fatalf("config dir has %v, want only settings.json", entries)
	}
}

func TestLoadProtectsOldFiles(t *testing.T) {
	tests := []struct {
		name      string
		content   string
		wantToken string
	}{
		{name: "login", content: `{"auth":{"oauth2Token":{"access_token":"old"},"scopes":["scope"]}}`, wantToken: "old"},
		{name: "invalid json", content: `{"auth":`, wantToken: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useTempFolder(t)
			writeOld(t, tt.content)

			if err := Load(); err != nil {
				t.Fatalf("Load() = %v", err)
			}
			checkPerm(t, Path, 0700)
			checkPerm(t, configFile, 0600)

			if got := savedToken(t); got != tt.wantToken {
				t.Fatalf("saved token = %q, want %q", got, tt.wantToken)
			}
			if got := accessToken(AppSettings); got != tt.wantToken {
				t.Fatalf("loaded token = %q, want %q", got, tt.wantToken)
			}
		})
	}
}

func TestSaveTokenWritesNewFile(t *testing.T) {
	useTempFolder(t)
	writeOld(t, `{"auth":{"oauth2Token":{"access_token":"old"},"scopes":["scope"]}}`)
	// Another user opened settings.json while spot-go left it readable.
	opened, err := os.Open(configFile)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()

	if err := Load(); err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if err := SaveToken(&oauth2.Token{AccessToken: "new"}); err != nil {
		t.Fatalf("SaveToken() = %v", err)
	}
	checkPerm(t, configFile, 0600)
	if got := savedToken(t); got != "new" {
		t.Fatalf("saved token = %q, want new", got)
	}

	b, err := io.ReadAll(opened)
	if err != nil {
		t.Fatal(err)
	}
	if got := tokenIn(t, b); got != "old" {
		t.Fatalf("token in the settings.json opened before = %q, want old", got)
	}
}

func TestSavedAuthReadsWhatAnotherRunSaved(t *testing.T) {
	useTempFolder(t)
	writeOld(t, `{"auth":{"oauth2Token":{"access_token":"old","refresh_token":"r0"},"scopes":["scope"],"clientID":"app"}}`)
	if err := Load(); err != nil {
		t.Fatalf("Load() = %v", err)
	}
	// Another run of spot-go refreshed the token.
	other := `{"auth":{"oauth2Token":{"access_token":"new","refresh_token":"r1"},"scopes":["scope"],"clientID":"app"}}`
	if err := os.WriteFile(configFile, []byte(other), 0600); err != nil {
		t.Fatal(err)
	}

	a, err := SavedAuth()
	if err != nil || a == nil || a.Token.AccessToken != "new" || a.Token.RefreshToken != "r1" || a.ClientID != "app" {
		t.Fatalf("SavedAuth() = %+v, %v, want the new token", a, err)
	}
	if got := accessToken(AppSettings); got != "old" {
		t.Fatalf("loaded token = %q, want old until UseToken", got)
	}
	UseToken(&oauth2.Token{AccessToken: "taken", RefreshToken: "r1"})
	if got := accessToken(AppSettings); got != "taken" {
		t.Fatalf("loaded token = %q, want taken", got)
	}
	// UseToken doesn't save the token.
	if got, err := os.ReadFile(configFile); err != nil || string(got) != other {
		t.Fatalf("settings.json = %s, %v, want what the other run saved", got, err)
	}
}

func TestSavedAuthWithoutLogin(t *testing.T) {
	useTempFolder(t)
	if a, err := SavedAuth(); err == nil {
		t.Fatalf("SavedAuth() = %+v with no settings file, want an error", a)
	}
	writeOld(t, `{}`)
	if a, err := SavedAuth(); err != nil || a != nil {
		t.Fatalf("SavedAuth() = %+v, %v, want no login", a, err)
	}
}

func TestLockLoginLetsOneRunRefreshAtATime(t *testing.T) {
	dir := useTempFolder(t)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}

	unlock, err := LockLogin(context.Background(), time.Second)
	if err != nil {
		t.Fatalf("LockLogin() = %v", err)
	}
	checkPerm(t, lockFile, 0600)
	// Another run, which opens the lock file on its own.
	if _, err := LockLogin(context.Background(), 50*time.Millisecond); !errors.Is(err, ErrLoginLocked) {
		t.Fatalf("LockLogin() while locked = %v, want ErrLoginLocked", err)
	}

	locked := make(chan error, 1)
	go func() {
		unlock, err := LockLogin(context.Background(), 5*time.Second)
		if err == nil {
			unlock()
		}
		locked <- err
	}()
	time.Sleep(50 * time.Millisecond)
	unlock()
	if err := <-locked; err != nil {
		t.Fatalf("LockLogin() after the unlock = %v", err)
	}
}

func TestLockLoginStopsWaitingWhenItsContextEnds(t *testing.T) {
	dir := useTempFolder(t)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	unlock, err := LockLogin(context.Background(), time.Second)
	if err != nil {
		t.Fatalf("LockLogin() = %v", err)
	}
	defer unlock()

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	start := time.Now()
	if _, err := LockLogin(ctx, time.Minute); !errors.Is(err, context.Canceled) {
		t.Fatalf("LockLogin() = %v, want context.Canceled", err)
	}
	if waited := time.Since(start); waited > 10*time.Second {
		t.Fatalf("LockLogin() waited %v after its context ended", waited)
	}
}

func TestReadLoadsTheSettingsSaved(t *testing.T) {
	useTempFolder(t)
	saved := `{"auth":{"oauth2Token":{"access_token":"a0","refresh_token":"r0"},"scopes":["scope"],"clientID":"app"}}`
	writeOld(t, saved)
	before, err := os.Stat(configFile)
	if err != nil {
		t.Fatal(err)
	}

	if err := Read(); err != nil {
		t.Fatalf("Read() = %v", err)
	}
	if got := accessToken(AppSettings); got != "a0" || AppSettings.Auth.ClientID != "app" || Hostname == "" {
		t.Fatalf("Read() loaded %+v on %q, want the login saved", AppSettings.Auth, Hostname)
	}
	// Unlike Load, it leaves the file as it was, even readable by all.
	if got, err := os.ReadFile(configFile); err != nil || string(got) != saved {
		t.Fatalf("settings.json = %s, %v, want it unchanged", got, err)
	}
	checkPerm(t, configFile, before.Mode().Perm())
}

func TestReadMakesNothing(t *testing.T) {
	cases := map[string]*string{
		"no settings file": nil,
		"not json":         ptr("not json"),
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			dir := useTempFolder(t)
			if content != nil {
				writeOld(t, *content)
			}

			if err := Read(); !errors.Is(err, ErrNoSettings) {
				t.Fatalf("Read() = %v, want ErrNoSettings", err)
			}
			if content == nil {
				if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("Read() made the config folder: %v", err)
				}
				return
			}
			if got, err := os.ReadFile(configFile); err != nil || string(got) != *content {
				t.Fatalf("settings.json = %q, %v, want it unchanged", got, err)
			}
		})
	}
}

func ptr(s string) *string { return &s }
