package player

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/spot-go/spot-go/internal/spotify"
	"github.com/spot-go/spot-go/internal/ui/styles"
	libspotify "github.com/zmb3/spotify/v2"
)

type (
	// devicePicker is the list of the devices Spotify can play on, which d
	// shows over the tab, as the Spotify app lists them to connect to: the
	// one Spotify plays on first, and then the others. enter moves the
	// playback to the selected one.
	devicePicker struct {
		open bool
		// seq tells the loads apart, so the devices an older one found
		// don't replace those of a newer one.
		seq int
		// opens counts the times the list opened, so a move of the playback
		// closes the list only when it is the one the move came from.
		opens   int
		loading bool
		loaded  bool
		devices []spotify.Device
		// cursor is the selected device, in devices.
		cursor int
		// err is why the devices couldn't load, or the playback couldn't
		// move to the selected one.
		err string
	}

	// deviceSwitch is the move of the playback to another device that runs,
	// or ran last.
	deviceSwitch struct {
		seq    int
		busy   bool
		device spotify.Device
		// opens is the devicePicker.opens of the list the move came from.
		opens int
		// at is when the move ended. For followGrace after it, Spotify may
		// still report the device it played on before.
		at time.Time
	}

	// activeDevice is the device Spotify plays on, as far as the player
	// knows, which the tabs play on: see playerContext.playDevice.
	activeDevice struct {
		id         libspotify.ID
		restricted bool
	}

	// playTarget is the device a play from a tab goes to, and spot-go's own
	// device, where it goes instead when Spotify doesn't find that one: see
	// play.
	playTarget struct {
		device, own libspotify.ID
	}

	devicesLoaded struct {
		seq     int
		devices []spotify.Device
		err     error
	}

	deviceSwitched struct {
		seq    int
		device spotify.Device
		err    error
	}

	// deviceConfirmed is what Spotify plays once it reported the device the
	// playback moved to.
	deviceConfirmed struct {
		seq     int
		plays   int
		playing spotify.NowPlaying
	}
)

const (
	devicesTitle      = "Devices"
	currentDevice     = "Current device"
	otherDevices      = "Other devices"
	lookingForDevices = "Looking for devices..."
	noDevices         = "No devices found. Open Spotify on a phone, a computer or a speaker, then press r."
	// devicesFrame is how many columns the frame of the list takes around
	// its lines: "│ " on the left and " │" on the right.
	devicesFrame = 4
	// devicesBorders is how many lines the frame of the list takes: its
	// top and bottom lines.
	devicesBorders = 2
	deviceGap      = "  "
	// restrictedNote is what a device that takes no commands from the Web
	// API says after its kind.
	restrictedNote = "can't be controlled"
	// minDevicesText is how wide the text under the devices wraps to, at
	// least, when the window has room.
	minDevicesText = 50
	// stalePlays is what plays, in a poll the player and the tabs don't
	// follow, never is.
	stalePlays = -1
)

var (
	errRestrictedDevice = errors.New("Spotify doesn't let apps control this device")

	devicesHints = []playerHint{
		{"↑/↓", "move"},
		{"enter", "switch"},
		{"r", "reload"},
		{"esc", "close"},
	}

	deviceChosenStyle = lipgloss.NewStyle().
				Background(styles.LipglossColorBackgroundGreenSpotify).
				Foreground(styles.LipglossColorBlack)
)

// playDevice is the device the tabs play on: the one Spotify plays on, as
// the Spotify app does, or else spot-go's own device, as when Spotify plays
// on no device, or on one that takes no commands from the Web API.
func (c playerContext) playDevice() libspotify.ID {
	if c.active != nil && c.active.id != "" && !c.active.restricted {
		return c.active.id
	}
	if c.playerDevice != nil {
		return c.playerDevice.ID
	}
	return ""
}

// playTarget is where a play from a tab goes. A tab reads it as the play
// starts, in Update, as the device Spotify plays on changes there.
func (c playerContext) playTarget() playTarget {
	t := playTarget{device: c.playDevice()}
	if c.playerDevice != nil {
		t.own = c.playerDevice.ID
	}
	return t
}

