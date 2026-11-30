package soloist

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/spot-go/spot-go/internal/command"
	"github.com/spot-go/spot-go/internal/path"
)

const (
	// loggingIn is a Soloist that logs in, as spot-go set it up, and
	// keeps the command line Soloist started with, which LeftRunning
	// checks.
	loggingIn = `
echo "2026-11-07 16:55:43.837: ready, device_name=spot-go@host device_id=84680ce4-e21b-44ea-96eb-921b6f18fc63"
echo "2026-11-07 16:55:43.837: restoring session"
echo "2026-11-07 16:55:44.529: logged in as me"
while true; do sleep 1; done
`
	launchedID = "84680ce4-e21b-44ea-96eb-921b6f18fc63"
)

// launchScript is a Soloist that writes its process ID to the file it
// returns, and then runs daemon.
func launchScript(t *testing.T, daemon string) string {
	t.Helper()

	pidOut := filepath.Join(t.TempDir(), "pid")
	writeScript(t, binaryFile, fakeScript(time.Now(), `echo $$ > "`+pidOut+`"
`+daemon))
	if err := SaveAPIKey("key"); err != nil {
		t.Fatal(err)
	}
	return pidOut
}

// wantStopped fails t unless the Soloist that wrote its process ID to
// pidOut, if it started, no longer runs, and spot-go forgot it.
func wantStopped(t *testing.T, pidOut string) {
	t.Helper()

	if b, err := os.ReadFile(pidOut); err == nil {
		pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil {
			t.Fatal(err)
		}
		if command.Running(pid) {
			t.Errorf("Soloist %d still runs", pid)
		}
	}
	if pid, ok := LeftRunning(); ok {
		t.Errorf("LeftRunning() = %d, want none", pid)
	}
	if err := Err(); !errors.Is(err, ErrStopped) {
		t.Errorf("Err() = %v, want %v", err, ErrStopped)
	}
}

// wantLocked fails t unless another run of spot-go would wait to start
// Soloist.
func wantLocked(t *testing.T, locked bool) {
	t.Helper()

	unlock, err := path.Lock(context.Background(), startLock, 20*time.Millisecond)
	if err == nil {
		unlock()
	}
	if got := errors.Is(err, path.ErrLocked); got != locked {
		t.Errorf("the start of Soloist locked: %t (%v), want %t", got, err, locked)
	}
}

func TestLaunchStartsSoloist(t *testing.T) {
	useTempFolder(t)
	launchScript(t, loggingIn)

	var used string
	err := Launch(context.Background(), func(id string) error {
		used = id
		// Another run of spot-go neither starts Soloist nor uses this one
		// meanwhile.
		wantLocked(t, true)
		if _, ok := LeftRunning(); !ok {
			t.Error("LeftRunning() found no Soloist as Launch used it")
		}
		return nil
	})
	if err != nil || used != launchedID {
		t.Fatalf("Launch() = %v, used %q, want %q", err, used, launchedID)
	}
	if _, ok := LeftRunning(); !ok {
		t.Fatal("LeftRunning() found no Soloist once Launch started one")
	}
	if err := Err(); err != nil {
		t.Fatalf("Err() once Launch started Soloist = %v", err)
	}
	wantLocked(t, false)
}

func TestLaunchStopsSoloistWhenUseFails(t *testing.T) {
	useTempFolder(t)
	pidOut := launchScript(t, loggingIn)

	failed := errors.New("Spotify doesn't list it")
	if err := Launch(context.Background(), func(string) error { return failed }); !errors.Is(err, failed) {
		t.Fatalf("Launch() = %v, want %v", err, failed)
	}
	wantStopped(t, pidOut)
	wantLocked(t, false)
}

