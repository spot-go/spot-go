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

func TestLaunchStartsSoloist(t *testing.T) {
	useTempFolder(t)
	launchScript(t, `
echo "2026-11-07 16:55:43.837: ready, device_name=spot-go@host device_id=84680ce4-e21b-44ea-96eb-921b6f18fc63"
echo "2026-11-07 16:55:43.837: restoring session"
echo "2026-11-07 16:55:44.529: logged in as me"
while true; do sleep 1; done
`)

	id, err := Launch(context.Background())
	if err != nil || id != "84680ce4-e21b-44ea-96eb-921b6f18fc63" {
		t.Fatalf("Launch() = %q, %v", id, err)
	}
	if _, ok := LeftRunning(); !ok {
		t.Fatal("LeftRunning() found no Soloist once Launch started one")
	}
	if err := Err(); err != nil {
		t.Fatalf("Err() once Launch started Soloist = %v", err)
	}
}

func TestLaunchWithoutSetup(t *testing.T) {
	useTempFolder(t)

	if _, err := Launch(context.Background()); !errors.Is(err, ErrNotSetUp) {
		t.Fatalf("Launch() without a key = %v, want %v", err, ErrNotSetUp)
	}
	if err := SaveAPIKey("key"); err != nil {
		t.Fatal(err)
	}
	if _, err := Launch(context.Background()); !errors.Is(err, ErrNotSetUp) {
		t.Fatalf("Launch() without a binary = %v, want %v", err, ErrNotSetUp)
	}
	pidOut := filepath.Join(t.TempDir(), "pid")
	writeScript(t, binaryFile, fakeScript(time.Now().Add(-buildLifetime-time.Hour), `echo $$ > "`+pidOut+`"
exec sleep 60
`))
	if _, err := Launch(context.Background()); !errors.Is(err, ErrExpired) {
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

			id, err := Launch(context.Background())
			if err == nil || tt.want != nil && !errors.Is(err, tt.want) {
				t.Fatalf("Launch() = %q, %v, want %v", id, err, tt.want)
			}
			wantStopped(t, pidOut)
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
	if _, err := Launch(context.Background()); !errors.Is(err, ErrNeedsPairing) {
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
		if _, err := Launch(ctx); !errors.Is(err, context.Canceled) {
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
		if _, err := Launch(ctx); !errors.Is(err, context.Canceled) {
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
