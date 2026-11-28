package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/spf13/cobra"
	"github.com/spot-go/spot-go/internal/soloist"
	"github.com/spot-go/spot-go/internal/spotify"
)

type (
	// fakeSoloist is spot-go's own Soloist, as `soloist ctl` tells.
	fakeSoloist struct {
		state soloist.State
		// err is the error of State, and sendErr the one of Play and Pause.
		err     error
		sendErr error
		// stateHangs and sendHangs make State, and Play and Pause, wait
		// for their context to end, as a Soloist that doesn't answer.
		stateHangs bool
		sendHangs  bool
		calls      []string
	}

	// fakeWebAPI is the Spotify Web API, for GET /me/player and PUT
	// /me/player/play and /pause.
	fakeWebAPI struct {
		mu sync.Mutex
		// device is the ID of the device Spotify plays on, or empty for
		// none, and loaded tells whether a song is loaded there. kind is
		// what plays, without a song: an ad, or unknown.
		device  string
		playing bool
		loaded  bool
		kind    string
		// lag is how many times Spotify reports what played before a play
		// or pause, once it took it.
		lag int
		// playerStatus and changeStatus are the HTTP status of the errors
		// Spotify answers, when not 0. playerFailsAfter is how many asks
		// what plays get an answer before they get playerStatus, when not
		// 0.
		playerStatus     int
		playerFailsAfter int
		changeStatus     int
		requests         []string

		stale     string
		staleLeft int
	}

	playbackHarness struct {
		own *fakeSoloist
		api *fakeWebAPI
		// logins is how many times the command logged in to the Web API,
		// and loginErr is the error of the login, when not nil.
		logins   int
		loginErr error
	}
)

func (f *fakeSoloist) State(ctx context.Context) (soloist.State, error) {
	f.calls = append(f.calls, "state")
	if f.stateHangs {
		<-ctx.Done()
		return soloist.State{}, ctx.Err()
	}
	return f.state, f.err
}

func (f *fakeSoloist) Play(ctx context.Context) error {
	return f.send(ctx, "play", soloist.Playing)
}

func (f *fakeSoloist) Pause(ctx context.Context) error {
	return f.send(ctx, "pause", soloist.Paused)
}

func (f *fakeSoloist) send(ctx context.Context, command, status string) error {
	f.calls = append(f.calls, command)
	if f.sendHangs {
		<-ctx.Done()
		return ctx.Err()
	}
	if f.sendErr == nil {
		f.state.Status = status
	}
	return f.sendErr
}

func (f *fakeWebAPI) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	path := strings.TrimPrefix(r.URL.Path, "/v1/")
	request := r.Method + " " + path
	device := r.URL.Query().Get("device_id")
	if device != "" {
		request += "?device_id=" + device
	}
	f.requests = append(f.requests, request)

	switch {
	case r.Method == http.MethodGet && path == "me/player":
		if f.playerStatus != 0 && (f.playerFailsAfter == 0 || f.asked() > f.playerFailsAfter) {
			return playbackError(r, f.playerStatus, http.StatusText(f.playerStatus)), nil
		}
		body := f.body()
		if f.staleLeft > 0 {
			f.staleLeft--
			body = f.stale
		}
		if body == "" {
			return playbackResponse(r, http.StatusNoContent, ""), nil
		}
		return playbackResponse(r, http.StatusOK, body), nil

	case r.Method == http.MethodPut && (path == "me/player/play" || path == "me/player/pause"):
		if f.changeStatus != 0 {
			return playbackError(r, f.changeStatus, "Player command failed: Restriction violated"), nil
		}
		f.stale, f.staleLeft = f.body(), f.lag
		f.playing = path == "me/player/play"
		if device != "" {
			// Spotify resumes there what played last.
			f.device, f.loaded = device, true
		}
		return playbackResponse(r, http.StatusNoContent, ""), nil
	}
	return playbackError(r, http.StatusNotFound, "unexpected "+request), nil
}

// body is what GET /me/player answers, or empty for no content: when
// Spotify plays on no device.
func (f *fakeWebAPI) body() string {
	if f.device == "" && !f.playing {
		return ""
	}
	device, item, kind := "null", "null", f.kind
	if f.device != "" {
		device = fmt.Sprintf(`{"id":%q,"name":"Pixel 7","type":"Smartphone","volume_percent":55,"supports_volume":true}`, f.device)
	}
	if f.loaded {
		item = `{"type":"track","uri":"spotify:track:t","name":"Paranoid","duration_ms":168000,"artists":[{"name":"Black Sabbath"}],"album":{"name":"Paranoid","images":[]}}`
		kind = "track"
	}
	return fmt.Sprintf(`{"is_playing":%t,"progress_ms":60000,"shuffle_state":false,"repeat_state":"off","device":%s,"currently_playing_type":%q,"item":%s}`,
		f.playing, device, kind, item)
}

