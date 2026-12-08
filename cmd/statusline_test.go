package cmd

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/spot-go/spot-go/internal/path"
	"github.com/spot-go/spot-go/internal/soloist"
	"github.com/spot-go/spot-go/internal/spotify"
)

// statuslineHarness is statusline at now, which the test moves, with the
// answers it keeps in a folder of the test. refreshes is how many times it
// started statusline --refresh in the background.
type statuslineHarness struct {
	now       time.Time
	refreshes int
}

func fakeStatusline(t *testing.T) *statuslineHarness {
	t.Helper()

	h := &statuslineHarness{now: time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)}
	oldFolder, oldNow, oldStart := statuslineFolder, statuslineNow, startStatuslineRefresh
	statuslineFolder = t.TempDir()
	statuslineNow = func() time.Time { return h.now }
	startStatuslineRefresh = func() error {
		h.refreshes++
		return nil
	}
	// The width of the terminal that runs the tests.
	t.Setenv("COLUMNS", "")
	t.Cleanup(func() {
		statuslineFolder, statuslineNow, startStatuslineRefresh = oldFolder, oldNow, oldStart
	})
	return h
}

// keep keeps the answer of Spotify statusline got age ago, and fails the
// test when it can't.
func (h *statuslineHarness) keep(t *testing.T, age time.Duration, status *statusJSON, why string) {
	t.Helper()
	if err := saveStatuslineAnswer(statuslineAnswer{At: h.now.Add(-age), Status: status, Error: why}); err != nil {
		t.Fatal(err)
	}
}

// paranoid is what Spotify plays, as status --json prints it: Paranoid, at
// progress of its 2:48.
func paranoid(playing bool, progress time.Duration) *statusJSON {
	return &statusJSON{
		Playing:              playing,
		CurrentlyPlayingType: spotify.KindTrack,
		ProgressMs:           progress.Milliseconds(),
		Device:               &statusDeviceJSON{ID: "phone", Name: "Pixel 7", Type: "Smartphone"},
		Item: &statusItemJSON{
			Type: spotify.KindTrack, URI: "spotify:track:t", Name: "Paranoid", Artists: []string{"Black Sabbath"},
			Album: "Paranoid", DurationMs: 168000,
		},
	}
}

func TestWriteStatusline(t *testing.T) {
	song := func(name string, seconds int64, artists ...string) *statusItemJSON {
		return &statusItemJSON{Type: spotify.KindTrack, Name: name, Artists: artists, DurationMs: seconds * 1000}
	}
	tests := []struct {
		name   string
		status statusJSON
		played time.Duration
		width  int
		want   string
	}{
		{"song", statusJSON{Playing: true, Item: song("Paranoid", 168, "Black Sabbath")}, time.Minute, 0,
			"🎧 ▶ Paranoid — Black Sabbath ███░░░░░░░ 1:00 / 2:48 🎧\n"},
		{"paused song of two artists", statusJSON{Item: song("Under Pressure", 240, "Queen", "David Bowie")}, 3*time.Minute + 5*time.Second, 0,
			"🎧 ⏸ Under Pressure — Queen, David Bowie ███████░░░ 3:05 / 4:00 🎧\n"},
		{"episode", statusJSON{Playing: true, Item: &statusItemJSON{Type: spotify.KindEpisode, Name: "The Episode", Artists: []string{}, Show: "The Daily", DurationMs: 7200000}},
			time.Hour + 2*time.Minute + 3*time.Second, 0, "🎧 ▶ The Episode — The Daily █████░░░░░ 1:02:03 / 2:00:00 🎧\n"},
		{"local file without artists nor duration", statusJSON{Playing: true, Item: &statusItemJSON{Type: spotify.KindTrack, Name: "Demo"}}, 5 * time.Second, 0,
			"🎧 ▶ Demo 0:05 🎧\n"},
		{"past the end", statusJSON{Playing: true, Item: song("Paranoid", 168, "Black Sabbath")}, 3 * time.Minute, 0,
			"🎧 ▶ Paranoid — Black Sabbath ██████████ 2:48 / 2:48 🎧\n"},
		{"before the start", statusJSON{Playing: true, Item: song("Paranoid", 168, "Black Sabbath")}, -time.Second, 0,
			"🎧 ▶ Paranoid — Black Sabbath ░░░░░░░░░░ 0:00 / 2:48 🎧\n"},
		{"unnamed song", statusJSON{Playing: true, Item: song(" ", 168, "Black Sabbath")}, time.Minute, 0,
			"🎧 ▶ Unknown — Black Sabbath ███░░░░░░░ 1:00 / 2:48 🎧\n"},
		{"control characters", statusJSON{Playing: true, Item: song("Iron\nMan\x1b[31m", 168, "Black\tSabbath")}, time.Minute, 0,
			"🎧 ▶ Iron Man [31m — Black Sabbath ███░░░░░░░ 1:00 / 2:48 🎧\n"},
		{"nothing plays", statusJSON{}, 0, 0, ""},
		{"nothing plays on a device", statusJSON{Device: &statusDeviceJSON{ID: "phone"}}, 0, 0, ""},
		{"ad", statusJSON{Playing: true, CurrentlyPlayingType: "ad"}, 0, 0, "🎧 ▶ An ad 🎧\n"},
		{"paused ad", statusJSON{CurrentlyPlayingType: "ad"}, 0, 0, "🎧 ⏸ An ad 🎧\n"},
		{"something unnamed", statusJSON{Playing: true, CurrentlyPlayingType: "unknown"}, 0, 0, "🎧 ▶ Unknown 🎧\n"},
		{"fits", statusJSON{Playing: true, Item: song("Paranoid", 168, "Black Sabbath")}, time.Minute, 55,
			"🎧 ▶ Paranoid — Black Sabbath ███░░░░░░░ 1:00 / 2:48 🎧\n"},
		{"shortened", statusJSON{Playing: true, Item: song("Paranoid", 168, "Black Sabbath")}, time.Minute, 40,
			"🎧 ▶ Paranoid… ███░░░░░░░ 1:00 / 2:48 🎧\n"},
		{"shortened to the least", statusJSON{Playing: true, Item: song("Paranoid", 168, "Black Sabbath")}, time.Minute, 10,
			"🎧 ▶ Paranoi… ███░░░░░░░ 1:00 / 2:48 🎧\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b bytes.Buffer
			if err := writeStatusline(&b, tt.status, tt.played, tt.width); err != nil {
				t.Fatal(err)
			}
			if got := ansi.Strip(b.String()); got != tt.want {
				t.Errorf("statusline = %q, want %q", got, tt.want)
			}
			if tt.width > 0 && ansi.StringWidth(strings.TrimSuffix(b.String(), "\n")) > max(tt.width, 31+statuslineMinColumns) {
				t.Errorf("statusline %q is wider than %d columns", b.String(), tt.width)
			}
		})
	}
}

