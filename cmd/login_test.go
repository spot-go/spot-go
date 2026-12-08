package cmd

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/spot-go/spot-go/internal/config"
	"github.com/spot-go/spot-go/internal/soloist"
	"github.com/spot-go/spot-go/internal/spotify"
)

// ignoredAtStart are the signals the tests started out ignoring, as when a
// shell starts them in the background. interruptible leaves those alone, as
// it should, and so would the spot-go a test starts, so the tests that send
// them skip. It is read before any test catches a signal, which would
// change what signal.Ignored reports.
var ignoredAtStart = func() map[os.Signal]bool {
	ignored := map[os.Signal]bool{}
	for _, s := range interruptSignals {
		ignored[s] = signal.Ignored(s)
	}
	return ignored
}()

func skipIgnored(t *testing.T, sig os.Signal) {
	t.Helper()
	if ignoredAtStart[sig] {
		t.Skipf("the tests started out ignoring %v", sig)
	}
}

// interrupt sends sig to spot-go, and waits for ctx to end, as a refresh of
// the token would go on meanwhile.
func interrupt(t *testing.T, ctx context.Context, sig syscall.Signal) error {
	t.Helper()

	if err := syscall.Kill(os.Getpid(), sig); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
		return nil
	case <-time.After(5 * time.Second):
		return errors.New("the signal didn't end the context")
	}
}

// rerun runs the test name again, in a spot-go of its own, with the
// variable env set to 1 and a config folder of its own, and returns what
// that spot-go wrote and how it ended.
func rerun(t *testing.T, name, env string) ([]byte, error) {
	t.Helper()
	return rerunIn(t, t.TempDir(), name, env)
}

// rerunIn is rerun with dir as the home folder, config folder and cache
// folder.
func rerunIn(t *testing.T, dir, name, env string) ([]byte, error) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+name+"$")
	c.Env = append(os.Environ(), env+"=1", "XDG_CONFIG_HOME="+dir, "XDG_CACHE_HOME="+dir, "HOME="+dir)
	out, err := c.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("%s didn't end within 10s:\n%s", name, out)
	}
	return out, err
}

// wantDeathBy fails the test unless err says that sig ended the spot-go
// rerun started, as a shell checks to stop a loop.
func wantDeathBy(t *testing.T, out []byte, err error, sig syscall.Signal) {
	t.Helper()

	var exit *exec.ExitError
	if errors.As(err, &exit) {
		status, ok := exit.Sys().(syscall.WaitStatus)
		if ok && status.Signaled() && status.Signal() == sig {
			return
		}
	}
	t.Fatalf("spot-go ended with %v, want %v:\n%s", err, sig, out)
}

func TestInterruptibleEndsItsContextAndWaitsForTheWork(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
		t.Run(sig.String(), func(t *testing.T) {
			skipIgnored(t, sig)
			finished := false
			errDone := errors.New("done")

			got, err := interruptible(context.Background(), func(ctx context.Context) error {
				if err := interrupt(t, ctx, sig); err != nil {
					return err
				}
				time.Sleep(20 * time.Millisecond)
				finished = true
				return errDone
			})

			if got != sig || !errors.Is(err, errDone) || !finished {
				t.Fatalf("interruptible() = %v, %v, finished %v, want %v once the work finished", got, err, finished, sig)
			}
		})
	}
}

func TestInterruptibleWithoutSignal(t *testing.T) {
	got, err := interruptible(context.Background(), func(ctx context.Context) error {
		if ctx.Err() != nil {
			t.Error("the context ended with no signal")
		}
		return nil
	})
	if got != nil || err != nil {
		t.Fatalf("interruptible() = %v, %v, want no signal", got, err)
	}
}

// nohupEnv runs the test as the spot-go nohup started, in
// TestInterruptibleLeavesIgnoredSignalsIgnored.
const nohupEnv = "SPOT_GO_TEST_NOHUP"

