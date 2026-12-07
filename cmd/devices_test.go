package cmd

import (
	"bytes"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/spf13/cobra"
	"github.com/spot-go/spot-go/internal/config"
	"github.com/spot-go/spot-go/internal/soloist"
	"github.com/spot-go/spot-go/internal/spotify"
)

const (
	// livingRoom is a speaker that takes no commands from apps, and pixel8
	// a second phone, as Spotify lists them.
	livingRoom = `{"id":"tv","is_active":false,"is_restricted":true,"name":"Living room","type":"TV","volume_percent":null}`
	pixel8     = `{"id":"pixel8","is_active":false,"name":"Pixel 8","type":"Smartphone","volume_percent":30}`
	pixel7a    = `{"id":"pixel7a","is_active":false,"name":"Pixel 7a","type":"Smartphone","volume_percent":30}`
)

// fakeDevices is fakePlayback, on a computer named host, so spot-go's own
// device is spot-go@host, as the fake Web API lists it.
func fakeDevices(t *testing.T, own *fakeSoloist, api *fakeWebAPI) *playbackHarness {
	t.Helper()
	old := config.Hostname
	config.Hostname = "host"
	t.Cleanup(func() { config.Hostname = old })
	return fakePlayback(t, own, api)
}

func TestWriteDevices(t *testing.T) {
	for _, tt := range []struct {
		name    string
		devices []spotify.Device
		want    string
	}{
		{"none", nil, noDevicesFound + "\n"},
		{
			"some",
			[]spotify.Device{
				{ID: "phone", Name: "Pixel 7", Type: "Smartphone", Active: true, Volume: 55, SupportsVolume: true},
				{ID: "mac", Name: "spot-go@macbook", Type: "Computer", Volume: 100, SupportsVolume: true},
				{ID: "tv", Name: "Living room", Type: "Speaker", Restricted: true, Volume: 20, SupportsVolume: true},
				{ID: "echo", Name: "Echo", Type: "Speaker"},
				{Name: "Unnamed ID", Type: "TV"},
				{ID: "kitchen", Name: "客厅\x1b[31m", Type: "Speaker"},
				{ID: "bare"},
			},
			`* Pixel 7          Smartphone  volume 55%
  spot-go@macbook  Computer    volume 100%
  Living room      Speaker     can't be controlled
  Echo             Speaker
  Unnamed ID       TV          can't be controlled
  客厅 [31m        Speaker
  bare
`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var b bytes.Buffer
			if err := writeDevices(&b, tt.devices); err != nil {
				t.Fatal(err)
			}
			if got := ansi.Strip(b.String()); got != tt.want {
				t.Errorf("devices =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestWriteDevicesColorsTheActiveOneOnlyOnATerminal(t *testing.T) {
	devices := []spotify.Device{{ID: "phone", Name: "Pixel 7", Type: "Smartphone", Active: true}}
	const green = "\x1b[38;2;29;185;84m*"
	for _, tt := range []struct {
		name   string
		env    []string
		colors bool
	}{
		{"terminal", []string{"TERM=xterm-256color", "COLORTERM=truecolor", "TTY_FORCE=1"}, true},
		{"NO_COLOR", []string{"TERM=xterm-256color", "COLORTERM=truecolor", "TTY_FORCE=1", "NO_COLOR=1"}, false},
		{"not a terminal", []string{"TERM=xterm-256color", "COLORTERM=truecolor"}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var b bytes.Buffer
			if err := writeDevices(colorWriter(&b, tt.env), devices); err != nil {
				t.Fatal(err)
			}
			got := b.String()
			if colored := strings.Contains(got, green); colored != tt.colors || !tt.colors && strings.Contains(got, "\x1b[3") {
				t.Fatalf("devices = %q, want colors: %v", got, tt.colors)
			}
			if want := "* Pixel 7  Smartphone\n"; ansi.Strip(got) != want {
				t.Fatalf("devices = %q, want %q", ansi.Strip(got), want)
			}
		})
	}
}

func TestWriteDevicesJSON(t *testing.T) {
	var b bytes.Buffer
	err := writeDevicesJSON(&b, []spotify.Device{
		{ID: "phone", Name: "Pixel 7", Type: "Smartphone", Active: true, Volume: 55, SupportsVolume: true},
		{ID: "tv", Name: "Living room", Type: "TV", Restricted: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `[
  {
    "id": "phone",
    "name": "Pixel 7",
    "type": "Smartphone",
    "is_active": true,
    "is_restricted": false,
    "volume_percent": 55
  },
  {
    "id": "tv",
    "name": "Living room",
    "type": "TV",
    "is_active": false,
    "is_restricted": true,
    "volume_percent": null
  }
]
`
	if b.String() != want {
		t.Errorf("devices --json =\n%s\nwant\n%s", b.String(), want)
	}

	b.Reset()
	if err := writeDevicesJSON(&b, nil); err != nil || b.String() != "[]\n" {
		t.Errorf("devices --json with no devices = %v, %q, want []", err, b.String())
	}
}

func TestDevicesListsTheActiveOneFirst(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"devices"}, `* spot-go@host  Speaker     volume 100%
  Pixel 7       Smartphone  volume 55%
  Living room   TV          can't be controlled
`},
		{[]string{"devices", "--json"}, `[
  {
    "id": "spot-go",
    "name": "spot-go@host",
    "type": "Speaker",
    "is_active": true,
    "is_restricted": false,
    "volume_percent": 100
  },
  {
    "id": "phone",
    "name": "Pixel 7",
    "type": "Smartphone",
    "is_active": false,
    "is_restricted": false,
    "volume_percent": 55
  },
  {
    "id": "tv",
    "name": "Living room",
    "type": "TV",
    "is_active": false,
    "is_restricted": true,
    "volume_percent": null
  }
]
`},
	} {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			api := &fakeWebAPI{device: "spot-go", playing: true, loaded: true, ownListed: true, others: []string{livingRoom}}
			h := fakeDevices(t, ownState(true, soloist.Playing), api)

			out, errOut, err := executeSplit(t, tt.args...)
			if err != nil || errOut != "" {
				t.Fatalf("spot-go %s = %v, wrote %q to standard error", strings.Join(tt.args, " "), err, errOut)
			}
			if out != tt.want {
				t.Errorf("spot-go %s wrote\n%s\nwant\n%s", strings.Join(tt.args, " "), out, tt.want)
			}
			if sent := api.sent(); len(sent) != 0 || h.logins != 1 || len(h.own.calls) != 0 {
				t.Errorf("spot-go %s sent %v, logged in %d times and did %v to Soloist, want only a login",
					strings.Join(tt.args, " "), sent, h.logins, h.own.calls)
			}
		})
	}
}

func TestDevicesMovesThePlayback(t *testing.T) {
	for _, tt := range []struct {
		name string
		own  *fakeSoloist
		api  *fakeWebAPI
		args []string
		want string
	}{
		{
			"by name", ownState(true, soloist.Playing),
			&fakeWebAPI{device: "spot-go", playing: true, loaded: true, ownListed: true},
			[]string{"Pixel 7"}, "PUT me/player phone play=true",
		},
		{
			"paused", ownState(true, soloist.Paused),
			&fakeWebAPI{device: "spot-go", loaded: true, ownListed: true},
			[]string{"Pixel 7"}, "PUT me/player phone play=false",
		},
		{
			"by a part of its name, in any case", ownState(true, soloist.Playing),
			&fakeWebAPI{device: "spot-go", playing: true, loaded: true, ownListed: true},
			[]string{"pix"}, "PUT me/player phone play=true",
		},
		{
			"by ID", notRunning(),
			&fakeWebAPI{device: "pixel8", playing: true, loaded: true, others: []string{pixel8}},
			[]string{"phone"}, "PUT me/player phone play=true",
		},
		{
			"by its full name, which another one has in its name", notRunning(),
			&fakeWebAPI{device: "pixel8", playing: true, loaded: true, others: []string{pixel8, pixel7a}},
			[]string{"pixel 7"}, "PUT me/player phone play=true",
		},
		{
			"to spot-go's own device, which runs", ownState(false, soloist.Idle),
			&fakeWebAPI{device: "phone", playing: true, loaded: true, ownListed: true},
			[]string{"spot-go@host"}, "PUT me/player spot-go play=true",
		},
		{
			"from no device", ownState(false, soloist.Idle),
			&fakeWebAPI{ownListed: true},
			[]string{"pixel"}, "PUT me/player phone play=false",
		},
		{
			"to a device in the middle of the list", notRunning(),
			&fakeWebAPI{device: "phone", playing: true, loaded: true, others: []string{livingRoom, pixel8}},
			[]string{"8"}, "PUT me/player pixel8 play=true",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := fakeDevices(t, tt.own, tt.api)

			args := append([]string{"devices"}, tt.args...)
			out, errOut, err := executeSplit(t, args...)
			if err != nil || out != "" || errOut != "" {
				t.Fatalf("spot-go %s = %v, wrote %q and %q, want nothing", strings.Join(args, " "), err, out, errOut)
			}
			if got := tt.api.sent(); !slices.Equal(got, []string{tt.want}) {
				t.Errorf("Spotify got %v, want %s", got, tt.want)
			}
			if h.waits != 1 || len(h.start.calls) != 0 {
				t.Errorf("waited %d times for Soloist, and did %v to it, want to wait once and start none", h.waits, h.start.calls)
			}
		})
	}
}

