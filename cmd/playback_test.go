package cmd

import (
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
		calls   []string
	}

	// fakeWebAPI is the Spotify Web API, for GET /me/player and PUT
	// /me/player/play and /pause.
	fakeWebAPI struct {
		mu sync.Mutex
		// device is the ID of the device Spotify plays on, or empty for
		// none, and loaded tells whether something is loaded there.
		device  string
		playing bool
		loaded  bool
		// lag is how many times Spotify reports what played before a play
		// or pause, once it took it.
		lag int
		// playerStatus and changeStatus are the HTTP status of the errors
		// Spotify answers, when not 0.
		playerStatus int
		changeStatus int
		requests     []string

		stale     string
		staleLeft int
	}

	playbackHarness struct {
		own    *fakeSoloist
		api    *fakeWebAPI
		logins int
	}
)

func (f *fakeSoloist) State(context.Context) (soloist.State, error) {
	f.calls = append(f.calls, "state")
	return f.state, f.err
}

func (f *fakeSoloist) Play(context.Context) error {
	return f.send("play", soloist.Playing)
}

func (f *fakeSoloist) Pause(context.Context) error {
	return f.send("pause", soloist.Paused)
}

func (f *fakeSoloist) send(command, status string) error {
	f.calls = append(f.calls, command)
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
		if f.playerStatus != 0 {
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
	device, item, kind := "null", "null", ""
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

func (f *fakeWebAPI) sent() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(f.requests), func(r string) bool { return strings.HasPrefix(r, "GET ") })
}

func (f *fakeWebAPI) asks() int {
	f.mu.Lock()
	defer f.mu.Unlock()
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
	oldOwn, oldDevice, oldRun, oldEvery := ownSoloist, ownDevice, spotifyRun, settleEvery
	ownSoloist = own
	ownDevice = func() string { return "spot-go" }
	spotifyRun = func(cmd *cobra.Command, run func(context.Context, *spotify.Client) error) error {
		h.logins++
		return run(cmd.Context(), spotify.NewClient(&http.Client{Transport: api}))
	}
	settleEvery = time.Millisecond
	t.Cleanup(func() {
		ownSoloist, ownDevice, spotifyRun, settleEvery = oldOwn, oldDevice, oldRun, oldEvery
	})
	return h
}