func TestStatuslineWidth(t *testing.T) {
	tests := []struct {
		env  []string
		want int
	}{
		{nil, 0},
		{[]string{"COLUMNS=80"}, 76},
		{[]string{"COLUMNS="}, 0},
		{[]string{"COLUMNS=wide"}, 0},
		{[]string{"COLUMNS=0"}, 0},
		{[]string{"COLUMNS=-80"}, 0},
		{[]string{"COLUMNS=3"}, 1},
		{[]string{"LINES=24", "COLUMNS=80", "COLUMNS=100"}, 96},
	}
	for _, tt := range tests {
		if got := statuslineWidth(tt.env); got != tt.want {
			t.Errorf("statuslineWidth(%q) = %d, want %d", tt.env, got, tt.want)
		}
	}
}

func TestStatuslineColorsThoughNotATerminal(t *testing.T) {
	const green, grey = "\x1b[38;2;29;185;84m", "\x1b[38;2;138;138;136m"
	tests := []struct {
		name   string
		env    []string
		colors bool
	}{
		{"truecolor", []string{"TERM=xterm-256color", "COLORTERM=truecolor"}, true},
		{"ghostty", []string{"TERM=xterm-ghostty"}, true},
		{"NO_COLOR", []string{"TERM=xterm-256color", "COLORTERM=truecolor", "NO_COLOR=1"}, false},
		{"NO_COLOR=yes", []string{"TERM=xterm-256color", "COLORTERM=truecolor", "NO_COLOR=yes"}, false},
		{"no TERM", nil, false},
		{"TTY_FORCE=0", []string{"TERM=xterm-256color", "COLORTERM=truecolor", "TTY_FORCE=0"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b bytes.Buffer
			env := slices.Clip(slices.Clone(tt.env))
			if err := writeStatusline(statuslineWriter(&b, env), *paranoid(true, time.Minute), time.Minute, 0); err != nil {
				t.Fatal(err)
			}
			got := b.String()
			if colored := strings.Contains(got, green) && strings.Contains(got, grey); colored != tt.colors || !tt.colors && strings.Contains(got, "\x1b[3") {
				t.Errorf("statusline = %q, want colors: %t", got, tt.colors)
			}
			if !slices.Equal(env, tt.env) {
				t.Errorf("statusline changed the environment to %q", env)
			}
		})
	}
}