func TestDevicesDoesNothingOnTheDeviceSpotifyPlaysOn(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"devices", "pixel"}, ""},
		{[]string{"devices", "pixel", "-v"}, playingStatus},
	} {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			api := &fakeWebAPI{device: "phone", playing: true, loaded: true}
			fakeDevices(t, notRunning(), api)

			out, errOut, err := executeSplit(t, tt.args...)
			if err != nil || out != tt.want || errOut != "" {
				t.Fatalf("spot-go %s = %v, wrote %q and %q, want %q", strings.Join(tt.args, " "), err, out, errOut, tt.want)
			}
			if sent := api.sent(); len(sent) != 0 {
				t.Errorf("Spotify got %v, want nothing", sent)
			}
			if asks := api.asks(); asks != 1 {
				t.Errorf("asked Spotify %d times what plays, want once", asks)
			}
		})
	}
}

func TestDevicesFailsToMoveThePlayback(t *testing.T) {
	playing := func() *fakeWebAPI { return &fakeWebAPI{device: "phone", playing: true, loaded: true} }
	for _, tt := range []struct {
		name string
		api  *fakeWebAPI
		args []string
		want string
		// sent is what Spotify got.
		sent []string
	}{
		{"no match", playing(), []string{"kitchen"}, `no device matches "kitchen": spot-go devices lists them`, nil},
		{"no name", playing(), []string{" "}, "name the device to move the playback to", nil},
		{
			"two matches", &fakeWebAPI{device: "phone", playing: true, loaded: true, others: []string{pixel8}}, []string{"pixel"},
			`"pixel" matches 2 devices, "Pixel 7", "Pixel 8": name one in full, or by its ID, from spot-go devices --json`, nil,
		},
		{
			"a device that takes no commands", &fakeWebAPI{device: "phone", playing: true, loaded: true, others: []string{livingRoom}},
			[]string{"living"}, "Spotify doesn't let apps control Living room", nil,
		},
		{
			"Spotify refuses", &fakeWebAPI{playing: true, loaded: true, ownListed: true, transferStatus: http.StatusForbidden},
			[]string{"pixel"}, "fail to move the playback to Pixel 7: Forbidden", []string{"PUT me/player phone play=true"},
		},
		{
			"Spotify doesn't list them", &fakeWebAPI{listStatus: http.StatusInternalServerError},
			[]string{"pixel"}, "fail to list your Spotify devices: Internal Server Error", nil,
		},
		{
			"Spotify doesn't tell what plays", &fakeWebAPI{playerStatus: http.StatusInternalServerError},
			[]string{"pixel"}, "fail to ask Spotify what plays: Internal Server Error", nil,
		},
		{"-v without a device", playing(), []string{"-v"}, "-v needs a device to move the playback to", nil},
		{"--json with a device", playing(), []string{"--json", "pixel"}, "--json only lists the devices, and takes no device", nil},
		{"two devices", playing(), []string{"pixel", "spot-go"}, "accepts at most 1 arg(s), received 2", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fakeDevices(t, ownState(true, soloist.Paused), tt.api)

			args := append([]string{"devices"}, tt.args...)
			out, _, err := executeSplit(t, args...)
			if err == nil || err.Error() != tt.want || out != "" {
				t.Fatalf("spot-go %s = %v, wrote %q, want %s", strings.Join(args, " "), err, out, tt.want)
			}
			if got := tt.api.sent(); !slices.Equal(got, tt.sent) {
				t.Errorf("Spotify got %v, want %v", got, tt.sent)
			}
		})
	}
}