// notRunning is spot-go's own Soloist when none runs.
func notRunning() *fakeSoloist {
	return &fakeSoloist{err: soloist.ErrNotRunning}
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
			own := &fakeSoloist{state: soloist.State{Active: true, Status: tt.status}}
			h := fakePlayback(t, own, &fakeWebAPI{device: "spot-go", loaded: true})

			out, err := execute(t, tt.command)
			if err != nil || out != "" {
				t.Fatalf("spot-go %s = %v, wrote %q, want nothing", tt.command, err, out)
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

func TestPlaybackOnSpotGoFailsWhenSoloistDoes(t *testing.T) {
	own := &fakeSoloist{state: soloist.State{Active: true, Status: soloist.Playing}, sendErr: errors.New("Error: command requires authentication")}
	api := &fakeWebAPI{device: "spot-go", loaded: true, playing: true}
	h := fakePlayback(t, own, api)

	out, err := execute(t, "toggle")
	want := "fail to pause on spot-go's device: Error: command requires authentication"
	if err == nil || err.Error() != want || !strings.Contains(out, "Error: "+want) {
		t.Fatalf("spot-go toggle = %v:\n%s\nwant %q", err, out, want)
	}
	if h.logins != 0 || len(api.sent()) != 0 {
		t.Fatalf("spot-go toggle used the Web API (%d logins, %v) once Soloist failed", h.logins, api.sent())
	}
}

func TestPlaybackElsewhereGoesThroughTheWebAPI(t *testing.T) {
	type state struct {
		device  string
		playing bool
		loaded  bool
	}
	for _, tt := range []struct {
		name    string
		own     *fakeSoloist
		command string
		state   state
		want    []string
	}{
		{"pause on a phone", notRunning(), "pause", state{"phone", true, true}, []string{"PUT me/player/pause?device_id=phone"}},
		{"toggle on a phone", notRunning(), "toggle", state{"phone", true, true}, []string{"PUT me/player/pause?device_id=phone"}},
		{"play on a phone", notRunning(), "play", state{"phone", false, true}, []string{"PUT me/player/play"}},
		{"toggle a pause on a phone", notRunning(), "toggle", state{"phone", false, true}, []string{"PUT me/player/play"}},
		{"play playing", notRunning(), "play", state{"phone", true, true}, nil},
		{"pause paused", notRunning(), "pause", state{"phone", false, true}, nil},
		{
			"spot-go not active", &fakeSoloist{state: soloist.State{Status: soloist.Paused}},
			"pause", state{"phone", true, true}, []string{"PUT me/player/pause?device_id=phone"},
		},
		{
			"spot-go with nothing to play", &fakeSoloist{state: soloist.State{Active: true, Status: soloist.Idle}},
			"play", state{"spot-go", false, true}, []string{"PUT me/player/play"},
		},
		{
			"Soloist that doesn't answer", &fakeSoloist{err: errors.New("Spotify Soloist is not running with --ws")},
			"pause", state{"spot-go", true, true}, []string{"PUT me/player/pause?device_id=spot-go"},
		},
		{"play on no device with spot-go", &fakeSoloist{state: soloist.State{Status: soloist.Idle}}, "play", state{}, []string{"PUT me/player/play?device_id=spot-go"}},
		{"toggle on no device with spot-go", &fakeSoloist{state: soloist.State{Status: soloist.Idle}}, "toggle", state{}, []string{"PUT me/player/play?device_id=spot-go"}},
		{
			"play on no device with a Soloist that doesn't answer", &fakeSoloist{err: errors.New("no answer")},
			"play", state{}, []string{"PUT me/player/play?device_id=spot-go"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			api := &fakeWebAPI{device: tt.state.device, playing: tt.state.playing, loaded: tt.state.loaded}
			h := fakePlayback(t, tt.own, api)

			out, err := execute(t, tt.command)
			if err != nil || out != "" {
				t.Fatalf("spot-go %s = %v, wrote %q, want nothing", tt.command, err, out)
			}
			if got := api.sent(); !slices.Equal(got, tt.want) {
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
		{
			"pause on spot-go with nothing to play", &fakeSoloist{state: soloist.State{Active: true, Status: soloist.Idle}},
			&fakeWebAPI{}, "pause", errNothingPlaying.Error(),
		},
		{"play on no device", notRunning(), &fakeWebAPI{}, "play", errNoDevice.Error()},
		{"toggle on no device", notRunning(), &fakeWebAPI{}, "toggle", errNoDevice.Error()},
		{"Spotify fails to tell", notRunning(), &fakeWebAPI{playerStatus: http.StatusInternalServerError}, "pause", "fail to ask Spotify what plays: "},
		{
			"Spotify fails to pause", notRunning(), &fakeWebAPI{device: "phone", playing: true, loaded: true, changeStatus: http.StatusForbidden},
			"toggle", "fail to pause: Player command failed: Restriction violated",
		},
		{
			"Spotify fails to play", notRunning(), &fakeWebAPI{device: "phone", loaded: true, changeStatus: http.StatusForbidden},
			"play", "fail to play: Player command failed: Restriction violated",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fakePlayback(t, tt.own, tt.api)

			out, err := execute(t, tt.command)
			if err == nil || !strings.HasPrefix(err.Error(), tt.want) || !strings.Contains(out, "Error: "+tt.want) {
				t.Fatalf("spot-go %s = %v:\n%s\nwant %q", tt.command, err, out, tt.want)
			}
			if strings.Contains(out, "Usage:") {
				t.Errorf("spot-go %s shows its usage as it fails:\n%s", tt.command, out)
			}
		})
	}
}

func TestPlaybackWithoutSpotGoDeviceFailsOnNoDevice(t *testing.T) {
	own := &fakeSoloist{state: soloist.State{Status: soloist.Idle}}
	fakePlayback(t, own, &fakeWebAPI{})
	ownDevice = func() string { return "" }

	if _, err := execute(t, "play"); !errors.Is(err, errNoDevice) {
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
	for _, tt := range []struct {
		name      string
		own       *fakeSoloist
		api       *fakeWebAPI
		args      []string
		want      string
		wantAsks  int
		wantSends int
	}{
		{
			"pause on spot-go that Spotify doesn't report", &fakeSoloist{state: soloist.State{Active: true, Status: soloist.Playing}},
			&fakeWebAPI{device: "spot-go", playing: true, loaded: true},
			[]string{"pause", "-v"}, playingStatus, settlePolls, 0,
		},
		{
			"pause on a phone", notRunning(), &fakeWebAPI{device: "phone", playing: true, loaded: true, lag: 2},
			[]string{"pause", "--verbose"}, pausedStatus, 1 + 3, 1,
		},
		{
			"toggle on a phone", notRunning(), &fakeWebAPI{device: "phone", loaded: true, lag: 1},
			[]string{"toggle", "-v"}, playingStatus, 1 + 2, 1,
		},
		{
			"play on no device", &fakeSoloist{state: soloist.State{Status: soloist.Idle}}, &fakeWebAPI{lag: 3},
			[]string{"play", "-v"}, playingStatus, 1 + 4, 1,
		},
		{
			"pause paused", notRunning(), &fakeWebAPI{device: "phone", loaded: true},
			[]string{"pause", "-v"}, pausedStatus, 1, 0,
		},
		{
			"Spotify that doesn't report the change", notRunning(), &fakeWebAPI{device: "phone", playing: true, loaded: true, lag: 100},
			[]string{"pause", "-v"}, playingStatus, 1 + settlePolls, 1,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := fakePlayback(t, tt.own, tt.api)

			out, err := execute(t, tt.args...)
			if err != nil {
				t.Fatal(err)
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
	own := &fakeSoloist{state: soloist.State{Active: true, Status: soloist.Paused}}
	api := &fakeWebAPI{device: "spot-go", loaded: true}
	fakePlayback(t, own, api)
	// As Spotify reports what Soloist does, a moment later.
	asks := 0
	spotifyRun = func(cmd *cobra.Command, run func(context.Context, *spotify.Client) error) error {
		return run(cmd.Context(), spotify.NewClient(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if asks++; asks == 3 {
				api.mu.Lock()
				api.playing = true
				api.mu.Unlock()
			}
			return api.RoundTrip(r)
		})}))
	}

	out, err := execute(t, "play", "-v")
	if err != nil {
		t.Fatal(err)
	}
	if out != playingStatus {
		t.Fatalf("spot-go play -v wrote\n%s\nwant\n%s", out, playingStatus)
	}
	if asks != 3 || !slices.Equal(own.calls, []string{"state", "play"}) {
		t.Fatalf("asked Spotify %d times, and Soloist got %v, want 3 asks and a play", asks, own.calls)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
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
