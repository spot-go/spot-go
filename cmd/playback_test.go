package cmd

import (
	"bytes"
	"context"
	"encoding/json"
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
		// playingAfter, when not 0, is how many more times State answers
		// as above before it tells Soloist plays, as one that just started.
		playingAfter int
		calls        []string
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
		// recent is the song recently played lists, as JSON. A play on
		// device with nothing loaded plays it, as Spotify refuses to
		// resume there ("Restriction violated").
		recent string

		stale     string
		staleLeft int

		// launched is true once fakeStarter launched spot-go's own Soloist,
		// which Spotify then lists among the devices after listLag asks
		// for them, and plays on only then. listStatus is the HTTP status
		// of the errors Spotify answers these asks, when not 0: the first
		// listFails ones, or all of them when listFails is 0.
		launched   bool
		listLag    int
		listStatus int
		listFails  int
		// ownListed makes Spotify list spot-go's own Soloist among the
		// devices, as when it runs, and others are the devices it lists
		// after the phone and spot-go's own, as JSON. transferStatus is the
		// HTTP status of the error Spotify answers a move of the playback
		// to another device, when not 0.
		ownListed      bool
		others         []string
		transferStatus int
		// next is what plays next, as GET /me/player/queue answers: songs
		// as JSON, after what plays now. queueStatus is the HTTP status of
		// the error Spotify answers it, when not 0.
		next        []string
		queueStatus int
		// artwork is the URL of the cover of the song Spotify plays, or
		// empty when it has none.
		artwork string

		// unbounded has the requests whose context had no deadline: the
		// commands give each step a timeout, as nothing else ends a request
		// Spotify never answers.
		unbounded []string
	}

	// fakeStarter starts spot-go's own Soloist, whose device ID is
	// "spot-go", for a play while Spotify plays on no device.
	fakeStarter struct {
		api *fakeWebAPI
		// launchErr is the error of Launch, and launchHangs makes Launch
		// wait for its context to end. failed is the error of Err once
		// Soloist launched, and leaveErr the one of Leave. Launch calls
		// onLaunch first, when not nil.
		launchErr   error
		launchHangs bool
		failed      error
		leaveErr    error
		onLaunch    func()
		calls       []string
	}

	playbackHarness struct {
		own   *fakeSoloist
		api   *fakeWebAPI
		start *fakeStarter
		// logins is how many times the command logged in to the Web API,
		// and loginErr is the error of the login, when not nil.
		logins   int
		loginErr error
		// waits is how many times the command waited for another run that
		// starts Soloist, which calls onWait, when not nil, and fails with
		// waitErr.
		waits   int
		onWait  func()
		waitErr error
	}
)

