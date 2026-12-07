package player

import (
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/spot-go/spot-go/internal/spotify"
)

// soWhatWithDevices plays So What on spot-go's own device, with a phone
// and a speaker the Web API can't control on the account too.
func soWhatWithDevices() *fakeAPI {
	api := soWhatOnSpotGo()
	api.volume = 50
	api.devices = []testDevice{
		{id: "pixel", name: "Pixel 7", kind: "Smartphone", volume: 80},
		{id: "speaker", name: "Living room", kind: "Speaker", restricted: true},
	}
	return api
}

func (h *harness) wantDevices(texts ...string) {
	h.t.Helper()

	if !h.player().devices.open {
		h.t.Fatalf("the list of devices is closed:\n%s", h.view())
	}
	h.wantView(append([]string{"╭─ " + devicesTitle + " ─"}, texts...)...)
}

func (h *harness) wantNoDevices() {
	h.t.Helper()

	if h.player().devices.open {
		h.t.Fatalf("the list of devices is open:\n%s", h.view())
	}
	h.dontWantView("╭─ " + devicesTitle + " ─")
}

// deviceRows are the lines inside the frame of the list of devices, without
// the frame.
func (h *harness) deviceRows() []string {
	h.t.Helper()

	lines := strings.Split(h.view(), "\n")
	for i, line := range lines {
		top := []rune(line)
		start, end := slices.Index(top, '╭'), slices.Index(top, '╮')
		if !strings.Contains(line, "╭─ "+devicesTitle) || start < 0 || end < start {
			continue
		}
		var rows []string
		for _, line := range lines[i+1:] {
			row := []rune(line)
			if len(row) <= end || row[start] == '╰' {
				return rows
			}
			rows = append(rows, strings.TrimRight(string(row[start+2:end-1]), " "))
		}
	}
	h.t.Fatalf("no list of devices:\n%s", h.view())
	return nil
}

func (h *harness) wantTransfers(want ...string) {
	h.t.Helper()

	if got := h.api.transferRequests(); !slices.Equal(got, want) {
		h.t.Fatalf("transfers = %q, want %q", got, want)
	}
}

// selectedDevice is the name of the selected device in the list.
func (h *harness) selectedDevice() string {
	p := h.player().devices
	if p.cursor >= len(p.devices) {
		return ""
	}
	return p.devices[p.cursor].Name
}

func TestDevicesListTheCurrentDeviceFirst(t *testing.T) {
	api := soWhatWithDevices()
	// Spotify lists spot-go first: the phone goes first once it plays.
	api.device, api.deviceName = "pixel", "Pixel 7"
	h := newHarnessWith(t, api, 120, 40)
	h.send(pollPlayback{})

	h.send(key("d"))

	want := []string{
		" Current device",
		"▂▅▃ Pixel 7         Smartphone",
		"",
		" Other devices",
		"    spot-go@laptop  Computer",
		"    Living room     Speaker     can't be controlled",
	}
	if got := h.deviceRows(); !slices.Equal(got, want) {
		t.Fatalf("rows = %q, want %q", got, want)
	}
	if got := h.selectedDevice(); got != "spot-go@laptop" {
		t.Fatalf("selected device = %q, want the first one Spotify doesn't play on", got)
	}
	h.wantDevices("↑/↓ move • enter switch • r reload • esc close")
}

func TestDevicesShowAPauseWithAQuietEqualizer(t *testing.T) {
	api := soWhatWithDevices()
	api.paused = true
	h := newHarnessWith(t, api, 120, 40)
	h.send(pollPlayback{})

	h.send(key("d"))

	if got := h.deviceRows()[1]; got != quietEqualizer+" spot-go@laptop  Computer" {
		t.Fatalf("current device = %q, want it with a quiet equalizer", got)
	}
}

func TestDevicesWithoutACurrentOne(t *testing.T) {
	api := newFakeAPI()
	api.devices = []testDevice{{id: "pixel", name: "Pixel 7", kind: "Smartphone"}}
	h := newHarnessWith(t, api, 120, 40)

	h.send(key("d"))

	want := []string{
		" " + devicesTitle,
		"    spot-go@laptop  Computer",
		"    Pixel 7         Smartphone",
	}
	if got := h.deviceRows(); !slices.Equal(got, want) {
		t.Fatalf("rows = %q, want %q", got, want)
	}
	if got := h.selectedDevice(); got != "spot-go@laptop" {
		t.Fatalf("selected device = %q, want the first one", got)
	}
}