func TestDevicesStartsSoloistToMoveThePlaybackToIt(t *testing.T) {
	for _, tt := range []struct {
		name string
		api  *fakeWebAPI
		// unknownID is true when spot-go doesn't know the device ID of its
		// own Soloist yet, as before it first started.
		unknownID bool
		leaveErr  error
		args      []string
		want      string
		errOut    string
		// waits is how many times the move asked Soloist whether it
		// plays, once Spotify took it.
		waits int
	}{
		{
			"playing", &fakeWebAPI{device: "phone", playing: true, loaded: true, listLag: 1},
			false, nil, []string{"spot-go@host"}, "PUT me/player spot-go play=true", "", 2,
		},
		{
			"paused", &fakeWebAPI{device: "phone", loaded: true},
			false, nil, []string{"spot-go@host"}, "PUT me/player spot-go play=false", "", 0,
		},
		{
			// Spotify lists the Soloist that stopped a while longer.
			"listed", &fakeWebAPI{device: "phone", playing: true, loaded: true, ownListed: true},
			false, nil, []string{"spot-go"}, "PUT me/player spot-go play=true", "", 2,
		},
		{
			"with no device ID yet", &fakeWebAPI{device: "phone", playing: true, loaded: true},
			true, nil, []string{"spot-go@host"}, "PUT me/player spot-go play=true", "", 2,
		},
		{
			"without the media keys", &fakeWebAPI{device: "phone", playing: true, loaded: true},
			false, errors.New("no background"), []string{"spot-go@host"}, "PUT me/player spot-go play=true",
			"Warning: the media keys won't reach the music Soloist plays: no background\n", 2,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			own := notRunning()
			// It tells it plays the second time it is asked once it
			// started: the first time is before.
			own.playingAfter = 3
			h := fakeDevices(t, own, tt.api)
			h.start.leaveErr = tt.leaveErr
			if tt.unknownID {
				ownDevice = func() string { return "" }
			}

			args := append([]string{"devices"}, tt.args...)
			out, errOut, err := executeSplit(t, args...)
			if err != nil || out != "" || errOut != tt.errOut {
				t.Fatalf("spot-go %s = %v, wrote %q and %q, want %q to standard error", strings.Join(args, " "), err, out, errOut, tt.errOut)
			}
			if want := []string{"launch", "leave"}; !slices.Equal(h.start.calls, want) {
				t.Errorf("did %v to Soloist, want %v", h.start.calls, want)
			}
			if got := tt.api.sent(); !slices.Equal(got, []string{tt.want}) {
				t.Errorf("Spotify got %v, want %s", got, tt.want)
			}
			if got := len(own.calls) - 1; got != tt.waits {
				t.Errorf("asked Soloist %d times whether it plays, want %d", got, tt.waits)
			}
		})
	}
}