// play runs play with the device of t, and returns the device it played on.
// When Spotify doesn't find that device, as a phone whose Spotify app closed
// since it played, which Spotify can go on reporting as the one it plays on,
// it plays on spot-go's own device instead, as the Spotify app plays on
// itself then.
func (t playTarget) play(play func(device libspotify.ID) error) (libspotify.ID, error) {
	err := play(t.device)
	if t.own != "" && t.device != t.own && deviceNotFound(err) {
		return t.own, play(t.own)
	}
	return t.device, err
}

// deviceNotFound reports whether err is Spotify not finding the device to
// play on, as "Device not found", or "Player command failed: No active device
// found". Spotify answers 404 for a song or a playlist it doesn't find too.
func deviceNotFound(err error) bool {
	var apiErr libspotify.Error
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound &&
		strings.Contains(strings.ToLower(apiErr.Message), "device")
}

// followActive tells the tabs the device Spotify plays on, as the player
// shows it, so they play there.
func (m Model) followActive() {
	if m.active == nil {
		return
	}
	*m.active = activeDevice{id: m.playerBar.device, restricted: m.playerBar.restricted}
}

// openDevices shows the list of devices, and loads them again.
func (m Model) openDevices() (Model, tea.Cmd) {
	m.keyList = keyList{}
	m.devices = devicePicker{open: true, seq: m.devices.seq, opens: m.devices.opens + 1}
	return m.loadDevices()
}

// listedName is the name of d, as the list shows it, or its ID when it has
// none.
func listedName(d spotify.Device) string {
	if name := strings.TrimSpace(printable(d.Name)); name != "" {
		return name
	}
	if id := strings.TrimSpace(printable(string(d.ID))); id != "" {
		return id
	}
	return "Unknown"
}

// closed is p, closed.
func (p devicePicker) closed() devicePicker {
	return devicePicker{seq: p.seq, opens: p.opens}
}

func (m Model) loadDevices() (Model, tea.Cmd) {
	m.devices.seq++
	m.devices.loading, m.devices.err = true, ""
	seq, ctx, client := m.devices.seq, m.ctx, m.spotifyClient
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, playbackTimeout)
		defer cancel()

		devices, err := client.Devices(ctx)
		return devicesLoaded{seq: seq, devices: devices, err: err}
	}
}

func (m Model) devicesLoaded(msg devicesLoaded) Model {
	if !m.devices.open || msg.seq != m.devices.seq {
		return m
	}
	m.devices.loading = false
	if msg.err != nil {
		m.devices.err = "Fail to list the devices: " + errorText(msg.err)
		return m
	}
	// A reload keeps the device that was selected, while Spotify lists it.
	var selected libspotify.ID
	if p := m.devices; p.loaded && p.cursor < len(p.devices) {
		selected = p.devices[p.cursor].ID
	}
	m.devices.loaded = true
	m.devices.devices = sortedDevices(msg.devices)
	m.devices.cursor = firstOtherDevice(m.devices.devices)
	if i := slices.IndexFunc(m.devices.devices, func(d spotify.Device) bool { return d.ID == selected }); selected != "" && i >= 0 {
		m.devices.cursor = i
	}
	return m
}

// sortedDevices puts the device Spotify plays on first, as the Spotify app
// does, and keeps the order Spotify gives the others in.
func sortedDevices(devices []spotify.Device) []spotify.Device {
	sorted := slices.Clone(devices)
	slices.SortStableFunc(sorted, func(a, b spotify.Device) int {
		switch {
		case a.Active == b.Active:
			return 0
		case a.Active:
			return -1
		}
		return 1
	})
	return sorted
}

// firstOtherDevice is where the cursor starts: on the first device Spotify
// doesn't play on, as the list is there to move the playback to another
// one.
func firstOtherDevice(devices []spotify.Device) int {
	for i, d := range devices {
		if !d.Active {
			return i
		}
	}
	return 0
}