func TestDevicesSayWhenThereAreNone(t *testing.T) {
	h := newHarness(t, 120, 40)
	h.send(key("d"))

	h.send(devicesLoaded{seq: h.player().devices.seq})

	h.wantDevices("No devices found.")
	h.send(key("enter"))
	h.wantTransfers()
}

func TestEnterSwitchesToTheSelectedDevice(t *testing.T) {
	h := newHarnessWith(t, soWhatWithDevices(), 120, 40)
	h.send(pollPlayback{})
	h.holdTimers = true

	h.send(key("d"))
	h.send(key("enter"))

	h.wantTransfers("pixel play=true")
	h.wantNoDevices()
	h.wantPlayerRow(0, "Switched to Pixel 7")
	h.wantPlayerRow(1, "80%")

	h.holdTimers = false
	h.send()
	h.wantPlayerRow(0, "on Pixel 7")

	// The tabs then play on the phone, as the Spotify app does.
	h.send(key("enter"))
	plays := h.api.playRequests()
	if len(plays) != 1 || plays[0].deviceID != "pixel" {
		t.Fatalf("plays = %+v, want one on the phone", plays)
	}
}

func TestSwitchKeepsAPausePaused(t *testing.T) {
	api := soWhatWithDevices()
	api.paused = true
	h := newHarnessWith(t, api, 120, 40)
	h.send(pollPlayback{})

	h.send(key("d"))
	h.send(key("enter"))

	h.wantTransfers("pixel play=false")
	h.wantPlayerRow(0, "on Pixel 7")
}

func TestSwitchBackToSpotGo(t *testing.T) {
	api := soWhatOnPixel()
	h := newHarnessWith(t, api, 120, 40)
	h.send(pollPlayback{})

	h.send(key("d"))
	if got := h.selectedDevice(); got != "spot-go@laptop" {
		t.Fatalf("selected device = %q, want spot-go", got)
	}
	h.send(key("enter"))

	h.wantTransfers(testDeviceID + " play=true")
	h.dontWantPlayerRow(0, " on ")
	if !h.player().ownPlaying() {
		t.Fatal("spot-go doesn't play, want it to, so quitting asks whether to keep playing")
	}
}

func TestPollsRightAfterASwitchKeepTheNewDevice(t *testing.T) {
	h := newHarnessWith(t, soWhatWithDevices(), 120, 40)
	h.send(pollPlayback{})
	h.send(key("d"))
	h.send(key("enter"))
	h.wantPlayerRow(0, "on Pixel 7")

	// Spotify can take a moment to report the move.
	h.api.set(func(f *fakeAPI) { f.device, f.deviceName = testDeviceID, "spot-go@laptop" })
	h.send(pollPlayback{})
	h.wantPlayerRow(0, "on Pixel 7")
	h.send(key("enter"))
	if plays := h.api.playRequests(); len(plays) != 1 || plays[0].deviceID != "pixel" {
		t.Fatalf("plays = %+v, want one on the phone", plays)
	}

	m := h.player()
	m.deviceSwitch.at = time.Now().Add(-followGrace)
	h.model = m
	h.send(pollPlayback{})
	h.dontWantPlayerRow(0, " on ")
}

func TestVolumeAndModesRightAfterASwitchGoToTheNewDevice(t *testing.T) {
	api := soWhatWithDevices()
	h := newHarnessWith(t, api, 120, 40)
	h.send(pollPlayback{})
	h.send(key("d"))
	h.send(key("enter"))
	h.wantPlayerRow(0, "on Pixel 7")

	// Spotify can take a moment to report the move.
	h.api.set(func(f *fakeAPI) { f.reportedDevice, f.reportedName = testDeviceID, "spot-go@laptop" })
	h.send(key("+"))
	h.send(key("ctrl+s"))

	// From the volume of the phone, not spot-go's 50%.
	h.wantVolumes("pixel", "85")
	h.wantModes("shuffle=true")
	if got := api.soloistModeRequests(); len(got) != 0 {
		t.Fatalf("Soloist mode changes = %q, want none: Spotify plays on the phone", got)
	}
}

func TestSwitchConfirmsTheNewDevice(t *testing.T) {
	api := soWhatWithDevices()
	api.shuffle = true
	h := newHarnessWith(t, api, 120, 40)
	m := h.player()
	m.startPolls = 3
	h.model = m
	h.send(pollPlayback{})

	h.send(key("d"))
	h.send(key("enter"))

	if got := h.player().playerBar; got.device != "pixel" || got.volume != 80 || !got.shuffle {
		t.Fatalf("player bar = %+v, want the phone, its volume and shuffle as Spotify reports them", got)
	}
}