// sent is the changes Spotify got.
func (f *fakeWebAPI) sent() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(f.requests), func(r string) bool { return strings.HasPrefix(r, "GET ") })
}

// asks is how many times Spotify was asked what plays.
func (f *fakeWebAPI) asks() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.asked()
}

func (f *fakeWebAPI) asked() int {
	n := 0
	for _, r := range f.requests {
		if r == "GET me/player" {
			n++
		}
	}
	return n
}

func playbackResponse(r *http.Request, status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    r,
	}
}

func playbackError(r *http.Request, status int, message string) *http.Response {
	return playbackResponse(r, status, fmt.Sprintf(`{"error":{"status":%d,"message":%q}}`, status, message))
}

// fakePlayback makes play, pause and toggle use own as spot-go's own
// Soloist, whose device ID is "spot-go", and api as the Web API.
func fakePlayback(t *testing.T, own *fakeSoloist, api *fakeWebAPI) *playbackHarness {
	t.Helper()

	h := &playbackHarness{own: own, api: api}
	oldOwn, oldDevice, oldRun, oldEvery, oldTimeout := ownSoloist, ownDevice, spotifyRun, settleEvery, ownTimeout
	ownSoloist = own
	ownDevice = func() string { return "spot-go" }
	spotifyRun = func(cmd *cobra.Command, run func(context.Context, *spotify.Client) error) error {
		h.logins++
		if h.loginErr != nil {
			return h.loginErr
		}
		return run(cmd.Context(), spotify.NewClient(&http.Client{Transport: api}))
	}
	settleEvery, ownTimeout = time.Millisecond, 50*time.Millisecond
	t.Cleanup(func() {
		ownSoloist, ownDevice, spotifyRun, settleEvery, ownTimeout = oldOwn, oldDevice, oldRun, oldEvery, oldTimeout
	})
	return h
}

// errOutput has what spot-go writes to standard error, in executeSplit.
var errOutput bytes.Buffer

// executeSplit runs spot-go with args, as execute does, and returns what it
// wrote to standard output, and to standard error. What it wrote has no
// escape sequences, which the environment of the tests, such as
// CLICOLOR_FORCE, could add to the colors of the status.
func executeSplit(t *testing.T, args ...string) (string, string, error) {
	t.Helper()

	output.Reset()
	errOutput.Reset()
	resetFlags(rootCmd)
	rootCmd.SetOut(&output)
	rootCmd.SetErr(&errOutput)
	rootCmd.SetArgs(args)
	t.Cleanup(func() {
		rootCmd.SetErr(&output)
		rootCmd.SetArgs(nil)
		resetFlags(rootCmd)
	})
	err := rootCmd.Execute()
	return ansi.Strip(output.String()), errOutput.String(), err
}

// notRunning is spot-go's own Soloist when none runs.
func notRunning() *fakeSoloist {
	return &fakeSoloist{err: soloist.ErrNotRunning}
}

func ownState(active bool, status string) *fakeSoloist {
	return &fakeSoloist{state: soloist.State{Active: active, Status: status}}
}

func TestPlaybackOnSpotGoGoesThroughSoloist(t *testing.T) {
	for _, tt := range []struct {
		command string
		status  string
		want    []string
	}{
		{"pause", soloist.Playing, []string{"state", "pause"}},
		{"pause", soloist.Buffering, []string{"state", "pause"}},
		{"pause", soloist.Paused, []string{"state"}},
		{"play", soloist.Paused, []string{"state", "play"}},
		{"play", soloist.Playing, []string{"state"}},
		{"play", soloist.Buffering, []string{"state"}},
		{"toggle", soloist.Playing, []string{"state", "pause"}},
		{"toggle", soloist.Buffering, []string{"state", "pause"}},
		{"toggle", soloist.Paused, []string{"state", "play"}},
	} {
		t.Run(tt.command+" "+tt.status, func(t *testing.T) {
			own := ownState(true, tt.status)
			h := fakePlayback(t, own, &fakeWebAPI{device: "spot-go", loaded: true})

			out, errOut, err := executeSplit(t, tt.command)
			if err != nil || out != "" || errOut != "" {
				t.Fatalf("spot-go %s = %v, wrote %q and %q, want nothing", tt.command, err, out, errOut)
			}
			if !slices.Equal(own.calls, tt.want) {
				t.Errorf("Soloist got %v, want %v", own.calls, tt.want)
			}
			if h.logins != 0 {
				t.Errorf("spot-go %s used the Web API %d times, want none", tt.command, h.logins)
			}
		})
	}
}