func TestStatusline(t *testing.T) {
	const line = "🎧 ▶ Paranoid — Black Sabbath ███░░░░░░░ 1:00 / 2:48 🎧\n"
	tests := []struct {
		name string
		// keep makes the test keep an answer of Spotify, age ago, unless
		// it is false.
		keep   bool
		age    time.Duration
		status *statusJSON
		why    string
		// garbage is what the test keeps in place of an answer.
		garbage string
		want    string
		wantErr string
		// wantAsks is how many times statusline asks Spotify what plays,
		// and wantRefreshes how many times it starts asking in the
		// background.
		wantAsks      int
		wantRefreshes int
	}{
		{name: "nothing kept", want: line, wantAsks: 1},
		{name: "fresh", keep: true, age: 2 * time.Second, status: paranoid(true, time.Minute),
			want: "🎧 ▶ Paranoid — Black Sabbath ███░░░░░░░ 1:02 / 2:48 🎧\n"},
		{name: "fresh pause", keep: true, age: 2 * time.Second, status: paranoid(false, time.Minute),
			want: "🎧 ⏸ Paranoid — Black Sabbath ███░░░░░░░ 1:00 / 2:48 🎧\n"},
		{name: "old", keep: true, age: 6 * time.Second, status: paranoid(true, time.Minute),
			want: "🎧 ▶ Paranoid — Black Sabbath ███░░░░░░░ 1:06 / 2:48 🎧\n", wantRefreshes: 1},
		{name: "old pause", keep: true, age: 30 * time.Second, status: paranoid(false, time.Minute),
			want: "🎧 ⏸ Paranoid — Black Sabbath ███░░░░░░░ 1:00 / 2:48 🎧\n", wantRefreshes: 1},
		{name: "ended", keep: true, age: 2 * time.Second, status: paranoid(true, 167*time.Second),
			want: "🎧 ▶ Paranoid — Black Sabbath ██████████ 2:48 / 2:48 🎧\n", wantRefreshes: 1},
		{name: "ended while paused", keep: true, age: 2 * time.Second, status: paranoid(false, 168*time.Second),
			want: "🎧 ⏸ Paranoid — Black Sabbath ██████████ 2:48 / 2:48 🎧\n"},
		{name: "nothing plays", keep: true, age: 2 * time.Second, status: &statusJSON{}},
		{name: "too old", keep: true, age: 2 * time.Minute, status: paranoid(false, 10*time.Second), want: line, wantAsks: 1},
		{name: "from the future", keep: true, age: -time.Minute, status: paranoid(false, 10*time.Second), want: line, wantAsks: 1},
		{name: "failed", keep: true, age: 2 * time.Second, why: "fail to ask Spotify what plays: Internal Server Error",
			wantErr: "fail to ask Spotify what plays: Internal Server Error"},
		{name: "failed a while ago", keep: true, age: 6 * time.Second, why: "fail to ask Spotify what plays: Internal Server Error",
			wantErr: "fail to ask Spotify what plays: Internal Server Error", wantRefreshes: 1},
		{name: "garbage", garbage: "{", want: line, wantAsks: 1},
		{name: "no answer", garbage: `{"at":"2026-12-08T12:00:00Z"}`, want: line, wantAsks: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := fakeStatusline(t)
			api := &fakeWebAPI{device: "phone", playing: true, loaded: true}
			fakePlayback(t, ownState(true, soloist.Playing), api)
			if tt.keep {
				h.keep(t, tt.age, tt.status, tt.why)
			}
			if tt.garbage != "" {
				if err := os.WriteFile(statuslineFile(), []byte(tt.garbage), 0600); err != nil {
					t.Fatal(err)
				}
			}

			out, errOut, err := executeSplit(t, "statusline")
			switch {
			case tt.wantErr != "":
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("spot-go statusline = %v, want %s", err, tt.wantErr)
				}
			case err != nil || errOut != "":
				t.Fatalf("spot-go statusline = %v, wrote %q to standard error", err, errOut)
			}
			if out != tt.want {
				t.Errorf("spot-go statusline wrote %q, want %q", out, tt.want)
			}
			if api.asks() != tt.wantAsks || h.refreshes != tt.wantRefreshes {
				t.Errorf("spot-go statusline asked Spotify %d times and started %d refreshes, want %d and %d", api.asks(), h.refreshes, tt.wantAsks, tt.wantRefreshes)
			}
			if tt.wantAsks > 0 {
				answer, ok := readStatuslineAnswer()
				if !ok || !answer.At.Equal(h.now) || answer.Status == nil || answer.Status.Item == nil || answer.Status.Item.Name != "Paranoid" {
					t.Errorf("spot-go statusline kept %+v (%t), want what Spotify answered now", answer, ok)
				}
			}
		})
	}
}