func TestDevicesFailsToStartSoloist(t *testing.T) {
	for _, tt := range []struct {
		name      string
		launchErr error
		api       *fakeWebAPI
		want      string
		calls     []string
	}{
		{"not set up", soloist.ErrNotSetUp, &fakeWebAPI{device: "phone", loaded: true}, errOwnNotSetUp.Error(), []string{"launch"}},
		{
			"refused", nil, &fakeWebAPI{device: "phone", loaded: true, transferStatus: http.StatusForbidden},
			"fail to move the playback to spot-go@host: Forbidden", []string{"launch", "stop"},
		},
		{"not listed", nil, &fakeWebAPI{device: "phone", loaded: true, listLag: 1000}, errOwnNotListed.Error(), []string{"launch", "stop"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := fakeDevices(t, notRunning(), tt.api)
			h.start.launchErr = tt.launchErr
			listAsks = 3

			out, _, err := executeSplit(t, "devices", "spot-go@host")
			if err == nil || err.Error() != tt.want || out != "" {
				t.Fatalf("spot-go devices spot-go@host = %v, wrote %q, want %s", err, out, tt.want)
			}
			if !slices.Equal(h.start.calls, tt.calls) {
				t.Errorf("did %v to Soloist, want %v", h.start.calls, tt.calls)
			}
		})
	}
}