func TestLaunchLeavesASoloistAnotherRunStarted(t *testing.T) {
	useTempFolder(t)
	pidOut := launchScript(t, loggingIn)
	if resp := Login(nil); resp.Err != nil {
		t.Fatalf("Login() = %v", resp.Err)
	}
	pid, ok := LeftRunning()
	if !ok {
		t.Fatal("LeftRunning() found no Soloist once Login started one")
	}

	if err := Launch(context.Background(), func(string) error {
		t.Error("Launch() used a Soloist it didn't start")
		return nil
	}); !errors.Is(err, ErrRunning) {
		t.Fatalf("Launch() = %v, want %v", err, ErrRunning)
	}
	if left, ok := LeftRunning(); !ok || left != pid {
		t.Fatalf("LeftRunning() = %d, %t, want %d, which Launch left alone", left, ok, pid)
	}
	if b, err := os.ReadFile(pidOut); err != nil || strings.TrimSpace(string(b)) != strconv.Itoa(pid) {
		t.Fatalf("Launch() started Soloist again: %q, %v", b, err)
	}
}

func TestLaunchWaitsForAnotherRunStartingSoloist(t *testing.T) {
	useTempFolder(t)
	pidOut := launchScript(t, loggingIn)
	// Another run of spot-go, such as another play, starts Soloist.
	unlock, err := path.Lock(context.Background(), startLock, time.Second)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := Launch(ctx, func(string) error { return nil }); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Launch() while another run starts Soloist = %v, want %v", err, context.DeadlineExceeded)
	}
	if _, err := os.Stat(pidOut); err == nil {
		t.Fatal("Launch() started Soloist while another run started one")
	}

	unlock()
	if err := Launch(context.Background(), func(string) error { return nil }); err != nil {
		t.Fatalf("Launch() once the other run started Soloist = %v", err)
	}
}

