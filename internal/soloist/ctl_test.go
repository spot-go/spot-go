package soloist

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestControlRunsSoloistCtl(t *testing.T) {
	dir := useTempFolder(t)
	calls := filepath.Join(dir, "calls")
	writeScript(t, binaryFile, fakeScript(time.Now(), `echo "$@" >> "`+calls+`"`))

	c := Control{}
	for _, err := range []error{
		c.SetShuffle(context.Background(), true),
		c.SetShuffle(context.Background(), false),
		c.SetRepeat(context.Background(), "context"),
		c.SetRepeat(context.Background(), "off"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}

	b, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	prefix := "ctl --data-dir " + dataDir + " "
	want := prefix + "shuffle on\n" + prefix + "shuffle off\n" + prefix + "repeat context\n" + prefix + "repeat off\n"
	if got := string(b); got != want {
		t.Fatalf("calls =\n%s\nwant\n%s", got, want)
	}
}

func TestControlErrors(t *testing.T) {
	useTempFolder(t)

	for _, tt := range []struct {
		name   string
		daemon string
		want   string
	}{
		{"message", "echo connecting... >&2\necho 'Spotify Soloist is not running with --ws' >&2\nexit 2", "Spotify Soloist is not running with --ws"},
		{"message on standard output", "echo connecting... >&2\nsleep 0.1\necho 'Error: Spotify Soloist is not running with --ws'\nexit 2", "Spotify Soloist is not running with --ws"},
		{"message before a line of macOS", "echo 'Error: no answer' >&2\nsleep 0.1\necho 'spot-go(42) MallocStackLogging: noise' >&2\nexit 3", "no answer"},
		{"silent", "exit 3", "soloist ctl failed: exit status 3"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			writeScript(t, binaryFile, fakeScript(time.Now(), tt.daemon))

			err := Control{}.SetRepeat(context.Background(), "track")
			if err == nil || err.Error() != tt.want {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestControlStopsWithItsContext(t *testing.T) {
	useTempFolder(t)
	writeScript(t, binaryFile, fakeScript(time.Now(), "sleep 5"))

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := Control{}.SetShuffle(ctx, true)

	if err != context.DeadlineExceeded {
		t.Fatalf("err = %v, want %v", err, context.DeadlineExceeded)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("SetShuffle took %v, want it to stop with its context", elapsed)
	}
}

func TestDaemonListensForLocalControlOnly(t *testing.T) {
	useTempFolder(t)

	args := strings.Join(daemonArgs("key"), " ")
	if !strings.Contains(args, "--ws 127.0.0.1:0") {
		t.Fatalf("daemon args = %q, want the WebSocket API on 127.0.0.1 only", args)
	}
}

func TestControlPlaysAndPauses(t *testing.T) {
	dir := useTempFolder(t)
	calls := filepath.Join(dir, "calls")
	writeScript(t, binaryFile, fakeScript(time.Now(), `echo "$@" >> "`+calls+`"`))

	c := Control{}
	for _, err := range []error{c.Play(context.Background()), c.Pause(context.Background())} {
		if err != nil {
			t.Fatal(err)
		}
	}

	b, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	prefix := "ctl --data-dir " + dataDir + " "
	if got, want := string(b), prefix+"play\n"+prefix+"pause\n"; got != want {
		t.Fatalf("calls =\n%s\nwant\n%s", got, want)
	}
}

// startWithCtl starts a Soloist, as spot-go does, whose ctl runs ctl, and
// returns the file where ctl writes its arguments.
func startWithCtl(t *testing.T, ctl string) string {
	t.Helper()

	calls := filepath.Join(t.TempDir(), "calls")
	countingScript(t, `if [ "$1" = "ctl" ]; then
  echo "$@" >> "`+calls+`"
  `+ctl+`
  exit
fi
`+loggedInDaemon)
	if resp := Login(nil); resp.Err != nil {
		t.Fatalf("Login() = %v", resp.Err)
	}
	// As for the commands, from another run of spot-go than the one that
	// started Soloist.
	Detach()
	return calls
}

func TestStateAsksSoloist(t *testing.T) {
	for _, tt := range []struct {
		name    string
		ctl     string
		want    State
		playing bool
	}{
		{
			"playing",
			`echo '{"type":"playback_state","status":"playing","item":{"uri":"spotify:track:t"},"is_active":true,"volume":55}'`,
			State{Active: true, Status: Playing}, true,
		},
		{"buffering", `echo '{"status":"buffering","is_active":true}'`, State{Active: true, Status: Buffering}, true},
		{"pretty-printed", `printf '{\n  "type": "playback_state",\n  "status": "paused",\n  "is_active": true\n}\n'`, State{Active: true, Status: Paused}, false},
		{"paused", `echo '{"status":"paused","is_active":true}'`, State{Active: true, Status: Paused}, false},
		{"idle", `echo '{"status":"idle","is_active":false}'`, State{Status: Idle}, false},
		{"after a line on standard error", `echo 'spot-go(42) MallocStackLogging: noise' >&2
  echo '{"status":"paused","is_active":false}'`, State{Status: Paused}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			useTempFolder(t)
			calls := startWithCtl(t, tt.ctl)

			got, err := Control{}.State(context.Background())
			if err != nil || got != tt.want || got.Playing() != tt.playing {
				t.Fatalf("State() = %+v (playing %t), %v, want %+v (playing %t)", got, got.Playing(), err, tt.want, tt.playing)
			}
			b, err := os.ReadFile(calls)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := string(b), "ctl --data-dir "+dataDir+" now --json\n"; got != want {
				t.Fatalf("calls = %q, want %q", got, want)
			}
		})
	}
}

func TestStateErrors(t *testing.T) {
	for _, tt := range []struct {
		name string
		ctl  string
		want string
	}{
		{"not logged in", "echo 'Error: command requires authentication' >&2\n  exit 3", "command requires authentication"},
		{"not JSON", "echo nothing", "soloist ctl now: invalid character"},
		{"no status", `echo '{"is_active":true}'`, `soloist ctl now: unknown status ""`},
		{"unknown status", `echo '{"status":"stopped","is_active":true}'`, `soloist ctl now: unknown status "stopped"`},
		{"only noise", "echo 'spot-go(42) MallocStackLogging: noise' >&2\n  exit 2", "soloist ctl failed: exit status 2"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			useTempFolder(t)
			startWithCtl(t, tt.ctl)

			_, err := Control{}.State(context.Background())
			if err == nil || !strings.HasPrefix(err.Error(), tt.want) || errors.Is(err, ErrNotRunning) {
				t.Fatalf("State() = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestStateWithoutSoloist(t *testing.T) {
	dir := useTempFolder(t)
	calls := filepath.Join(dir, "calls")
	writeScript(t, binaryFile, fakeScript(time.Now(), `echo "$@" >> "`+calls+`"`))

	if _, err := (Control{}).State(context.Background()); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("State() = %v, want %v", err, ErrNotRunning)
	}
	if _, err := os.Stat(calls); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("State() ran soloist ctl with no Soloist running: %v", err)
	}
}

func TestDeviceIDOfTheSoloistAnotherRunStarted(t *testing.T) {
	useTempFolder(t)
	startWithCtl(t, "exit 0")
	// A device ID in the data folder too, which the log's comes before.
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, ".device_id"), []byte("saved\n"), 0600); err != nil {
		t.Fatal(err)
	}

	// The run that started Soloist left it, as for the commands, which
	// find it from another run of spot-go.
	if id := DeviceID(); id != "84680ce4-e21b-44ea-96eb-921b6f18fc63" {
		t.Fatalf("DeviceID() = %q, want the one in the log of Soloist", id)
	}
	// As the player, the last device ID Soloist logged counts.
	log, err := os.OpenFile(logFile, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = log.WriteString("2026-11-07 16:56:00.000: ready, device_name=spot-go@host device_id=621d8765-e503-4833-bbac-3795c43ae65f\n")
	log.Close()
	if err != nil {
		t.Fatal(err)
	}
	if id := DeviceID(); id != "621d8765-e503-4833-bbac-3795c43ae65f" {
		t.Fatalf("DeviceID() = %q, want the last one in the log of Soloist", id)
	}

	if err := os.WriteFile(logFile, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if id := DeviceID(); id != "saved" {
		t.Fatalf("DeviceID() = %q with no device in the log, want the one in the data folder", id)
	}
}