func TestDevicesGoesToTheSoloistAnotherRunStarted(t *testing.T) {
	own := notRunning()
	api := &fakeWebAPI{device: "phone", playing: true, loaded: true}
	h := fakeDevices(t, own, api)
	h.start.launchErr = soloist.ErrRunning
	h.start.onLaunch = func() {
		own.err, own.state = nil, soloist.State{Active: false, Status: soloist.Idle}
		api.ownListed = true
	}

	out, errOut, err := executeSplit(t, "devices", "spot-go@host")
	if err != nil || out != "" || errOut != "" {
		t.Fatalf("spot-go devices spot-go@host = %v, wrote %q and %q, want nothing", err, out, errOut)
	}
	if want := []string{"launch"}; !slices.Equal(h.start.calls, want) {
		t.Errorf("did %v to Soloist, want %v", h.start.calls, want)
	}
	if want := []string{"PUT me/player spot-go play=true"}; !slices.Equal(api.sent(), want) {
		t.Errorf("Spotify got %v, want %v", api.sent(), want)
	}
	if h.waits != 2 {
		t.Errorf("waited %d times for Soloist, want twice", h.waits)
	}
}

func TestVerboseDevicesShowsTheStatusOnceSpotifyReportsTheMove(t *testing.T) {
	const notReported = "Warning: Spotify doesn't report the move yet, so this is what it reported last\n"
	for _, tt := range []struct {
		name     string
		api      *fakeWebAPI
		want     string
		errOut   string
		wantAsks int
	}{
		{"reported", &fakeWebAPI{device: "spot-go", playing: true, loaded: true, ownListed: true, lag: 2}, playingStatus, "", 1 + 3},
		{"not reported", &fakeWebAPI{device: "spot-go", loaded: true, ownListed: true, lag: 100}, pausedStatus, notReported, 1 + settlePolls},
		{
			"Spotify that stops answering",
			&fakeWebAPI{device: "spot-go", playing: true, loaded: true, ownListed: true, playerStatus: http.StatusInternalServerError, playerFailsAfter: 1},
			"", "Warning: the playback moved, but fail to show what Spotify plays: Internal Server Error\n", 2,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fakeDevices(t, ownState(true, soloist.Playing), tt.api)

			out, errOut, err := executeSplit(t, "devices", "pixel", "-v")
			if err != nil || errOut != tt.errOut {
				t.Fatalf("spot-go devices pixel -v = %v, wrote %q to standard error, want %q", err, errOut, tt.errOut)
			}
			if out != tt.want {
				t.Errorf("spot-go devices pixel -v wrote\n%s\nwant\n%s", out, tt.want)
			}
			if got := tt.api.asks(); got != tt.wantAsks {
				t.Errorf("asked Spotify %d times what plays, want %d", got, tt.wantAsks)
			}
		})
	}
}

func TestDevicesCompletesTheirNames(t *testing.T) {
	for _, tt := range []struct {
		name     string
		own      *fakeSoloist
		api      *fakeWebAPI
		loginErr error
		args     []string
		want     []string
	}{
		{
			"with spot-go's own device, which doesn't run", notRunning(),
			&fakeWebAPI{device: "phone", others: []string{livingRoom, pixel8}}, nil,
			[]string{""}, []string{"Pixel 7\tSmartphone", "Pixel 8\tSmartphone", "spot-go@host\tComputer"},
		},
		{
			"with spot-go's own device, which runs", ownState(true, soloist.Playing),
			&fakeWebAPI{device: "spot-go", ownListed: true}, nil,
			[]string{""}, []string{"spot-go@host\tSpeaker", "Pixel 7\tSmartphone"},
		},
		{"after a device", notRunning(), &fakeWebAPI{}, nil, []string{"pixel", ""}, nil},
		{"logged out", notRunning(), &fakeWebAPI{}, errLoggedOut, []string{""}, nil},
		{"Spotify fails", notRunning(), &fakeWebAPI{listStatus: http.StatusInternalServerError}, nil, []string{""}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := fakeDevices(t, tt.own, tt.api)
			h.loginErr = tt.loginErr

			args := append([]string{cobra.ShellCompRequestCmd, "devices"}, tt.args...)
			out, _, err := executeSplit(t, args...)
			if err != nil {
				t.Fatal(err)
			}
			got, directive, _ := strings.Cut(out, ":")
			if want := strings.Join(append(tt.want, ""), "\n"); got != want || !strings.HasPrefix(directive, "4\n") {
				t.Errorf("completes\n%s\nwant\n%s:4", out, want)
			}
		})
	}
}