func TestStatuslineKeepsWhyItFailed(t *testing.T) {
	h := fakeStatusline(t)
	api := &fakeWebAPI{device: "phone", playing: true, loaded: true, playerStatus: http.StatusInternalServerError}
	fakePlayback(t, ownState(true, soloist.Playing), api)

	const want = "fail to ask Spotify what plays: Internal Server Error"
	for range 2 {
		out, _, err := executeSplit(t, "statusline")
		if err == nil || err.Error() != want || out != "" {
			t.Fatalf("spot-go statusline = %v, wrote %q, want it to fail with %s", err, out, want)
		}
		h.now = h.now.Add(time.Second)
	}
	if api.asks() != 1 || h.refreshes != 0 {
		t.Errorf("spot-go statusline asked Spotify %d times and started %d refreshes, want once and none", api.asks(), h.refreshes)
	}
}

func TestStatuslineLoggedOutKeepsNothing(t *testing.T) {
	h := fakeStatusline(t)
	harness := fakePlayback(t, ownState(true, soloist.Playing), &fakeWebAPI{})
	harness.loginErr = errLoggedOut

	for range 2 {
		out, _, err := executeSplit(t, "statusline")
		if !errors.Is(err, errLoggedOut) || out != "" {
			t.Fatalf("spot-go statusline = %v, wrote %q, want %v", err, out, errLoggedOut)
		}
	}
	if harness.logins != 2 || h.refreshes != 0 {
		t.Errorf("spot-go statusline logged in %d times and started %d refreshes, want twice and none", harness.logins, h.refreshes)
	}
	if entries, err := os.ReadDir(statuslineFolder); err != nil || len(entries) != 0 {
		t.Errorf("spot-go statusline kept %v (%v), want nothing", entries, err)
	}
}

func TestStatuslineRefresh(t *testing.T) {
	tests := []struct {
		name string
		keep bool
		age  time.Duration
		// locked makes another run hold the lock of the refresh.
		locked   bool
		wantAsks int
	}{
		{name: "nothing kept", wantAsks: 1},
		{name: "old", keep: true, age: 6 * time.Second, wantAsks: 1},
		{name: "too old", keep: true, age: 2 * time.Minute, wantAsks: 1},
		{name: "fresh since", keep: true, age: time.Second},
		{name: "another run asks", keep: true, age: 6 * time.Second, locked: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := fakeStatusline(t)
			api := &fakeWebAPI{device: "phone", playing: true, loaded: true}
			fakePlayback(t, ownState(true, soloist.Playing), api)
			if tt.keep {
				h.keep(t, tt.age, paranoid(false, 10*time.Second), "")
			}
			if tt.locked {
				unlock, err := path.Lock(context.Background(), statuslineLock(), 0)
				if err != nil {
					t.Fatal(err)
				}
				defer unlock()
			}

			out, errOut, err := executeSplit(t, "statusline", "--refresh")
			if err != nil || out != "" || errOut != "" {
				t.Fatalf("spot-go statusline --refresh = %v, wrote %q, and %q to standard error, want nothing", err, out, errOut)
			}
			if api.asks() != tt.wantAsks || h.refreshes != 0 {
				t.Fatalf("spot-go statusline --refresh asked Spotify %d times and started %d refreshes, want %d and none", api.asks(), h.refreshes, tt.wantAsks)
			}
			answer, ok := readStatuslineAnswer()
			if tt.wantAsks > 0 && (!ok || !answer.At.Equal(h.now) || answer.Status == nil || !answer.Status.Playing) {
				t.Errorf("spot-go statusline --refresh kept %+v (%t), want what Spotify answered now", answer, ok)
			}
			if tt.wantAsks == 0 && (!ok || !answer.At.Equal(h.now.Add(-tt.age))) {
				t.Errorf("spot-go statusline --refresh kept %+v (%t), want the answer it found", answer, ok)
			}
		})
	}
}

func TestStatuslineHelpHidesRefresh(t *testing.T) {
	out, err := execute(t, "statusline", "--help")
	if err != nil || !strings.Contains(out, "Claude Code") || strings.Contains(out, "--refresh") {
		t.Fatalf("spot-go statusline --help = %v:\n%s\nwant the help of statusline, without --refresh", err, out)
	}
}

func TestStatuslineTakesNoArguments(t *testing.T) {
	cmd, rest, err := rootCmd.Find([]string{"statusline", "now"})
	if err != nil || cmd != statuslineCmd {
		t.Fatalf("spot-go statusline now runs %v, %v, want statusline", cmd, err)
	}
	if err := cmd.ValidateArgs(rest); err == nil {
		t.Fatal("spot-go statusline now takes now")
	}
}