// devicesKey handles a key pressed while the list of devices shows, and
// reports whether it took it. d and esc hide the list, and the other keys
// that don't control Spotify don't reach the tab under it.
func (m Model) devicesKey(msg tea.KeyPressMsg) (Model, tea.Cmd, bool) {
	p := &m.devices
	switch msg.String() {
	case "d", "esc":
		m.devices = m.devices.closed()
	case "up":
		p.cursor = max(0, p.cursor-1)
	case "down":
		p.cursor = max(0, min(len(p.devices)-1, p.cursor+1))
	case "home", "pgup":
		p.cursor = 0
	case "end", "pgdown":
		p.cursor = max(0, len(p.devices)-1)
	case "r":
		m, cmd := m.loadDevices()
		return m, cmd, true
	case "enter":
		if p.cursor < len(p.devices) {
			m, cmd := m.switchDevice(p.devices[p.cursor])
			return m, cmd, true
		}
	case "left", "right":
		// The tab under the list doesn't show, so switching tabs would go
		// unseen.
	default:
		return m, nil, false
	}
	return m, nil, true
}

// switchDevice moves the playback to device, as picking it in the Spotify
// app does: what plays keeps playing there, and what is paused stays paused.
// The tabs then play there too. While a move runs, enter waits for it.
func (m Model) switchDevice(device spotify.Device) (Model, tea.Cmd) {
	switch {
	case m.deviceSwitch.busy:
		return m, nil
	case device.ID == "" || device.Restricted:
		m.devices.err = "Fail to switch to " + listedName(device) + ": " + errRestrictedDevice.Error()
		return m, nil
	case device.Active && device.ID == m.playerBar.device:
		m.devices = m.devices.closed()
		return m.notify("Already on "+listedName(device), false)
	}

	m.devices.err = ""
	m.deviceSwitch = deviceSwitch{seq: m.deviceSwitch.seq + 1, busy: true, device: device, opens: m.devices.opens}
	seq, play, ctx, client := m.deviceSwitch.seq, m.nowPlaying.info.Playing, m.ctx, m.spotifyClient
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, playbackTimeout)
		defer cancel()

		return deviceSwitched{seq: seq, device: device, err: client.Transfer(ctx, device.ID, play)}
	}
}

func (m Model) deviceSwitched(msg deviceSwitched) (Model, tea.Cmd) {
	if msg.seq != m.deviceSwitch.seq {
		return m, nil
	}
	m.deviceSwitch.busy = false
	name := listedName(msg.device)
	// The list the move came from, and not one opened again since, as to
	// look at the devices meanwhile.
	same := m.devices.open && m.devices.opens == m.deviceSwitch.opens
	if msg.err != nil {
		text := "Fail to switch to " + name + ": " + errorText(msg.err)
		if same {
			m.devices.err = text
			return m, nil
		}
		return m.notify(text, true)
	}

	m.deviceSwitch.at = time.Now()
	var reload tea.Cmd
	switch {
	case same:
		m.devices = m.devices.closed()
	case m.devices.open:
		// It shows the device Spotify played on before.
		m, reload = m.loadDevices()
	}
	b := &m.playerBar
	b.idle = false
	b.device, b.deviceName, b.restricted = msg.device.ID, name, false
	if !m.volume.changing() {
		b.volume, b.hasVolume = msg.device.Volume, msg.device.SupportsVolume
	}
	// Shuffle and repeat changed on the device Spotify played on before say
	// nothing about this one, and neither does the last play/pause.
	for i := range m.modes {
		m.modes[i].at = time.Time{}
	}
	m.toggle.settled++
	m, notice := m.notify("Switched to "+name, false)
	return m, tea.Batch(notice, reload, m.confirmSwitch(msg.seq, msg.device.ID))
}

// confirmSwitch reads what Spotify plays every confirmEvery, startPolls
// times at most, until Spotify reports the device the playback moved to, so
// the player shows its volume, shuffle and repeat at once.
func (m Model) confirmSwitch(seq int, device libspotify.ID) tea.Cmd {
	ctx, client, every, polls, plays := m.ctx, m.spotifyClient, m.confirmEvery, m.startPolls, *m.plays
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, playbackTimeout)
		defer cancel()

		for range polls {
			if wait(ctx, every) != nil {
				return nil
			}
			playing, err := client.NowPlaying(ctx)
			if err != nil {
				return nil
			}
			if playing.Device == device {
				return deviceConfirmed{seq: seq, plays: plays, playing: playing}
			}
		}
		return nil
	}
}