func TestPlaybackOnSpotGoFallsBackToTheWebAPI(t *testing.T) {
	for _, tt := range []struct {
		name    string
		own     *fakeSoloist
		command string
		api     *fakeWebAPI
		want    []string
	}{
		{
			"Soloist that doesn't answer the change",
			&fakeSoloist{state: soloist.State{Active: true, Status: soloist.Paused}, sendHangs: true},
			"play", &fakeWebAPI{device: "spot-go", loaded: true}, []string{"PUT me/player/play"},
		},
		{
			// It paused, as Spotify reports: the Web API doesn't toggle it
			// back.
			"Soloist that took the change late",
			&fakeSoloist{state: soloist.State{Active: true, Status: soloist.Playing}, sendHangs: true},
			"toggle", &fakeWebAPI{device: "spot-go", loaded: true}, nil,
		},
		{
			"Soloist that doesn't tell what it plays", &fakeSoloist{stateHangs: true},
			"pause", &fakeWebAPI{device: "spot-go", playing: true, loaded: true}, []string{"PUT me/player/pause?device_id=spot-go"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := fakePlayback(t, tt.own, tt.api)

			start := time.Now()
			out, errOut, err := executeSplit(t, tt.command)
			if err != nil || out != "" || errOut != "" {
				t.Fatalf("spot-go %s = %v, wrote %q and %q, want nothing", tt.command, err, out, errOut)
			}
			if elapsed := time.Since(start); elapsed > 2*time.Second {
				t.Errorf("spot-go %s took %v, want it to wait for Soloist only ownTimeout", tt.command, elapsed)
			}
			if got := tt.api.sent(); !slices.Equal(got, tt.want) {
				t.Errorf("Spotify got %v, want %v", got, tt.want)
			}
			if h.logins != 1 {
				t.Errorf("spot-go %s logged in %d times, want 1", tt.command, h.logins)
			}
		})
	}
}

func TestPlaybackElsewhereGoesThroughTheWebAPI(t *testing.T) {
	for _, tt := range []struct {
		name    string
		own     *fakeSoloist
		command string
		api     *fakeWebAPI
		want    []string
	}{
		{"pause on a phone", notRunning(), "pause", &fakeWebAPI{device: "phone", playing: true, loaded: true}, []string{"PUT me/player/pause?device_id=phone"}},
		{"toggle on a phone", notRunning(), "toggle", &fakeWebAPI{device: "phone", playing: true, loaded: true}, []string{"PUT me/player/pause?device_id=phone"}},
		{"play on a phone", notRunning(), "play", &fakeWebAPI{device: "phone", loaded: true}, []string{"PUT me/player/play"}},
		{"toggle a pause on a phone", notRunning(), "toggle", &fakeWebAPI{device: "phone", loaded: true}, []string{"PUT me/player/play"}},
		{"play playing", notRunning(), "play", &fakeWebAPI{device: "phone", playing: true, loaded: true}, nil},
		{"pause paused", notRunning(), "pause", &fakeWebAPI{device: "phone", loaded: true}, nil},
		{"pause a paused ad", notRunning(), "pause", &fakeWebAPI{device: "phone", kind: "ad"}, nil},
		{"pause an ad", notRunning(), "pause", &fakeWebAPI{device: "phone", playing: true, kind: "ad"}, []string{"PUT me/player/pause?device_id=phone"}},
		{
			"spot-go not active", ownState(false, soloist.Paused),
			"pause", &fakeWebAPI{device: "phone", playing: true, loaded: true}, []string{"PUT me/player/pause?device_id=phone"},
		},
		{
			"spot-go with nothing to play", ownState(true, soloist.Idle),
			"play", &fakeWebAPI{device: "spot-go", loaded: true}, []string{"PUT me/player/play"},
		},
		{
			"Soloist that doesn't answer", &fakeSoloist{err: errors.New("Spotify Soloist is not running with --ws")},
			"pause", &fakeWebAPI{device: "spot-go", playing: true, loaded: true}, []string{"PUT me/player/pause?device_id=spot-go"},
		},
		{"play on no device with spot-go", ownState(false, soloist.Idle), "play", &fakeWebAPI{}, []string{"PUT me/player/play?device_id=spot-go"}},
		{"toggle on no device with spot-go", ownState(false, soloist.Idle), "toggle", &fakeWebAPI{}, []string{"PUT me/player/play?device_id=spot-go"}},
		{
			"play on no device with a Soloist that doesn't answer", &fakeSoloist{err: errors.New("no answer")},
			"play", &fakeWebAPI{}, []string{"PUT me/player/play?device_id=spot-go"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := fakePlayback(t, tt.own, tt.api)

			out, errOut, err := executeSplit(t, tt.command)
			if err != nil || out != "" || errOut != "" {
				t.Fatalf("spot-go %s = %v, wrote %q and %q, want nothing", tt.command, err, out, errOut)
			}
			if got := tt.api.sent(); !slices.Equal(got, tt.want) {
				t.Errorf("Spotify got %v, want %v", got, tt.want)
			}
			if h.logins != 1 {
				t.Errorf("spot-go %s logged in %d times, want 1", tt.command, h.logins)
			}
			if slices.Contains(tt.own.calls, "play") || slices.Contains(tt.own.calls, "pause") {
				t.Errorf("Soloist got %v, want no change", tt.own.calls)
			}
		})
	}
}