func (f *fakeSoloist) State(ctx context.Context) (soloist.State, error) {
	f.calls = append(f.calls, "state")
	if f.stateHangs {
		<-ctx.Done()
		return soloist.State{}, ctx.Err()
	}
	if f.playingAfter > 0 {
		f.playingAfter--
		if f.playingAfter == 0 {
			f.state, f.err = soloist.State{Active: true, Status: soloist.Playing}, nil
		}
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

func (f *fakeStarter) Launch(ctx context.Context, use func(string) error) error {
	f.calls = append(f.calls, "launch")
	if f.onLaunch != nil {
		f.onLaunch()
	}
	if f.launchHangs {
		<-ctx.Done()
		return ctx.Err()
	}
	if f.launchErr != nil {
		return f.launchErr
	}
	f.api.mu.Lock()
	f.api.launched = true
	f.api.mu.Unlock()
	if err := use("spot-go"); err != nil {
		// As soloist.Launch, which stops Soloist when use fails.
		f.calls = append(f.calls, "stop")
		return err
	}
	return nil
}

func (f *fakeStarter) Err() error {
	return f.failed
}

func (f *fakeStarter) Leave() error {
	f.calls = append(f.calls, "leave")
	return f.leaveErr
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
	if _, ok := r.Context().Deadline(); !ok {
		f.unbounded = append(f.unbounded, request)
	}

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

	case r.Method == http.MethodGet && path == "me/player/queue":
		if f.queueStatus != 0 {
			return playbackError(r, f.queueStatus, http.StatusText(f.queueStatus)), nil
		}
		playing := "null"
		if f.device != "" && f.loaded {
			playing = playingSong
		}
		return playbackResponse(r, http.StatusOK, `{"currently_playing":`+playing+`,"queue":[`+strings.Join(f.next, ",")+`]}`), nil

	case r.Method == http.MethodGet && path == "me/player/devices":
		lists := f.lists()
		if f.listStatus != 0 && (f.listFails == 0 || lists <= f.listFails) {
			return playbackError(r, f.listStatus, http.StatusText(f.listStatus)), nil
		}
		return playbackResponse(r, http.StatusOK, `{"devices":[`+strings.Join(f.devices(), ",")+`]}`), nil

	case r.Method == http.MethodPut && path == "me/player":
		var move struct {
			DeviceIDs []string `json:"device_ids"`
			Play      bool     `json:"play"`
		}
		if err := json.NewDecoder(r.Body).Decode(&move); err != nil || len(move.DeviceIDs) != 1 {
			return playbackError(r, http.StatusBadRequest, "bad move"), nil
		}
		device := move.DeviceIDs[0]
		f.requests[len(f.requests)-1] = fmt.Sprintf("%s %s play=%t", request, device, move.Play)
		switch {
		case f.transferStatus != 0:
			return playbackError(r, f.transferStatus, http.StatusText(f.transferStatus)), nil
		case !slices.ContainsFunc(f.devices(), func(d string) bool { return strings.Contains(d, fmt.Sprintf(`"id":%q`, device)) }):
			return playbackError(r, http.StatusNotFound, "Device not found"), nil
		}
		f.stale, f.staleLeft = f.body(), f.lag
		if f.device == "" {
			// Spotify takes up there what played last.
			f.loaded = true
		}
		f.device, f.playing = device, f.playing || move.Play
		return playbackResponse(r, http.StatusNoContent, ""), nil

	case r.Method == http.MethodGet && path == "me/player/recently-played":
		return playbackResponse(r, http.StatusOK, `{"items":[`+f.recent+`]}`), nil

	case r.Method == http.MethodPut && (path == "me/player/play" || path == "me/player/pause"):
		if f.launched && device == "spot-go" && !f.listed() {
			return playbackError(r, http.StatusNotFound, "Device not found"), nil
		}
		var play struct {
			Context string   `json:"context_uri"`
			URIs    []string `json:"uris"`
		}
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&play)
		}
		switch {
		case f.changeStatus != 0 && path == "me/player/play":
			return playbackError(r, f.changeStatus, "Player command failed: Premium required"), nil
		case f.changeStatus != 0:
			return playbackError(r, f.changeStatus, "Player command failed: Restriction violated"), nil
		case play.Context != "":
			f.requests[len(f.requests)-1] += " " + play.Context
			f.loaded = true
		case len(play.URIs) > 0:
			f.requests[len(f.requests)-1] += " " + strings.Join(play.URIs, ",")
			f.loaded = true
		case path == "me/player/play" && f.device != "" && !f.loaded && (device == "" || device == f.device):
			// The device Spotify plays on has nothing to resume.
			return playbackError(r, http.StatusForbidden, "Player command failed: Restriction violated"), nil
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

// recentSong is the song recently played lists, as JSON: the one Spotify
// plays once loaded, from a playlist.
const recentSong = `{"played_at":"2026-12-08T03:38:38.784Z","track":{"uri":"spotify:track:t","album":{"uri":"spotify:album:a"}},"context":{"type":"playlist","uri":"spotify:playlist:p"}}`

// playingSong is the song Spotify plays, once loaded, as JSON.
const playingSong = `{"type":"track","uri":"spotify:track:t","name":"Paranoid","duration_ms":168000,"artists":[{"name":"Black Sabbath"}],"album":{"name":"Paranoid","images":[]}}`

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
		item, kind = playingSong, "track"
		if f.artwork != "" {
			item = strings.Replace(item, `"images":[]`, fmt.Sprintf(`"images":[{"url":%q,"width":300,"height":300}]`, f.artwork), 1)
		}
	}
	return fmt.Sprintf(`{"is_playing":%t,"progress_ms":60000,"shuffle_state":false,"repeat_state":"off","device":%s,"currently_playing_type":%q,"item":%s}`,
		f.playing, device, kind, item)
}

