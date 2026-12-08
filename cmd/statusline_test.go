package cmd

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/spot-go/spot-go/internal/config"
	"github.com/spot-go/spot-go/internal/path"
	"github.com/spot-go/spot-go/internal/soloist"
	"github.com/spot-go/spot-go/internal/spotify"
)

// statuslineHarness is statusline at now, which the test moves, with the
// answers it keeps in a folder of the test, and spot-go's settings saved.
// refreshes is how many times it started statusline --refresh in the
// background, which runs at once, as if it ran in the background and was
// done, but with idle, or fails to start with startErr.
type statuslineHarness struct {
	now       time.Time
	refreshes int
	idle      bool
	startErr  error
}

func fakeStatusline(t *testing.T) *statuslineHarness {
	t.Helper()

	h := &statuslineHarness{now: time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)}
	oldFolder, oldNow, oldWait, oldRead, oldStart := statuslineFolder, statuslineNow, statuslineWait, readSettings, startStatuslineRefresh
	statuslineFolder = t.TempDir()
	statuslineNow = func() time.Time { return h.now }
	statuslineWait = 100 * time.Millisecond
	readSettings = func() error { return nil }
	startStatuslineRefresh = func() error {
		h.refreshes++
		if h.startErr != nil || h.idle {
			return h.startErr
		}
		_ = refreshStatusline(statusCmd)
		return nil
	}
	// The width of the terminal that runs the tests.
	t.Setenv("COLUMNS", "")
	t.Cleanup(func() {
		statuslineFolder, statuslineNow, statuslineWait, readSettings, startStatuslineRefresh = oldFolder, oldNow, oldWait, oldRead, oldStart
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
	sabbath := song("Paranoid", 168, "Black Sabbath")
	tests := []struct {
		name   string
		status statusJSON
		played time.Duration
		width  int
		want   string
	}{
		{"song", statusJSON{Playing: true, Item: sabbath}, time.Minute, 0,
			"🎧 ▶ Paranoid — Black Sabbath ███░░░░░░░ 1:00 / 2:48 🎧\n"},
		{"paused song of two artists", statusJSON{Item: song("Under Pressure", 240, "Queen", "David Bowie")}, 3*time.Minute + 5*time.Second, 0,
			"🎧 ⏸ Under Pressure — Queen, David Bowie ███████░░░ 3:05 / 4:00 🎧\n"},
		{"episode", statusJSON{Playing: true, Item: &statusItemJSON{Type: spotify.KindEpisode, Name: "The Episode", Artists: []string{}, Show: "The Daily", DurationMs: 7200000}},
			time.Hour + 2*time.Minute + 3*time.Second, 0, "🎧 ▶ The Episode — The Daily █████░░░░░ 1:02:03 / 2:00:00 🎧\n"},
		{"local file without artists nor duration", statusJSON{Playing: true, Item: &statusItemJSON{Type: spotify.KindTrack, Name: "Demo"}}, 5 * time.Second, 0,
			"🎧 ▶ Demo 0:05 🎧\n"},
		{"past the end", statusJSON{Playing: true, Item: sabbath}, 3 * time.Minute, 0,
			"🎧 ▶ Paranoid — Black Sabbath ██████████ 2:48 / 2:48 🎧\n"},
		{"before the start", statusJSON{Playing: true, Item: sabbath}, -time.Second, 0,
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
		{"fits", statusJSON{Playing: true, Item: sabbath}, time.Minute, 55,
			"🎧 ▶ Paranoid — Black Sabbath ███░░░░░░░ 1:00 / 2:48 🎧\n"},
		{"shortened", statusJSON{Playing: true, Item: sabbath}, time.Minute, 40,
			"🎧 ▶ Paranoid… ███░░░░░░░ 1:00 / 2:48 🎧\n"},
		{"without the last headphones", statusJSON{Playing: true, Item: sabbath}, time.Minute, 36,
			"🎧 ▶ Paranoi… ███░░░░░░░ 1:00 / 2:48\n"},
		{"without the bar", statusJSON{Playing: true, Item: sabbath}, time.Minute, 25,
			"🎧 ▶ Paranoi… 1:00 / 2:48\n"},
		{"without the time", statusJSON{Playing: true, Item: sabbath}, time.Minute, 15,
			"🎧 ▶ Paranoid …\n"},
		{"narrower than the name", statusJSON{Playing: true, Item: sabbath}, time.Minute, 9,
			"🎧 ▶ Par…\n"},
		{"short name on a narrow line", statusJSON{Playing: true, Item: song("War", 168)}, time.Minute, 32,
			"🎧 ▶ War ███░░░░░░░ 1:00 / 2:48\n"},
		{"local file on a narrow line", statusJSON{Playing: true, Item: &statusItemJSON{Type: spotify.KindTrack, Name: "Demo track"}}, 5 * time.Second, 20,
			"🎧 ▶ Demo track 0:05\n"},
		{"local file on a narrower line", statusJSON{Playing: true, Item: &statusItemJSON{Type: spotify.KindTrack, Name: "Demo track"}}, 5 * time.Second, 18,
			"🎧 ▶ Demo tr… 0:05\n"},
		{"ad on a narrow line", statusJSON{Playing: true, CurrentlyPlayingType: "ad"}, 0, 10, "🎧 ▶ An ad\n"},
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
			if width := ansi.StringWidth(strings.TrimSuffix(b.String(), "\n")); tt.width > 0 && width > tt.width {
				t.Errorf("statusline %q is %d columns wide, wider than %d", b.String(), width, tt.width)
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
			// With room for one more variable, which statusline mustn't
			// take.
			env := make([]string, len(tt.env), len(tt.env)+1)
			copy(env, tt.env)
			if err := writeStatusline(statuslineWriter(&b, env), *paranoid(true, time.Minute), time.Minute, 0); err != nil {
				t.Fatal(err)
			}
			got := b.String()
			if colored := strings.Contains(got, green) && strings.Contains(got, grey); colored != tt.colors || !tt.colors && strings.Contains(got, "\x1b[3") {
				t.Errorf("statusline = %q, want colors: %t", got, tt.colors)
			}
			if !slices.Equal(env, tt.env) || env[:cap(env)][len(env)] != "" {
				t.Errorf("statusline changed the environment to %q", env[:cap(env)])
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
		// in the background or not, and wantRefreshes how many times it
		// starts asking in the background.
		wantAsks      int
		wantRefreshes int
	}{
		{name: "nothing kept", want: line, wantAsks: 1, wantRefreshes: 1},
		{name: "fresh", keep: true, age: 2 * time.Second, status: paranoid(true, time.Minute),
			want: "🎧 ▶ Paranoid — Black Sabbath ███░░░░░░░ 1:02 / 2:48 🎧\n"},
		{name: "fresh pause", keep: true, age: 2 * time.Second, status: paranoid(false, time.Minute),
			want: "🎧 ⏸ Paranoid — Black Sabbath ███░░░░░░░ 1:00 / 2:48 🎧\n"},
		{name: "old", keep: true, age: 6 * time.Second, status: paranoid(true, time.Minute),
			want: "🎧 ▶ Paranoid — Black Sabbath ███░░░░░░░ 1:06 / 2:48 🎧\n", wantAsks: 1, wantRefreshes: 1},
		{name: "old pause", keep: true, age: 30 * time.Second, status: paranoid(false, time.Minute),
			want: "🎧 ⏸ Paranoid — Black Sabbath ███░░░░░░░ 1:00 / 2:48 🎧\n", wantAsks: 1, wantRefreshes: 1},
		{name: "ended", keep: true, age: 2 * time.Second, status: paranoid(true, 167*time.Second),
			want: "🎧 ▶ Paranoid — Black Sabbath ██████████ 2:48 / 2:48 🎧\n", wantAsks: 1, wantRefreshes: 1},
		// As a device that went away while it played.
		{name: "ended as Spotify answered", keep: true, age: 2 * time.Second, status: paranoid(true, 168*time.Second),
			want: "🎧 ▶ Paranoid — Black Sabbath ██████████ 2:48 / 2:48 🎧\n"},
		{name: "ended while paused", keep: true, age: 2 * time.Second, status: paranoid(false, 168*time.Second),
			want: "🎧 ⏸ Paranoid — Black Sabbath ██████████ 2:48 / 2:48 🎧\n"},
		{name: "nothing plays", keep: true, age: 2 * time.Second, status: &statusJSON{}},
		{name: "too old", keep: true, age: 2 * time.Minute, status: paranoid(false, 10*time.Second), want: line, wantAsks: 1, wantRefreshes: 1},
		{name: "from the future", keep: true, age: -time.Minute, status: paranoid(false, 10*time.Second), want: line, wantAsks: 1, wantRefreshes: 1},
		{name: "failed", keep: true, age: 2 * time.Second, why: "fail to ask Spotify what plays: Internal Server Error",
			wantErr: "fail to ask Spotify what plays: Internal Server Error"},
		{name: "failed a while ago", keep: true, age: 6 * time.Second, why: "fail to ask Spotify what plays: Internal Server Error",
			wantErr: "fail to ask Spotify what plays: Internal Server Error", wantAsks: 1, wantRefreshes: 1},
		{name: "garbage", garbage: "{", want: line, wantAsks: 1, wantRefreshes: 1},
		{name: "no answer", garbage: `{"at":"2026-12-08T12:00:00Z"}`, want: line, wantAsks: 1, wantRefreshes: 1},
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

			out, errOut, err := executeSplit(t, "status", "--line")
			wantErrOut := ""
			if tt.wantErr != "" {
				wantErrOut = "Error: " + tt.wantErr + "\n"
			}
			if err != nil || errOut != wantErrOut {
				t.Fatalf("spot-go status --line = %v, wrote %q to standard error, want %q", err, errOut, wantErrOut)
			}
			if out != tt.want {
				t.Errorf("spot-go status --line wrote %q, want %q", out, tt.want)
			}
			if api.asks() != tt.wantAsks || h.refreshes != tt.wantRefreshes {
				t.Errorf("spot-go status --line asked Spotify %d times and started %d refreshes, want %d and %d", api.asks(), h.refreshes, tt.wantAsks, tt.wantRefreshes)
			}
			if tt.wantAsks > 0 {
				answer, ok := readStatuslineAnswer()
				if !ok || !answer.At.Equal(h.now) || answer.Status == nil || answer.Status.Item == nil || answer.Status.Item.Name != "Paranoid" {
					t.Errorf("spot-go status --line kept %+v (%t), want what Spotify answered now", answer, ok)
				}
			}
		})
	}
}

func TestStatuslineFitsColumns(t *testing.T) {
	fakeStatusline(t)
	fakePlayback(t, ownState(true, soloist.Playing), &fakeWebAPI{device: "phone", playing: true, loaded: true})
	t.Setenv("COLUMNS", "44")

	out, _, err := executeSplit(t, "status", "--line")
	if want := "🎧 ▶ Paranoid… ███░░░░░░░ 1:00 / 2:48 🎧\n"; err != nil || out != want {
		t.Fatalf("spot-go status --line = %v, wrote %q, want %q", err, out, want)
	}
}

func TestStatuslineKeepsWhyItFailed(t *testing.T) {
	h := fakeStatusline(t)
	api := &fakeWebAPI{device: "phone", playing: true, loaded: true, playerStatus: http.StatusInternalServerError}
	fakePlayback(t, ownState(true, soloist.Playing), api)

	const want = "Error: fail to ask Spotify what plays: Internal Server Error\n"
	for range 2 {
		out, errOut, err := executeSplit(t, "status", "--line")
		if err != nil || errOut != want || out != "" {
			t.Fatalf("spot-go status --line = %v, wrote %q, and %q to standard error, want only %q", err, out, errOut, want)
		}
		h.now = h.now.Add(time.Second)
	}
	if api.asks() != 1 || h.refreshes != 1 {
		t.Errorf("spot-go status --line asked Spotify %d times and started %d refreshes, want once each", api.asks(), h.refreshes)
	}
}

func TestStatuslineNeverLoggedInKeepsNothing(t *testing.T) {
	h := fakeStatusline(t)
	readSettings = func() error { return config.ErrNoSettings }
	harness := fakePlayback(t, ownState(true, soloist.Playing), &fakeWebAPI{})

	for range 2 {
		out, errOut, err := executeSplit(t, "status", "--line")
		if want := "Error: " + errLoggedOut.Error() + "\n"; err != nil || out != "" || errOut != want {
			t.Fatalf("spot-go status --line = %v, wrote %q, and %q to standard error, want only %q", err, out, errOut, want)
		}
	}
	if harness.logins != 0 || h.refreshes != 0 {
		t.Errorf("spot-go status --line logged in %d times and started %d refreshes, want none", harness.logins, h.refreshes)
	}
	if entries, err := os.ReadDir(statuslineFolder); err != nil || len(entries) != 0 {
		t.Errorf("spot-go status --line kept %v (%v), want nothing", entries, err)
	}
}

func TestStatuslineLoggedOutKeepsWhy(t *testing.T) {
	h := fakeStatusline(t)
	harness := fakePlayback(t, ownState(true, soloist.Playing), &fakeWebAPI{})
	harness.loginErr = errLoggedOut
	// What played before Spotify ended the login.
	h.keep(t, 6*time.Second, paranoid(true, time.Minute), "")

	for _, want := range []string{"🎧 ▶ Paranoid — Black Sabbath ███░░░░░░░ 1:06 / 2:48 🎧\n", "", ""} {
		out, errOut, err := executeSplit(t, "status", "--line")
		wantErrOut := ""
		if want == "" {
			wantErrOut = "Error: " + errLoggedOut.Error() + "\n"
		}
		if err != nil || out != want || errOut != wantErrOut {
			t.Fatalf("spot-go status --line = %v, wrote %q, and %q to standard error, want %q, and %q", err, out, errOut, want, wantErrOut)
		}
		h.now = h.now.Add(time.Second)
	}
	if harness.logins != 1 || h.refreshes != 1 {
		t.Errorf("spot-go status --line logged in %d times and started %d refreshes, want once each", harness.logins, h.refreshes)
	}
}

func TestStatuslineWaitsForTheAnswer(t *testing.T) {
	h := fakeStatusline(t)
	api := &fakeWebAPI{device: "phone", playing: true, loaded: true}
	fakePlayback(t, ownState(true, soloist.Playing), api)
	h.keep(t, 2*time.Minute, paranoid(false, 10*time.Second), "")
	// As another run of statusline in the background that asks Spotify.
	h.idle = true
	statuslineWait = 10 * time.Second
	answered := make(chan error, 1)
	go func() {
		time.Sleep(30 * time.Millisecond)
		answered <- saveStatuslineAnswer(statuslineAnswer{At: h.now.Add(-time.Second), Status: paranoid(true, time.Minute)})
	}()

	out, errOut, err := executeSplit(t, "status", "--line")
	if err := <-answered; err != nil {
		t.Fatal(err)
	}
	if want := "🎧 ▶ Paranoid — Black Sabbath ███░░░░░░░ 1:01 / 2:48 🎧\n"; err != nil || out != want || errOut != "" {
		t.Fatalf("spot-go status --line = %v, wrote %q, and %q to standard error, want %q", err, out, errOut, want)
	}
	if api.asks() != 0 || h.refreshes != 1 {
		t.Errorf("spot-go status --line asked Spotify %d times and started %d refreshes, want none and one", api.asks(), h.refreshes)
	}
}

func TestStatuslineWaitsForTheAnswerOnlySoLong(t *testing.T) {
	h := fakeStatusline(t)
	api := &fakeWebAPI{device: "phone", playing: true, loaded: true}
	fakePlayback(t, ownState(true, soloist.Playing), api)
	h.idle = true

	start := time.Now()
	out, errOut, err := executeSplit(t, "status", "--line")
	if want := "Error: fail to ask Spotify what plays: no answer within 100ms\n"; err != nil || out != "" || errOut != want {
		t.Fatalf("spot-go status --line = %v, wrote %q, and %q to standard error, want only %q", err, out, errOut, want)
	}
	if waited := time.Since(start); waited < statuslineWait {
		t.Errorf("spot-go status --line waited %v, want %v", waited, statuslineWait)
	}
	if api.asks() != 0 || h.refreshes != 1 {
		t.Errorf("spot-go status --line asked Spotify %d times and started %d refreshes, want none and one", api.asks(), h.refreshes)
	}
}

func TestStatuslineAsksItselfWhenItCantStartARefresh(t *testing.T) {
	h := fakeStatusline(t)
	api := &fakeWebAPI{device: "phone", playing: true, loaded: true}
	fakePlayback(t, ownState(true, soloist.Playing), api)
	h.startErr = errors.New("no spot-go")

	out, errOut, err := executeSplit(t, "status", "--line")
	if want := "🎧 ▶ Paranoid — Black Sabbath ███░░░░░░░ 1:00 / 2:48 🎧\n"; err != nil || out != want || errOut != "" {
		t.Fatalf("spot-go status --line = %v, wrote %q, and %q to standard error, want %q", err, out, errOut, want)
	}
	if api.asks() != 1 {
		t.Errorf("spot-go status --line asked Spotify %d times, want once", api.asks())
	}
	if answer, ok := readStatuslineAnswer(); !ok || !answer.At.Equal(h.now) {
		t.Errorf("spot-go status --line kept %+v (%t), want what Spotify answered now", answer, ok)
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

			out, errOut, err := executeSplit(t, "status", "--line", "--refresh")
			if err != nil || out != "" || errOut != "" {
				t.Fatalf("spot-go status --line --refresh = %v, wrote %q, and %q to standard error, want nothing", err, out, errOut)
			}
			if api.asks() != tt.wantAsks || h.refreshes != 0 {
				t.Fatalf("spot-go status --line --refresh asked Spotify %d times and started %d refreshes, want %d and none", api.asks(), h.refreshes, tt.wantAsks)
			}
			answer, ok := readStatuslineAnswer()
			if tt.wantAsks > 0 && (!ok || !answer.At.Equal(h.now) || answer.Status == nil || !answer.Status.Playing) {
				t.Errorf("spot-go status --line --refresh kept %+v (%t), want what Spotify answered now", answer, ok)
			}
			if tt.wantAsks == 0 && (!ok || !answer.At.Equal(h.now.Add(-tt.age))) {
				t.Errorf("spot-go status --line --refresh kept %+v (%t), want the answer it found", answer, ok)
			}
		})
	}
}