func TestPlaybackFails(t *testing.T) {
	for _, tt := range []struct {
		name    string
		own     *fakeSoloist
		api     *fakeWebAPI
		command string
		want    string
	}{
		{"pause on no device", notRunning(), &fakeWebAPI{}, "pause", errNothingPlaying.Error()},
		{"pause with nothing loaded", notRunning(), &fakeWebAPI{device: "phone"}, "pause", errNothingPlaying.Error()},
		{"pause something unknown", notRunning(), &fakeWebAPI{device: "phone", kind: "unknown"}, "pause", errNothingPlaying.Error()},
		{"pause on spot-go with nothing to play", ownState(true, soloist.Idle), &fakeWebAPI{}, "pause", errNothingPlaying.Error()},
		{"pause with nothing loaded, verbose", notRunning(), &fakeWebAPI{device: "phone"}, "pause -v", errNothingPlaying.Error()},
		{"play on no device", notRunning(), &fakeWebAPI{}, "play", errNoDevice.Error()},
		{"toggle on no device", notRunning(), &fakeWebAPI{}, "toggle", errNoDevice.Error()},
		{"Spotify fails to tell", notRunning(), &fakeWebAPI{playerStatus: http.StatusInternalServerError}, "pause", "fail to ask Spotify what plays: Internal Server Error"},
		{
			"Spotify fails to pause", notRunning(), &fakeWebAPI{device: "phone", playing: true, loaded: true, changeStatus: http.StatusForbidden},
			"toggle", "fail to pause: Player command failed: Restriction violated",
		},
		{
			"Spotify fails to play", notRunning(), &fakeWebAPI{device: "phone", loaded: true, changeStatus: http.StatusForbidden},
			"play -v", "fail to play: Player command failed: Restriction violated",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fakePlayback(t, tt.own, tt.api)

			out, errOut, err := executeSplit(t, strings.Fields(tt.command)...)
			if err == nil || err.Error() != tt.want || errOut != "Error: "+tt.want+"\n" || out != "" {
				t.Fatalf("spot-go %s = %v, wrote %q and %q, want %q on standard error", tt.command, err, out, errOut, tt.want)
			}
		})
	}
}

func TestPlaybackOnSpotGoFailsWhenSoloistDoes(t *testing.T) {
	for _, tt := range []struct {
		name string
		api  *fakeWebAPI
	}{
		{"Spotify that reports it plays", &fakeWebAPI{device: "spot-go", playing: true, loaded: true}},
		// As Spotify reports Soloist a moment late: Soloist still plays.
		{"Spotify that reports it paused", &fakeWebAPI{device: "spot-go", loaded: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			own := &fakeSoloist{state: soloist.State{Active: true, Status: soloist.Playing}, sendErr: errors.New("command requires authentication")}
			h := fakePlayback(t, own, tt.api)

			out, errOut, err := executeSplit(t, "toggle")
			want := "fail to pause on spot-go's device: command requires authentication"
			if err == nil || err.Error() != want || errOut != "Error: "+want+"\n" || out != "" {
				t.Fatalf("spot-go toggle = %v, wrote %q and %q, want %q on standard error", err, out, errOut, want)
			}
			if h.logins != 0 || len(tt.api.sent()) != 0 {
				t.Fatalf("spot-go toggle used the Web API (%d logins, %v) once Soloist failed", h.logins, tt.api.sent())
			}
		})
	}
}