// deviceConfirmed shows what Spotify plays once it reported the device the
// playback moved to, as a poll would, unless a tab started playing since.
func (m Model) deviceConfirmed(msg deviceConfirmed) (Model, tea.Cmd) {
	if msg.seq != m.deviceSwitch.seq || m.deviceSwitch.busy || msg.plays != *m.plays {
		return m, nil
	}
	m = m.publishPolled(msg.playing)
	m = m.followPolled(msg.playing)
	return m, m.broadcast(playbackConfirmed{playing: msg.playing, plays: msg.plays, commandAt: m.nowPlaying.commandAt})
}

// hides reports whether playing is from before the move of the playback to
// another device, a moment ago: Spotify may still report the device it
// played on before.
func (s deviceSwitch) hides(playing spotify.NowPlaying) bool {
	return s.movedFrom(playing.Device)
}

// movedFrom reports whether device, where Spotify reports it plays, is one
// the playback moved from a moment ago, which Spotify may still report.
func (s deviceSwitch) movedFrom(device libspotify.ID) bool {
	return !s.busy && !s.at.IsZero() && time.Since(s.at) < followGrace && device != s.device.ID
}

// moved is state, where Spotify reports it plays, but on the device the
// playback moved to a moment ago when Spotify still reports the one it
// moved from, as a volume or mode change right after the move reads it:
// that change goes to the device the playback moved to.
func (s deviceSwitch) moved(state spotify.Playback) spotify.Playback {
	if s.movedFrom(state.Device) {
		state.Device, state.DeviceName = s.device.ID, s.device.Name
		state.Volume, state.SupportsVolume = s.device.Volume, s.device.SupportsVolume
	}
	return state
}

// devicesView is the list of devices in a frame at the center of an area
// width columns wide and height lines high, with its title in the top line
// of the frame and its keys in the bottom line, as the list of keys shows.
// When the list doesn't fit, it shows the lines around the selected device.
func (m Model) devicesView(width, height int) string {
	h := styles.Help()
	inner := max(0, width-devicesFrame)
	lines, status, selected := m.devicesLines(inner)
	// What the list is doing, or why it failed, shows first, and the
	// devices get the lines left, but for the selected one, which always
	// shows. When the room is short, the blank line between them goes
	// first.
	room := max(0, height-devicesBorders)
	statusRoom := room
	if selected >= 0 {
		statusRoom = max(0, room-1)
	}
	if len(status) > statusRoom && len(status) > 0 && status[0] == "" {
		status = status[1:]
	}
	status = status[:min(len(status), statusRoom)]
	shown := max(0, min(len(lines), room-len(status)))
	offset := 0
	if selected >= shown {
		// The selected device shows last, and the lines before it fill the
		// rest.
		offset = min(selected-shown+1, len(lines)-shown)
	}
	lines = append(lines[offset:offset+shown:offset+shown], status...)
	title := titleStyle.Render(devicesTitle)
	hints := fittingHints(h, devicesHints, inner-2)

	boxWidth := min(width, max(
		widest(lines)+devicesFrame,
		lipgloss.Width(title)+devicesFrame+2,
		lipgloss.Width(hints)+devicesFrame+2,
	))
	inner = max(0, boxWidth-devicesFrame)
	rows := []string{frameEdge("╭", "╮", boxWidth, title, "")}
	for _, line := range lines {
		line = fit(line, inner)
		rows = append(rows, frameStyle.Render("│")+" "+line+strings.Repeat(" ", max(0, inner-lipgloss.Width(line)))+" "+frameStyle.Render("│"))
	}
	rows = append(rows, frameEdge("╰", "╯", boxWidth, hints, ""))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, strings.Join(rows, "\n"))
}