func TestResumeWaitsForACommandStartingSoloist(t *testing.T) {
	useTempFolder(t)
	pidOut := launchScript(t, loggingIn)

	resumed := make(chan LoginResponse, 1)
	err := Launch(context.Background(), func(string) error {
		go func() { resumed <- Resume(nil) }()
		select {
		case resp := <-resumed:
			t.Errorf("Resume() = %v while a command started Soloist, want it to wait", resp.Err)
		case <-time.After(200 * time.Millisecond):
		}
		// The command leaves Soloist playing, as play does.
		if Detach() == 0 {
			t.Error("Detach() left no Soloist playing")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Launch() = %v", err)
	}

	select {
	case resp := <-resumed:
		if resp.Err != nil {
			t.Fatalf("Resume() = %v", resp.Err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Resume() didn't return once the command started Soloist")
	}
	if !Adopted() {
		t.Fatal("Resume() started another Soloist, want the one the command left playing")
	}
	b, err := os.ReadFile(pidOut)
	if err != nil {
		t.Fatal(err)
	}
	if left, ok := LeftRunning(); !ok || strconv.Itoa(left) != strings.TrimSpace(string(b)) {
		t.Fatalf("LeftRunning() = %d, %t, want the Soloist %s the command started", left, ok, b)
	}
}

func TestLaunchWithoutSetup(t *testing.T) {
	useTempFolder(t)
	use := func(string) error {
		t.Error("Launch() used Soloist without a setup")
		return nil
	}

	if err := Launch(context.Background(), use); !errors.Is(err, ErrNotSetUp) {
		t.Fatalf("Launch() without a key = %v, want %v", err, ErrNotSetUp)
	}
	if err := SaveAPIKey("key"); err != nil {
		t.Fatal(err)
	}
	if err := Launch(context.Background(), use); !errors.Is(err, ErrNotSetUp) {
		t.Fatalf("Launch() without a binary = %v, want %v", err, ErrNotSetUp)
	}
	pidOut := filepath.Join(t.TempDir(), "pid")
	writeScript(t, binaryFile, fakeScript(time.Now().Add(-buildLifetime-time.Hour), `echo $$ > "`+pidOut+`"
exec sleep 60
`))
	if err := Launch(context.Background(), use); !errors.Is(err, ErrExpired) {
		t.Fatalf("Launch() with an expired build = %v, want %v", err, ErrExpired)
	}
	wantStopped(t, pidOut)
}

func TestLaunchFails(t *testing.T) {
	for _, tt := range []struct {
		name   string
		daemon string
		want   error
	}{
		{"refused key", `echo "2026-11-07 16:55:43.837: login failed"
exec sleep 60
`, ErrInvalidAPIKey},
		{"no device ID", `echo "2026-11-07 16:55:44.529: logged in as me"
exec sleep 60
`, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			useTempFolder(t)
			pidOut := launchScript(t, tt.daemon)

			err := Launch(context.Background(), func(string) error {
				t.Error("Launch() used a Soloist that failed")
				return nil
			})
			if err == nil || tt.want != nil && !errors.Is(err, tt.want) {
				t.Fatalf("Launch() = %v, want %v", err, tt.want)
			}
			wantStopped(t, pidOut)
			wantLocked(t, false)
		})
	}
}

func TestLaunchStopsSoloistWaitingToBeConnected(t *testing.T) {
	useTempFolder(t)
	pidOut := launchScript(t, `
echo "2026-11-07 16:55:52.825: ready, device_name=spot-go@host device_id=621d8765-e503-4833-bbac-3795c43ae65f"
echo '2026-11-07 16:55:52.825: waiting for login — connect to "spot-go@host" from your Spotify app'
exec sleep 60
`)

	start := time.Now()
	if err := Launch(context.Background(), func(string) error { return nil }); !errors.Is(err, ErrNeedsPairing) {
		t.Fatalf("Launch() = %v, want %v", err, ErrNeedsPairing)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("Launch() took %v, want it not to wait for the pairing", elapsed)
	}
	wantStopped(t, pidOut)
}

func TestLaunchStopsSoloistOnceTheContextEnds(t *testing.T) {
	daemon := `
echo "2026-11-07 16:55:52.825: ready, device_name=spot-go@host device_id=621d8765-e503-4833-bbac-3795c43ae65f"
echo "2026-11-07 16:55:52.825: restoring session"
exec sleep 60
`
	use := func(string) error {
		return errors.New("Launch() used a Soloist that never logged in")
	}

	t.Run("as Soloist logs in", func(t *testing.T) {
		useTempFolder(t)
		pidOut := launchScript(t, daemon)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() {
			for {
				if _, err := os.Stat(pidOut); err == nil {
					cancel()
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
		}()

		start := time.Now()
		if err := Launch(ctx, use); !errors.Is(err, context.Canceled) {
			t.Fatalf("Launch() = %v, want %v", err, context.Canceled)
		}
		if elapsed := time.Since(start); elapsed > 3*time.Second {
			t.Errorf("Launch() took %v, want it to end with its context", elapsed)
		}
		wantStopped(t, pidOut)
	})

	t.Run("before", func(t *testing.T) {
		useTempFolder(t)
		pidOut := launchScript(t, daemon)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		start := time.Now()
		if err := Launch(ctx, use); !errors.Is(err, context.Canceled) {
			t.Fatalf("Launch() = %v, want %v", err, context.Canceled)
		}
		if elapsed := time.Since(start); elapsed > 3*time.Second {
			t.Errorf("Launch() took %v, want it to end with its context", elapsed)
		}
		if _, err := os.Stat(pidOut); err == nil {
			t.Error("Launch() started Soloist once its context ended")
		}
		wantStopped(t, pidOut)
	})
}

func TestWaitStartWaitsForACommandStartingSoloist(t *testing.T) {
	useTempFolder(t)
	if err := WaitStart(context.Background()); err != nil {
		t.Fatalf("WaitStart() with no start going on = %v", err)
	}

	// Another run of spot-go, such as a play a moment before, starts
	// Soloist.
	unlock, err := path.Lock(context.Background(), startLock, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := WaitStart(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("WaitStart() while another run starts Soloist = %v, want %v", err, context.DeadlineExceeded)
	}

	waited := make(chan error, 1)
	go func() { waited <- WaitStart(context.Background()) }()
	time.Sleep(50 * time.Millisecond)
	unlock()
	select {
	case err := <-waited:
		if err != nil {
			t.Fatalf("WaitStart() once the other run was done = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("WaitStart() didn't return once the other run was done")
	}
	// It leaves the start unlocked.
	wantLocked(t, false)
}

func TestWaitStartWithoutSetup(t *testing.T) {
	dir := useTempFolder(t)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}

	if err := WaitStart(context.Background()); err != nil {
		t.Fatalf("WaitStart() without Soloist's folder = %v", err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("WaitStart() made Soloist's folder: %v", err)
	}
}