func TestSwitchFailureShowsInTheList(t *testing.T) {
	api := soWhatWithDevices()
	api.transferStatus = 404
	h := newHarnessWith(t, api, 120, 40)
	h.send(pollPlayback{})

	h.send(key("d"))
	h.send(key("enter"))

	h.wantDevices("Fail to switch to Pixel 7: Device not found")
	h.dontWantPlayerRow(0, " on ")

	// Closed while the move runs, the list leaves its failure to the
	// player.
	h.holdTimers = true
	h.send(key("enter"), key("esc"))
	h.wantNoDevices()
	h.wantPlayerRow(0, "Fail to switch to Pixel 7: Device not found")
	h.wantTransfers("pixel play=true", "pixel play=true")
}

func TestSwitchLeavesAListOpenedAgainOpen(t *testing.T) {
	h := newHarnessWith(t, soWhatWithDevices(), 120, 40)
	h.send(pollPlayback{})
	h.holdTimers = true
	h.send(key("d"))
	// A move to the phone that Spotify takes long to answer.
	m := h.player()
	m.deviceSwitch = deviceSwitch{seq: 7, busy: true, device: m.devices.devices[m.devices.cursor], opens: m.devices.opens}
	h.model = m

	h.send(key("d"))
	h.send(key("d"))
	lists := 0
	h.api.set(func(f *fakeAPI) { lists = f.deviceRequests })
	h.api.set(func(f *fakeAPI) { f.device, f.deviceName = "pixel", "Pixel 7" })
	h.send(deviceSwitched{seq: 7, device: m.deviceSwitch.device})

	h.wantDevices("Pixel 7")
	h.api.set(func(f *fakeAPI) { lists = f.deviceRequests - lists })
	if lists != 1 {
		t.Fatalf("listed the devices %d times after the move, want once more", lists)
	}
	if got := h.player().devices.devices[0]; got.ID != "pixel" || !got.Active {
		t.Fatalf("first device = %+v, want the phone, where Spotify plays now", got)
	}
	h.wantPlayerRow(0, "Switched to Pixel 7")
}

func TestDevicesWithoutANameShowTheirID(t *testing.T) {
	api := soWhatOnSpotGo()
	api.devices = []testDevice{{id: "abc123", kind: "Speaker"}}
	h := newHarnessWith(t, api, 120, 40)
	h.send(pollPlayback{})
	h.holdTimers = true

	h.send(key("d"))
	h.wantDevices("abc123")
	h.send(key("enter"))

	h.wantTransfers("abc123 play=true")
	h.wantPlayerRow(0, "Switched to abc123")
}

func TestRestrictedDevicesCantBeChosen(t *testing.T) {
	h := newHarnessWith(t, soWhatWithDevices(), 120, 40)
	h.send(pollPlayback{})

	h.send(key("d"))
	h.send(key("down"))
	if got := h.selectedDevice(); got != "Living room" {
		t.Fatalf("selected device = %q, want the speaker", got)
	}
	h.send(key("enter"))

	h.wantTransfers()
	h.wantDevices("Fail to switch to Living room: Spotify doesn't let")
}

func TestEnterOnTheCurrentDeviceClosesTheList(t *testing.T) {
	h := newHarnessWith(t, soWhatWithDevices(), 120, 40)
	h.send(pollPlayback{})
	h.holdTimers = true

	h.send(key("d"))
	h.send(key("up"), key("enter"))

	h.wantTransfers()
	h.wantNoDevices()
	h.wantPlayerRow(0, "Already on spot-go@laptop")
}

func TestDevicesReload(t *testing.T) {
	api := soWhatWithDevices()
	api.devicesStatus = 500
	h := newHarnessWith(t, api, 120, 40)
	h.send(pollPlayback{})

	h.send(key("d"))
	h.wantDevices("Fail to list the devices: Service unavailable")

	api.set(func(f *fakeAPI) {
		f.devicesStatus = 0
		f.devices = append(f.devices, testDevice{id: "tv", name: "TV", kind: "TV"})
	})
	h.send(key("r"))
	h.wantDevices("    TV ")
	h.dontWantView("Fail to list")
	if api.deviceRequests != 2 {
		t.Fatalf("device requests = %d, want 2", api.deviceRequests)
	}
}