// devicesLines are the lines of the list of devices, in at most width
// columns, the lines under them, and the line of the selected device, or -1
// when none shows: the device Spotify plays on under "Current device", and
// then the others, each with its kind, such as Computer or Smartphone. The
// lines under them say what the list is doing, or why it failed.
func (m Model) devicesLines(width int) ([]string, []string, int) {
	h := styles.Help()
	p := m.devices
	var lines []string
	selected := -1
	// text is how wide the text of the list is, which the status under it
	// wraps to.
	text := min(width, minDevicesText)
	if p.loaded {
		if len(p.devices) == 0 {
			lines = append(lines, wrapped(h.FullDesc.Render(noDevices), text)...)
		}
		nameWidth, typeWidth, noteWidth := 0, 0, 0
		for _, d := range p.devices {
			nameWidth = max(nameWidth, lipgloss.Width(listedName(d)))
			typeWidth = max(typeWidth, lipgloss.Width(printable(d.Type)))
			noteWidth = max(noteWidth, lipgloss.Width(deviceNote(d)))
		}
		// The name gets what the marker, the kind and the gaps leave.
		nameWidth = max(1, min(nameWidth, width-equalizerWidth-1-len(deviceGap)-typeWidth))
		rowWidth := min(width, equalizerWidth+1+nameWidth+len(deviceGap)+typeWidth+noteWidth)
		text = max(text, rowWidth)
		hasCurrent := len(p.devices) > 0 && p.devices[0].Active
		for i, d := range p.devices {
			switch {
			case i == 0 && hasCurrent:
				lines = append(lines, keySectionStyle.Render(currentDevice))
			case i == 1 && hasCurrent || i == 0 && !hasCurrent && len(p.devices) > 1:
				if i > 0 {
					lines = append(lines, "")
				}
				title := otherDevices
				if !hasCurrent {
					title = devicesTitle
				}
				lines = append(lines, keySectionStyle.Render(title))
			}
			if i == p.cursor {
				selected = len(lines)
			}
			lines = append(lines, m.deviceLine(d, i == p.cursor, nameWidth, typeWidth, rowWidth))
		}
	}

	var status string
	switch {
	case p.err != "":
		status = playbackErrorStyle.Render(printable(p.err))
	case m.deviceSwitch.busy:
		status = green("Switching to " + listedName(m.deviceSwitch.device) + "...")
	case p.loading:
		status = green(lookingForDevices)
	}
	var under []string
	if status != "" {
		if len(lines) > 0 {
			under = append(under, "")
		}
		under = append(under, wrapped(status, text)...)
	}
	return lines, under, selected
}

// deviceNote is what a device says after its kind: that the Web API can't
// control it, when it can't.
func deviceNote(d spotify.Device) string {
	if d.ID == "" || d.Restricted {
		return deviceGap + restrictedNote
	}
	return ""
}

// deviceLine is a device in the list, in at most width columns: the
// equalizer of the player when Spotify plays on it, its name and its kind. A
// device the Web API can't control says so. The selected one is lit, width
// columns wide.
func (m Model) deviceLine(d spotify.Device, chosen bool, nameWidth, typeWidth, width int) string {
	h := styles.Help()
	marker := strings.Repeat(" ", equalizerWidth)
	if d.Active {
		marker = quietEqualizer
		if m.nowPlaying.info.Playing {
			marker = equalizerFrames[0]
		}
	}
	name := fit(listedName(d), nameWidth)
	name += strings.Repeat(" ", max(0, nameWidth-lipgloss.Width(name)))
	kind := printable(d.Type)
	kind += strings.Repeat(" ", max(0, typeWidth-lipgloss.Width(kind)))
	note := deviceNote(d)
	if note == "" {
		kind = strings.TrimRight(kind, " ")
	}

	if chosen {
		line := fit(marker+" "+name+deviceGap+kind+note, width)
		return deviceChosenStyle.Render(line + strings.Repeat(" ", max(0, width-lipgloss.Width(line))))
	}
	switch {
	case !d.Active:
	case m.nowPlaying.info.Playing:
		marker, name = green(marker), titleStyle.Render(name)
	default:
		marker, name = dimStyle.Render(marker), titleStyle.Render(name)
	}
	return fit(marker+" "+name+deviceGap+h.FullDesc.Render(kind+note), width)
}

// wrapped cuts text into lines of at most width columns, at spaces when it
// can.
func wrapped(text string, width int) []string {
	if width <= 0 {
		return nil
	}
	lines := strings.Split(ansi.Wrap(text, width, ""), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return lines
}

// fittingHints shows as many of hints as fit in width columns, in order,
// leaving out the ones before the last from the end, so the last, such as
// esc, stays.
func fittingHints(h help.Styles, hints []playerHint, width int) string {
	for len(hints) > 0 {
		if line := hintText(h, hints); lipgloss.Width(line) <= width {
			return line
		}
		if len(hints) == 1 {
			return ""
		}
		hints = slices.Delete(slices.Clone(hints), len(hints)-2, len(hints)-1)
	}
	return ""
}