// devices is the devices Spotify lists, as JSON: the phone, spot-go's own
// Soloist once it runs, and the others.
func (f *fakeWebAPI) devices() []string {
	device := func(id, name, kind string, volume int) string {
		return fmt.Sprintf(`{"id":%q,"is_active":%t,"name":%q,"type":%q,"volume_percent":%d}`, id, f.device == id, name, kind, volume)
	}
	devices := []string{device("phone", "Pixel 7", "Smartphone", 55)}
	if f.listed() {
		devices = append(devices, device("spot-go", "spot-go@host", "Speaker", 100))
	}
	return append(devices, f.others...)
}

// lists is how many times Spotify was asked for the devices.
func (f *fakeWebAPI) lists() int {
	n := 0
	for _, r := range f.requests {
		if r == "GET me/player/devices" {
			n++
		}
	}
	return n
}

// listed reports whether Spotify lists spot-go's own Soloist among the
// devices: once it launched, and Spotify was asked for them listLag times
// since.
func (f *fakeWebAPI) listed() bool {
	if f.ownListed {
		return true
	}
	if !f.launched {
		return false
	}
	failed := 0
	if f.listStatus != 0 {
		failed = f.listFails
	}
	return f.lists() > f.listLag+failed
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
// Soloist, whose device ID is "spot-go", and api as the Web API. When own
// doesn't run, a play while Spotify plays on no device launches it with the
// harness's fakeStarter.
func fakePlayback(t *testing.T, own *fakeSoloist, api *fakeWebAPI) *playbackHarness {
	t.Helper()

	h := &playbackHarness{own: own, api: api, start: &fakeStarter{api: api}}
	oldOwn, oldDevice, oldRun, oldEvery, oldTimeout := ownSoloist, ownDevice, spotifyRun, settleEvery, ownTimeout
	oldStart, oldListEvery, oldListAsks, oldWait, oldPlayEvery, oldPlayPolls := ownStart, listEvery, listAsks, waitStart, playEvery, playPolls
	ownSoloist, ownStart = own, h.start
	waitStart = func(context.Context) error {
		h.waits++
		if h.onWait != nil {
			h.onWait()
		}
		return h.waitErr
	}
	ownDevice = func() string { return "spot-go" }
	spotifyRun = func(cmd *cobra.Command, run func(context.Context, *spotify.Client) error) error {
		h.logins++
		if h.loginErr != nil {
			return h.loginErr
		}
		return run(cmd.Context(), spotify.NewClient(&http.Client{Transport: api}))
	}
	settleEvery, ownTimeout, listEvery, playEvery = time.Millisecond, 50*time.Millisecond, time.Millisecond, time.Millisecond
	t.Cleanup(func() {
		ownSoloist, ownDevice, spotifyRun, settleEvery, ownTimeout = oldOwn, oldDevice, oldRun, oldEvery, oldTimeout
		ownStart, listEvery, listAsks, waitStart, playEvery, playPolls = oldStart, oldListEvery, oldListAsks, oldWait, oldPlayEvery, oldPlayPolls
		if len(api.unbounded) > 0 {
			t.Errorf("Spotify got %v with no timeout", api.unbounded)
		}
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
	return executeSplitIn(t, context.Background(), args...)
}

// executeSplitIn is executeSplit, with ctx as the context of the command.
func executeSplitIn(t *testing.T, ctx context.Context, args ...string) (string, string, error) {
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
		for _, c := range rootCmd.Commands() {
			c.SetContext(context.Background())
		}
	})
	// The command an earlier run ran keeps the context of that run.
	for _, c := range rootCmd.Commands() {
		c.SetContext(ctx)
	}
	err := rootCmd.ExecuteContext(ctx)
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
		{
			"play on spot-go with nothing loaded", ownState(true, soloist.Idle),
			"play", &fakeWebAPI{device: "spot-go", recent: recentSong}, []string{"PUT me/player/play", "PUT me/player/play spotify:playlist:p"},
		},
		{
			"toggle on spot-go with nothing loaded", ownState(true, soloist.Idle),
			"toggle", &fakeWebAPI{device: "spot-go", recent: recentSong}, []string{"PUT me/player/play", "PUT me/player/play spotify:playlist:p"},
		},
		{
			"play on a phone with nothing loaded", notRunning(),
			"play", &fakeWebAPI{device: "phone", recent: recentSong}, []string{"PUT me/player/play", "PUT me/player/play spotify:playlist:p"},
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
			if len(h.start.calls) != 0 {
				t.Errorf("spot-go %s started Soloist: %v", tt.command, h.start.calls)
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
		{"Spotify fails to tell", notRunning(), &fakeWebAPI{playerStatus: http.StatusInternalServerError}, "pause", "fail to ask Spotify what plays: Internal Server Error"},
		{
			"Spotify fails to pause", notRunning(), &fakeWebAPI{device: "phone", playing: true, loaded: true, changeStatus: http.StatusForbidden},
			"toggle", "fail to pause: Player command failed: Restriction violated",
		},
		{
			"play on spot-go with nothing loaded nor played", ownState(true, soloist.Idle), &fakeWebAPI{device: "spot-go"},
			"play", "fail to play: " + spotify.ErrNothingToResume.Error(),
		},
		{
			"Spotify fails to play", notRunning(), &fakeWebAPI{device: "phone", loaded: true, changeStatus: http.StatusForbidden},
			"play -v", "fail to play: Player command failed: Premium required",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := fakePlayback(t, tt.own, tt.api)

			out, errOut, err := executeSplit(t, strings.Fields(tt.command)...)
			if err == nil || err.Error() != tt.want || errOut != "Error: "+tt.want+"\n" || out != "" {
				t.Fatalf("spot-go %s = %v, wrote %q and %q, want %q on standard error", tt.command, err, out, errOut, tt.want)
			}
			if len(h.start.calls) != 0 {
				t.Errorf("spot-go %s started Soloist: %v", tt.command, h.start.calls)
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

func TestPlaybackOnNoDeviceStartsSoloist(t *testing.T) {
	for _, tt := range []struct {
		name    string
		command string
		api     *fakeWebAPI
		out     string
	}{
		{"play", "play", &fakeWebAPI{listLag: 2}, ""},
		{"toggle", "toggle", &fakeWebAPI{listLag: 2}, ""},
		{"play listed at once", "play", &fakeWebAPI{}, ""},
		{"play while Spotify fails to list the devices twice", "play", &fakeWebAPI{listStatus: http.StatusInternalServerError, listFails: 2}, ""},
		{"play -v", "play -v", &fakeWebAPI{listLag: 1, lag: 2}, playingStatus},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := fakePlayback(t, notRunning(), tt.api)

			out, errOut, err := executeSplit(t, strings.Fields(tt.command)...)
			if err != nil || out != tt.out || errOut != "" {
				t.Fatalf("spot-go %s = %v, wrote %q and %q, want %q", tt.command, err, out, errOut, tt.out)
			}
			if want := []string{"launch", "leave"}; !slices.Equal(h.start.calls, want) {
				t.Errorf("spot-go %s did %v to Soloist, want %v", tt.command, h.start.calls, want)
			}
			// Only once Spotify lists Soloist: before, it fails to play
			// there.
			if want := []string{"PUT me/player/play?device_id=spot-go"}; !slices.Equal(tt.api.sent(), want) {
				t.Errorf("Spotify got %v, want %v", tt.api.sent(), want)
			}
		})
	}
}

func TestPlaybackOnNoDeviceFailsToStartSoloist(t *testing.T) {
	for _, tt := range []struct {
		name  string
		start fakeStarter
		api   *fakeWebAPI
		want  string
		// calls is what the play did to Soloist, after Launch.
		calls []string
	}{
		{"not set up", fakeStarter{launchErr: soloist.ErrNotSetUp}, &fakeWebAPI{}, errNotSetUp.Error(), nil},
		{
			"waiting to be connected", fakeStarter{launchErr: soloist.ErrNeedsPairing}, &fakeWebAPI{},
			"Soloist waits to be connected to your Spotify account: run spot-go to connect it", nil,
		},
		{
			"expired", fakeStarter{launchErr: soloist.ErrExpired}, &fakeWebAPI{},
			"fail to start Soloist: the Soloist build expired, a newer one has to be downloaded: run spot-go to download it", nil,
		},
		{
			"failing to log in", fakeStarter{launchErr: soloist.ErrInvalidAPIKey}, &fakeWebAPI{},
			"fail to start Soloist: Spotify rejected the Soloist API key", nil,
		},
		{
			"another run starting Soloist for too long", fakeStarter{launchErr: soloist.ErrStarting}, &fakeWebAPI{},
			"fail to start Soloist: another run of spot-go is starting Soloist", nil,
		},
		{"never listed", fakeStarter{}, &fakeWebAPI{listLag: 1000}, errOwnNotListed.Error(), []string{"stop"}},
		{
			"stopping", fakeStarter{failed: errors.New("Soloist exited unexpectedly")}, &fakeWebAPI{},
			"fail to start Soloist: Soloist exited unexpectedly", []string{"stop"},
		},
		{
			"Spotify that fails to list the devices", fakeStarter{}, &fakeWebAPI{listStatus: http.StatusInternalServerError},
			"fail to list your Spotify devices: Internal Server Error", []string{"stop"},
		},
		{
			"Spotify that fails to play", fakeStarter{}, &fakeWebAPI{changeStatus: http.StatusForbidden},
			"fail to play: Player command failed: Premium required", []string{"stop"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := fakePlayback(t, notRunning(), tt.api)
			listAsks = 5
			start := tt.start
			start.api = tt.api
			*h.start = start

			out, errOut, err := executeSplit(t, "toggle")
			if err == nil || err.Error() != tt.want || errOut != "Error: "+tt.want+"\n" || out != "" {
				t.Fatalf("spot-go toggle = %v, wrote %q and %q, want %q on standard error", err, out, errOut, tt.want)
			}
			if want := append([]string{"launch"}, tt.calls...); !slices.Equal(h.start.calls, want) {
				t.Errorf("spot-go toggle did %v to Soloist, want %v", h.start.calls, want)
			}
		})
	}
}

func TestPlaybackOnNoDeviceWaitsForSoloistToPlay(t *testing.T) {
	for _, tt := range []struct {
		name  string
		after int
		// polls is how many times the play asks Soloist whether it plays.
		polls int
	}{
		{"Soloist that plays at once", 1, 1},
		{"Soloist that plays a moment later", 3, 3},
		{"Soloist that never tells it plays", 1000, 4},
	} {
		t.Run(tt.name, func(t *testing.T) {
			own := notRunning()
			api := &fakeWebAPI{}
			h := fakePlayback(t, own, api)
			playPolls = 4
			h.start.onLaunch = func() {
				own.err, own.playingAfter = errors.New("Soloist isn't logged in"), tt.after
			}

			out, errOut, err := executeSplit(t, "toggle")
			if err != nil || out != "" || errOut != "" {
				t.Fatalf("spot-go toggle = %v, wrote %q and %q, want nothing", err, out, errOut)
			}
			// One ask before the play found Soloist not running.
			if want := 1 + tt.polls; len(own.calls) != want {
				t.Errorf("spot-go toggle asked Soloist %v, want %d times", own.calls, want)
			}
			if want := []string{"launch", "leave"}; !slices.Equal(h.start.calls, want) {
				t.Errorf("spot-go toggle did %v to Soloist, want %v", h.start.calls, want)
			}
		})
	}
}

func TestPlaybackWaitsForAnotherRunStartingSoloist(t *testing.T) {
	for _, tt := range []struct {
		command string
		want    []string
	}{
		// As two presses of a key bound to toggle: the second one waits for
		// the first one to play, and pauses it.
		{"toggle", []string{"state", "pause"}},
		{"pause", []string{"state", "pause"}},
		{"play", []string{"state"}},
	} {
		t.Run(tt.command, func(t *testing.T) {
			own := notRunning()
			api := &fakeWebAPI{}
			h := fakePlayback(t, own, api)
			h.onWait = func() {
				own.err, own.state = nil, soloist.State{Active: true, Status: soloist.Playing}
			}

			out, errOut, err := executeSplit(t, tt.command)
			if err != nil || out != "" || errOut != "" {
				t.Fatalf("spot-go %s = %v, wrote %q and %q, want nothing", tt.command, err, out, errOut)
			}
			if h.waits != 1 {
				t.Errorf("spot-go %s waited %d times for another run, want 1", tt.command, h.waits)
			}
			if !slices.Equal(own.calls, tt.want) {
				t.Errorf("Soloist got %v, want %v", own.calls, tt.want)
			}
			if len(h.start.calls) != 0 || h.logins != 0 {
				t.Errorf("spot-go %s started Soloist (%v) or logged in (%d times)", tt.command, h.start.calls, h.logins)
			}
		})
	}
}

func TestPlaybackFailsWhileAnotherRunStartsSoloistTooLong(t *testing.T) {
	own := notRunning()
	h := fakePlayback(t, own, &fakeWebAPI{})
	h.waitErr = soloist.ErrStarting

	_, errOut, err := executeSplit(t, "toggle")
	want := "fail to wait for Soloist: another run of spot-go is starting Soloist"
	if err == nil || err.Error() != want || errOut != "Error: "+want+"\n" {
		t.Fatalf("spot-go toggle = %v, wrote %q, want %q", err, errOut, want)
	}
	if len(own.calls) != 0 || h.logins != 0 {
		t.Errorf("spot-go toggle asked Soloist %v and logged in %d times, want neither", own.calls, h.logins)
	}
}

func TestPlaybackGoesToTheSoloistAnotherRunStarted(t *testing.T) {
	for _, tt := range []struct {
		command string
		status  string
		want    []string
	}{
		// As two presses of a key bound to toggle: the second one pauses
		// what the first one played.
		{"toggle", soloist.Playing, []string{"state", "state", "pause"}},
		{"play", soloist.Paused, []string{"state", "state", "play"}},
		{"play", soloist.Playing, []string{"state", "state"}},
	} {
		t.Run(tt.command+" "+tt.status, func(t *testing.T) {
			own := notRunning()
			api := &fakeWebAPI{}
			h := fakePlayback(t, own, api)
			h.start.launchErr = soloist.ErrRunning
			h.start.onLaunch = func() {
				own.err, own.state = nil, soloist.State{Active: true, Status: tt.status}
			}

			out, errOut, err := executeSplit(t, tt.command)
			if err != nil || out != "" || errOut != "" {
				t.Fatalf("spot-go %s = %v, wrote %q and %q, want nothing", tt.command, err, out, errOut)
			}
			if !slices.Equal(own.calls, tt.want) {
				t.Errorf("Soloist got %v, want %v", own.calls, tt.want)
			}
			if want := []string{"launch"}; !slices.Equal(h.start.calls, want) {
				t.Errorf("spot-go %s did %v to Soloist, want %v", tt.command, h.start.calls, want)
			}
			if sent := api.sent(); len(sent) != 0 {
				t.Errorf("Spotify got %v, want nothing", sent)
			}
		})
	}
}

func TestPlaybackStopsTheSoloistItStartedWhenInterrupted(t *testing.T) {
	for _, tt := range []struct {
		name  string
		start fakeStarter
		// calls is what the play did to Soloist, after Launch, which
		// itself stops the Soloist it launches when interrupted.
		calls []string
	}{
		{"as it launches", fakeStarter{launchHangs: true}, nil},
		{"as Spotify lists it", fakeStarter{}, []string{"stop"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			api := &fakeWebAPI{listLag: 1 << 30}
			h := fakePlayback(t, notRunning(), api)
			listEvery = time.Hour
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			start := tt.start
			start.api = api
			start.onLaunch = cancel
			*h.start = start

			if _, _, err := executeSplitIn(t, ctx, "play"); !errors.Is(err, context.Canceled) {
				t.Fatalf("interrupted spot-go play = %v, want %v", err, context.Canceled)
			}
			if want := append([]string{"launch"}, tt.calls...); !slices.Equal(h.start.calls, want) {
				t.Errorf("interrupted spot-go play did %v to Soloist, want %v", h.start.calls, want)
			}
			if sent := api.sent(); len(sent) != 0 {
				t.Errorf("Spotify got %v, want nothing", sent)
			}
		})
	}
}

func TestPlaybackWarnsWhenTheSoloistItStartedLosesTheMediaKeys(t *testing.T) {
	api := &fakeWebAPI{}
	h := fakePlayback(t, notRunning(), api)
	h.start.leaveErr = errors.New("fail to find spot-go")

	out, errOut, err := executeSplit(t, "play")
	want := "Warning: the media keys won't reach the music Soloist plays: fail to find spot-go\n"
	if err != nil || out != "" || errOut != want {
		t.Fatalf("spot-go play = %v, wrote %q and %q, want %q on standard error", err, out, errOut, want)
	}
	if want := []string{"PUT me/player/play?device_id=spot-go"}; !slices.Equal(api.sent(), want) {
		t.Errorf("Spotify got %v, want %v", api.sent(), want)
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