func TestInterruptibleLeavesIgnoredSignalsIgnored(t *testing.T) {
	if os.Getenv(nohupEnv) != "1" {
		// In a spot-go of its own: signal.Reset doesn't undo signal.Ignore,
		// so SIGHUP would stay ignored for the tests that follow.
		if out, err := rerun(t, "TestInterruptibleLeavesIgnoredSignalsIgnored", nohupEnv); err != nil {
			t.Fatalf("%v:\n%s", err, out)
		}
		return
	}

	// As nohup starts spot-go.
	signal.Ignore(syscall.SIGHUP)
	got, err := interruptible(context.Background(), func(ctx context.Context) error {
		if err := syscall.Kill(os.Getpid(), syscall.SIGHUP); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return errors.New("an ignored SIGHUP ended the context")
		case <-time.After(100 * time.Millisecond):
			return nil
		}
	})
	if got != nil || err != nil {
		t.Fatalf("interruptible() = %v, %v, want SIGHUP ignored", got, err)
	}
}

// commandEnv has the command a test runs again in a spot-go of its own, as
// with rerun.
const commandEnv = "SPOT_GO_TEST_COMMAND"

// dieEnv runs the test as the spot-go that dies of the signal, in
// TestInterruptedCommandDiesOfTheSignal.
const dieEnv = "SPOT_GO_TEST_DIE"

func TestInterruptedCommandDiesOfTheSignal(t *testing.T) {
	if os.Getenv(dieEnv) == "1" {
		sig, _ := interruptible(context.Background(), func(ctx context.Context) error {
			return interrupt(t, ctx, syscall.SIGINT)
		})
		if sig == nil {
			os.Exit(3)
		}
		die(sig)
		os.Exit(4)
	}

	skipIgnored(t, syscall.SIGINT)
	out, err := rerun(t, "TestInterruptedCommandDiesOfTheSignal", dieEnv)
	wantDeathBy(t, out, err, syscall.SIGINT)
}

// interruptedEnv runs the test as the spot-go command, in commandEnv, that
// ctrl+c interrupts, in TestInterruptedCommandsDieOfTheSignal.
const interruptedEnv = "SPOT_GO_TEST_INTERRUPTED"

func TestInterruptedCommandsDieOfTheSignal(t *testing.T) {
	if os.Getenv(interruptedEnv) == "1" {
		// The settings a login saved, in the config folder of the test.
		if err := config.Load(); err != nil {
			os.Exit(5)
		}
		// As when another run holds the lock of the login: only the end of
		// the context of the login ends the wait.
		spotifyLogin = func(ctx context.Context) spotify.ClientResponse {
			if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
				os.Exit(3)
			}
			<-ctx.Done()
			return spotify.ClientResponse{Err: ctx.Err()}
		}
		rootCmd.SetArgs([]string{os.Getenv(commandEnv)})
		_ = rootCmd.Execute()
		os.Exit(4)
	}

	skipIgnored(t, syscall.SIGINT)
	for _, command := range []string{"status", "play", "pause", "toggle"} {
		t.Run(command, func(t *testing.T) {
			t.Setenv(commandEnv, command)
			out, err := rerun(t, "TestInterruptedCommandsDieOfTheSignal", interruptedEnv)
			wantDeathBy(t, out, err, syscall.SIGINT)
		})
	}
}

// ownInterruptedEnv runs the test as the spot-go command, in commandEnv,
// that ctrl+c interrupts while it asks spot-go's own Soloist what it plays,
// in TestInterruptedOwnPlaybackDiesOfTheSignal.
const ownInterruptedEnv = "SPOT_GO_TEST_OWN_INTERRUPTED"

// interruptingSoloist is spot-go's own Soloist, which ctrl+c interrupts as
// it tells what it plays.
type interruptingSoloist struct{ fakeSoloist }

func (s *interruptingSoloist) State(ctx context.Context) (soloist.State, error) {
	if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
		os.Exit(3)
	}
	// As `soloist ctl` would end, of the same ctrl+c.
	<-ctx.Done()
	return soloist.State{}, ctx.Err()
}