func TestDevicesLoadedLateAreDropped(t *testing.T) {
	h := newHarnessWith(t, soWhatWithDevices(), 120, 40)
	h.send(key("d"))
	seq := h.player().devices.seq

	h.send(key("r"), devicesLoaded{seq: seq, devices: []spotify.Device{{ID: "old", Name: "Old phone"}}})
	h.dontWantView("Old phone")

	h.send(key("esc"), devicesLoaded{seq: h.player().devices.seq, devices: []spotify.Device{{ID: "old", Name: "Old phone"}}})
	h.wantNoDevices()
}

func TestKeysWhileTheDevicesShow(t *testing.T) {
	h := newHarnessWith(t, soWhatWithDevices(), 120, 40)
	h.send(pollPlayback{})
	h.send(key("d"))

	// The keys that control Spotify work.
	h.send(key("space"))
	h.wantPauses("")
	h.wantDevices()

	// The keys of the tab don't reach it, and the tabs stay.
	h.send(key("/"), key("s"), key("left"), key("right"))
	if got := h.playlists().list.FilterState(); got != list.Unfiltered {
		t.Fatalf("filter state = %v, want unfiltered", got)
	}
	if got := h.player().activeTab; got != playlistsTab {
		t.Fatalf("active tab = %d, want the Playlists tab", got)
	}
	h.send(tea.PasteMsg{Content: "x"})
	h.wantDevices()

	// ? shows the keys instead, and d the devices again.
	h.send(key("?"))
	h.wantNoDevices()
	h.wantKeyList("d", "switch the device Spotify plays on")
	h.send(key("d"))
	h.wantNoKeyList()
	h.wantDevices()

	h.send(key("d"))
	h.wantNoDevices()
	h.send(key("d"), key("esc"))
	h.wantNoDevices()
}

func TestDKeyIsTypedInSearches(t *testing.T) {
	h := newHarnessWith(t, soWhatWithDevices(), 120, 40)
	h.send(key("/"), key("d"))

	h.wantNoDevices()
	if got := h.playlists().list.FilterValue(); got != "d" {
		t.Fatalf("filter = %q, want d typed", got)
	}
}

func TestTabsPlayOnTheDeviceSpotifyPlaysOn(t *testing.T) {
	for _, tt := range []struct {
		name string
		api  func() *fakeAPI
		want string
	}{
		{"another device", soWhatOnPixel, "phone"},
		{"spot-go", soWhatWithDevices, testDeviceID},
		{"no device", newFakeAPI, testDeviceID},
		{"a device the Web API can't control", func() *fakeAPI {
			api := soWhatOnPixel()
			api.restricted = true
			return api
		}, testDeviceID},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarnessWith(t, tt.api(), 120, 40)
			h.send(pollPlayback{})

			h.send(key("enter"))

			if plays := h.api.playRequests(); len(plays) != 1 || plays[0].deviceID != tt.want {
				t.Fatalf("plays = %+v, want one on %s", plays, tt.want)
			}
		})
	}
}

func TestTabsPlayOnSpotGoWhenTheDeviceIsGone(t *testing.T) {
	api := soWhatOnPixel()
	api.gone = map[string]bool{"phone": true}
	h := newHarnessWith(t, api, 120, 40)
	h.send(pollPlayback{})
	h.wantPlayerRow(0, "on Pixel 7")

	h.send(key("enter"))

	plays := h.api.playRequests()
	if len(plays) != 2 || plays[0].deviceID != "phone" || plays[1].deviceID != testDeviceID {
		t.Fatalf("plays = %+v, want one on the phone, then one on spot-go", plays)
	}
	h.dontWantPlayerRow(0, " on ", "Fail")
	if !h.player().ownPlaying() {
		t.Fatal("spot-go doesn't play, want it to, so quitting asks whether to keep playing")
	}
}

func TestPlayOnSpotGoRightAfterASwitchShowsIt(t *testing.T) {
	h := newHarnessWith(t, soWhatWithDevices(), 120, 40)
	h.send(pollPlayback{})
	h.send(key("d"))
	h.send(key("enter"))
	h.wantPlayerRow(0, "on Pixel 7")

	// The phone leaves at once, so the play goes to spot-go.
	h.api.set(func(f *fakeAPI) { f.gone = map[string]bool{"pixel": true} })
	h.send(key("enter"))
	h.api.set(func(f *fakeAPI) {
		f.device, f.deviceName = testDeviceID, "spot-go@laptop"
		f.playingItem, f.playingName, f.playingArtist = "spotify:track:paranoid", "Paranoid", "Black Sabbath"
	})
	h.settle()
	h.send(pollPlayback{})

	// Spotify reports spot-go, so the player follows it.
	h.wantPlayerRow(0, "Paranoid — Black Sabbath")
	h.dontWantPlayerRow(0, " on ")
}