func TestPlaybackWithoutSpotGoDeviceFailsOnNoDevice(t *testing.T) {
	fakePlayback(t, ownState(false, soloist.Idle), &fakeWebAPI{})
	ownDevice = func() string { return "" }

	if _, _, err := executeSplit(t, "play"); !errors.Is(err, errNoDevice) {
		t.Fatalf("spot-go play = %v, want %v", err, errNoDevice)
	}
}

const (
	pausedStatus = `Paused    Paranoid
Artist    Black Sabbath
Album     Paranoid
Progress  ███████░░░░░░░░░░░░░ (1:00 / 2:48)
Device    Pixel 7 (Smartphone, volume 55%)
Shuffle   off
Repeat    off
`
	playingStatus = `Playing   Paranoid
Artist    Black Sabbath
Album     Paranoid
Progress  ███████░░░░░░░░░░░░░ (1:00 / 2:48)
Device    Pixel 7 (Smartphone, volume 55%)
Shuffle   off
Repeat    off
`
)

func TestVerbosePlaybackShowsTheStatusOnceSpotifyReportsIt(t *testing.T) {
	const notReported = "Warning: Spotify doesn't report the pause yet, so this is what it reported last\n"
	for _, tt := range []struct {
		name       string
		own        *fakeSoloist
		api        *fakeWebAPI
		args       []string
		want       string
		wantErrOut string
		wantAsks   int
		wantSends  int
	}{
		{
			"pause on a phone", notRunning(), &fakeWebAPI{device: "phone", playing: true, loaded: true, lag: 2},
			[]string{"pause", "--verbose"}, pausedStatus, "", 1 + 3, 1,
		},
		{
			"toggle on a phone", notRunning(), &fakeWebAPI{device: "phone", loaded: true, lag: 1},
			[]string{"toggle", "-v"}, playingStatus, "", 1 + 2, 1,
		},
		{
			"play on no device", ownState(false, soloist.Idle), &fakeWebAPI{lag: 3},
			[]string{"play", "-v"}, playingStatus, "", 1 + 4, 1,
		},
		{
			"pause paused", notRunning(), &fakeWebAPI{device: "phone", loaded: true},
			[]string{"pause", "-v"}, pausedStatus, "", 1, 0,
		},
		{
			"Spotify that doesn't report the change", notRunning(), &fakeWebAPI{device: "phone", playing: true, loaded: true, lag: 100},
			[]string{"pause", "-v"}, playingStatus, notReported, 1 + settlePolls, 1,
		},
		{
			"Spotify that stops answering", notRunning(),
			&fakeWebAPI{device: "phone", playing: true, loaded: true, lag: 100, playerStatus: http.StatusInternalServerError, playerFailsAfter: 3},
			[]string{"pause", "-v"}, playingStatus, notReported, 1 + 3, 1,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := fakePlayback(t, tt.own, tt.api)

			out, errOut, err := executeSplit(t, tt.args...)
			if err != nil || errOut != tt.wantErrOut {
				t.Fatalf("spot-go %s = %v, wrote %q to standard error, want %q", strings.Join(tt.args, " "), err, errOut, tt.wantErrOut)
			}
			if out != tt.want {
				t.Errorf("spot-go %s wrote\n%s\nwant\n%s", strings.Join(tt.args, " "), out, tt.want)
			}
			if got := tt.api.asks(); got != tt.wantAsks {
				t.Errorf("asked Spotify %d times what plays, want %d", got, tt.wantAsks)
			}
			if got := len(tt.api.sent()); got != tt.wantSends {
				t.Errorf("sent Spotify %v, want %d changes", tt.api.sent(), tt.wantSends)
			}
			if h.logins != 1 {
				t.Errorf("logged in %d times, want 1", h.logins)
			}
		})
	}
}