func TestInterruptedOwnPlaybackDiesOfTheSignal(t *testing.T) {
	if os.Getenv(ownInterruptedEnv) == "1" {
		ownTimeout = 5 * time.Second
		ownSoloist = &interruptingSoloist{}
		spotifyRun = func(*cobra.Command, func(context.Context, *spotify.Client) error) error {
			// The signal didn't end the command.
			os.Exit(4)
			return nil
		}
		rootCmd.SetArgs([]string{os.Getenv(commandEnv)})
		_ = rootCmd.Execute()
		os.Exit(5)
	}

	skipIgnored(t, syscall.SIGINT)
	for _, command := range []string{"play", "pause", "toggle"} {
		t.Run(command, func(t *testing.T) {
			t.Setenv(commandEnv, command)
			out, err := rerun(t, "TestInterruptedOwnPlaybackDiesOfTheSignal", ownInterruptedEnv)
			wantDeathBy(t, out, err, syscall.SIGINT)
		})
	}
}

// loggedOutEnv runs the test as the spot-go command, in commandEnv, of
// someone who never logged in, in TestLoggedOutCommandsSaveNothing.
const loggedOutEnv = "SPOT_GO_TEST_LOGGED_OUT"

func TestLoggedOutCommandsSaveNothing(t *testing.T) {
	if os.Getenv(loggedOutEnv) == "1" {
		command := os.Getenv(commandEnv)
		rootCmd.SetArgs([]string{command})
		if err := rootCmd.Execute(); !errors.Is(err, errLoggedOut) {
			t.Fatalf("spot-go %s = %v, want %v", command, err, errLoggedOut)
		}
		return
	}

	for _, command := range []string{"status", "play", "pause", "toggle"} {
		t.Run(command, func(t *testing.T) {
			t.Setenv(commandEnv, command)
			dir := t.TempDir()
			if out, err := rerunIn(t, dir, "TestLoggedOutCommandsSaveNothing", loggedOutEnv); err != nil {
				t.Fatalf("%v:\n%s", err, out)
			}
			err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
				if err == nil && path != dir {
					err = fmt.Errorf("spot-go %s made %s", command, path)
				}
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

// timeoutEnv runs the test as the spot-go that logged in, in
// TestWithSpotifyForTimesOutOnlyWithATimeout.
const timeoutEnv = "SPOT_GO_TEST_TIMEOUT"

func TestWithSpotifyForTimesOutOnlyWithATimeout(t *testing.T) {
	if os.Getenv(timeoutEnv) == "1" {
		// The settings a login saved, in the config folder of the test.
		if err := config.Load(); err != nil {
			t.Fatal(err)
		}
		spotifyLogin = func(context.Context) spotify.ClientResponse {
			return spotify.ClientResponse{Client: spotify.NewClient(nil)}
		}
		for _, timeout := range []time.Duration{0, requestTimeout} {
			cmd := &cobra.Command{}
			cmd.SetContext(context.Background())
			err := withSpotifyFor(cmd, timeout, func(ctx context.Context, _ *spotify.Client) error {
				deadline, ok := ctx.Deadline()
				switch {
				case timeout == 0 && ok:
					t.Errorf("withSpotifyFor(0) ends its context at %v, want only with a signal", deadline)
				case timeout > 0 && (!ok || time.Until(deadline) > timeout):
					t.Errorf("withSpotifyFor(%v) ends its context at %v (%t), want within %v", timeout, deadline, ok, timeout)
				}
				return nil
			})
			if err != nil {
				t.Errorf("withSpotifyFor(%v) = %v", timeout, err)
			}
		}
		return
	}

	if out, err := rerunIn(t, t.TempDir(), "TestWithSpotifyForTimesOutOnlyWithATimeout", timeoutEnv); err != nil {
		t.Fatalf("%v:\n%s", err, out)
	}
}