func TestTabsDontPlayOnSpotGoWhenSpotifyDoesntFindTheSong(t *testing.T) {
	api := soWhatOnPixel()
	api.playStatus = 404
	h := newHarnessWith(t, api, 120, 40)
	h.send(pollPlayback{})

	h.send(key("enter"))

	if plays := h.api.playRequests(); len(plays) != 1 || plays[0].deviceID != "phone" {
		t.Fatalf("plays = %+v, want one on the phone", plays)
	}
}

func TestShortDevicesListKeepsTheSelectedDevice(t *testing.T) {
	api := soWhatWithDevices()
	api.transferStatus = 404
	h := newHarnessWith(t, api, 120, 40)
	h.send(pollPlayback{})
	h.send(key("d"))
	h.send(key("enter"))
	m := h.player()

	for _, tt := range []struct {
		height int
		want   []string
	}{
		{3, []string{"Pixel 7"}},
		{4, []string{"Pixel 7", "Fail to switch"}},
		{12, []string{"Current device", "Pixel 7", "Living room", "Fail to switch", "Device not found"}},
	} {
		v := ansi.Strip(m.devicesView(60, tt.height))
		for _, want := range tt.want {
			if !strings.Contains(v, want) {
				t.Errorf("list %d lines high doesn't show %q:\n%s", tt.height, want, v)
			}
		}
	}
}

func TestPollsRightAfterASwitchDontPauseWhatPlays(t *testing.T) {
	h := newHarnessWith(t, soWhatWithDevices(), 120, 40)
	h.send(pollPlayback{})
	h.send(key("d"))
	h.send(key("enter"))
	h.wantPlayerRow(0, "⏸ So What", "on Pixel 7")

	// Spotify still reports spot-go, which the move paused.
	h.api.set(func(f *fakeAPI) { f.device, f.deviceName, f.paused = testDeviceID, "spot-go@laptop", true })
	h.send(pollPlayback{})

	h.wantPlayerRow(0, "⏸ So What", "on Pixel 7")
	if !h.player().nowPlaying.info.Playing {
		t.Fatal("Now Playing shows a pause, want it to follow the move")
	}
}

func TestDevicesFitEveryWindow(t *testing.T) {
	api := soWhatWithDevices()
	for i := range 12 {
		api.devices = append(api.devices, testDevice{
			id:   "d" + string(rune('a'+i)),
			name: strings.Repeat("Caixa de som 🔊 da sala ", i%3+1),
			kind: "Speaker",
		})
	}
	api.transferStatus = 404
	h := newHarnessWith(t, api, 120, 40)
	h.send(pollPlayback{})
	h.send(key("d"))
	h.send(key("end"), key("enter"))
	last := h.selectedDevice()

	for width := 30; width <= 140; width += 7 {
		for height := 10; height <= 40; height += 3 {
			h.send(tea.WindowSizeMsg{Width: width, Height: height})
			v := h.view()
			lines := strings.Split(v, "\n")
			for _, line := range lines {
				if w := lipgloss.Width(line); w > width {
					t.Fatalf("%dx%d: line %q is %d columns wide", width, height, line, w)
				}
			}
			if strings.Contains(strings.Join(strings.Fields(v), " "), tooSmallWindow) {
				continue
			}
			if len(lines) != height {
				t.Fatalf("%dx%d: view has %d lines:\n%s", width, height, len(lines), v)
			}
			if !strings.Contains(v, "╭─ "+devicesTitle) {
				t.Fatalf("%dx%d: no list of devices:\n%s", width, height, v)
			}
			if width >= 60 && !strings.Contains(ansi.Strip(v), strings.Fields(last)[0]) {
				t.Fatalf("%dx%d: the selected device doesn't show:\n%s", width, height, v)
			}
			if width >= 60 && !strings.Contains(v, "Fail to switch") {
				t.Fatalf("%dx%d: the failure doesn't show:\n%s", width, height, v)
			}
		}
	}
}