// apartEnv runs the test as the spot-go that starts a program apart, in
// TestStartApartRunsOnItsOwn, which writes to the file in apartFileEnv once
// it slept.
const (
	apartEnv     = "SPOT_GO_TEST_APART"
	apartFileEnv = "SPOT_GO_TEST_APART_FILE"
)

func TestStartApartRunsOnItsOwn(t *testing.T) {
	if os.Getenv(apartEnv) == "1" {
		if err := startApart("/bin/sh", "-c", `sleep 2; echo done > "$0"`, os.Getenv(apartFileEnv)); err != nil {
			os.Exit(3)
		}
		os.Exit(0)
	}

	done := filepath.Join(t.TempDir(), "done")
	c := exec.Command(os.Args[0], "-test.run=^TestStartApartRunsOnItsOwn$")
	c.Env = append(os.Environ(), apartEnv+"=1", apartFileEnv+"="+done)
	// In a process group of its own, as Claude Code may end all of it.
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	start := time.Now()
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("%v:\n%s", err, out)
	}
	if took := time.Since(start); took >= 2*time.Second {
		t.Errorf("the run took %v, as the program it started apart kept its output open", took)
	}
	_ = syscall.Kill(-c.Process.Pid, syscall.SIGKILL)

	deadline := time.Now().Add(10 * time.Second)
	for {
		b, err := os.ReadFile(done)
		if err == nil && string(b) == "done\n" {
			return
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatal("the program started apart ended with the process group of the run that started it")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// statuslineLoggedOutEnv runs the test as spot-go status --line of someone who
// never logged in, in TestLoggedOutStatuslineSavesNothing.
const statuslineLoggedOutEnv = "SPOT_GO_TEST_STATUSLINE_LOGGED_OUT"

func TestLoggedOutStatuslineSavesNothing(t *testing.T) {
	if os.Getenv(statuslineLoggedOutEnv) == "1" {
		startStatuslineRefresh = func() error {
			t.Fatal("spot-go status --line started a refresh")
			return nil
		}
		var out, errOut bytes.Buffer
		rootCmd.SetOut(&out)
		rootCmd.SetErr(&errOut)
		rootCmd.SetArgs([]string{"status", "--line"})
		if err := rootCmd.Execute(); err != nil || out.Len() > 0 || errOut.String() != "Error: "+errLoggedOut.Error()+"\n" {
			t.Fatalf("spot-go status --line = %v, wrote %q, and %q to standard error, want only %v", err, out.String(), errOut.String(), errLoggedOut)
		}
		return
	}

	dir := t.TempDir()
	if out, err := rerunIn(t, dir, "TestLoggedOutStatuslineSavesNothing", statuslineLoggedOutEnv); err != nil {
		t.Fatalf("%v:\n%s", err, out)
	}
	err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
		if err == nil && path != dir {
			err = errors.New("spot-go status --line made " + path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestStatusHelpHidesRefresh(t *testing.T) {
	out, err := execute(t, "status", "--help")
	if err != nil || !strings.Contains(out, "--line") || !strings.Contains(out, "Claude Code") || strings.Contains(out, "--refresh") {
		t.Fatalf("spot-go status --help = %v:\n%s\nwant --line, without --refresh", err, out)
	}
}

func TestStatusLineTakesNeitherJSONNorQueue(t *testing.T) {
	for _, flag := range []string{"--json", "--queue"} {
		h := fakeStatusline(t)
		api := &fakeWebAPI{device: "phone", playing: true, loaded: true}
		fakePlayback(t, ownState(true, soloist.Playing), api)

		out, _, err := executeSplit(t, "status", "--line", flag)
		if err == nil || !strings.Contains(err.Error(), "none of the others can be") || out != "" {
			t.Errorf("spot-go status --line %s = %v, wrote %q, want it to fail", flag, err, out)
		}
		if api.asks() != 0 || h.refreshes != 0 {
			t.Errorf("spot-go status --line %s asked Spotify %d times and started %d refreshes, want none", flag, api.asks(), h.refreshes)
		}
	}
}