func TestVerbosePlaybackOnSpotGoShowsTheChange(t *testing.T) {
	for _, tt := range []struct {
		name string
		// reportsAt is the ask from which Spotify reports what Soloist
		// did, or 0 for never.
		reportsAt  int
		want       string
		wantErrOut string
		wantAsks   int
	}{
		{"Spotify that reports it", 3, pausedStatus, "", 3},
		{"Spotify that doesn't report it", 0, playingStatus, "Warning: Spotify doesn't report the pause yet, so this is what it reported last\n", settlePolls},
	} {
		t.Run(tt.name, func(t *testing.T) {
			own := ownState(true, soloist.Playing)
			api := &fakeWebAPI{device: "spot-go", playing: true, loaded: true}
			fakePlayback(t, own, api)
			asks := 0
			spotifyRun = func(cmd *cobra.Command, run func(context.Context, *spotify.Client) error) error {
				return run(cmd.Context(), spotify.NewClient(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					if asks++; asks == tt.reportsAt {
						api.mu.Lock()
						api.playing = false
						api.mu.Unlock()
					}
					return api.RoundTrip(r)
				})}))
			}

			out, errOut, err := executeSplit(t, "pause", "-v")
			if err != nil || errOut != tt.wantErrOut || out != tt.want {
				t.Fatalf("spot-go pause -v = %v, wrote\n%s\nand %q, want\n%s\nand %q", err, out, errOut, tt.want, tt.wantErrOut)
			}
			if !slices.Equal(own.calls, []string{"state", "pause"}) || len(api.sent()) != 0 {
				t.Fatalf("Soloist got %v and Spotify %v, want a pause through Soloist", own.calls, api.sent())
			}
			if asks != tt.wantAsks {
				t.Fatalf("asked Spotify %d times what plays, want %d", asks, tt.wantAsks)
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestVerbosePlaybackWarnsWhenItCantShowTheChange(t *testing.T) {
	for _, tt := range []struct {
		name     string
		own      *fakeSoloist
		api      *fakeWebAPI
		loginErr error
		command  string
		want     string
		wantOwn  []string
		wantSent []string
	}{
		{
			"logged out, on spot-go", ownState(true, soloist.Playing), &fakeWebAPI{}, errLoggedOut, "pause",
			"Warning: Spotify is paused, but fail to show what it plays: " + errLoggedOut.Error() + "\n",
			[]string{"state", "pause"}, nil,
		},
		{
			"Spotify that stops answering once it played", notRunning(),
			&fakeWebAPI{device: "phone", loaded: true, playerStatus: http.StatusInternalServerError, playerFailsAfter: 1}, nil, "play",
			"Warning: Spotify plays, but fail to show what it plays: Internal Server Error\n",
			nil, []string{"PUT me/player/play"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := fakePlayback(t, tt.own, tt.api)
			h.loginErr = tt.loginErr

			out, errOut, err := executeSplit(t, tt.command, "-v")
			if err != nil || out != "" || errOut != tt.want {
				t.Fatalf("spot-go %s -v = %v, wrote %q and %q, want %q on standard error", tt.command, err, out, errOut, tt.want)
			}
			if tt.wantOwn != nil && !slices.Equal(tt.own.calls, tt.wantOwn) {
				t.Errorf("Soloist got %v, want %v", tt.own.calls, tt.wantOwn)
			}
			if got := tt.api.sent(); !slices.Equal(got, tt.wantSent) {
				t.Errorf("Spotify got %v, want %v", got, tt.wantSent)
			}
		})
	}
}

func TestPlaybackCommandsTakeNoArguments(t *testing.T) {
	for _, c := range []*cobra.Command{playCmd, pauseCmd, toggleCmd} {
		cmd, rest, err := rootCmd.Find([]string{c.Name(), "now"})
		if err != nil || cmd != c {
			t.Fatalf("spot-go %s now runs %v, %v, want %s", c.Name(), cmd, err, c.Name())
		}
		if err := cmd.ValidateArgs(rest); err == nil {
			t.Fatalf("spot-go %s now takes now", c.Name())
		}
	}
}

func TestWantsPlaying(t *testing.T) {
	for _, tt := range []struct {
		change  playbackChange
		playing bool
		want    bool
	}{
		{playChange, false, true},
		{playChange, true, true},
		{pauseChange, false, false},
		{pauseChange, true, false},
		{toggleChange, false, true},
		{toggleChange, true, false},
	} {
		if got := wantsPlaying(tt.change, tt.playing); got != tt.want {
			t.Errorf("wantsPlaying(%v, %t) = %t, want %t", tt.change, tt.playing, got, tt.want)
		}
	}
}
