package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/spf13/cobra"
	"github.com/spot-go/spot-go/internal/soloist"
	"github.com/spot-go/spot-go/internal/spotify"
	"github.com/spot-go/spot-go/internal/ui/styles"
	libspotify "github.com/zmb3/spotify/v2"
)

type (
	// deviceJSON is a device as `spot-go devices --json` prints it. Its
	// names follow the Spotify Web API's.
	deviceJSON struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		Type         string `json:"type"`
		IsActive     bool   `json:"is_active"`
		IsRestricted bool   `json:"is_restricted"`
		// VolumePercent is null when the device doesn't let Spotify change
		// its volume.
		VolumePercent *int `json:"volume_percent"`
	}

	// switchTarget is a device the playback can move to.
	switchTarget struct {
		spotify.Device
		// start is true for spot-go's own device while its Soloist doesn't
		// run on this computer: the move starts it, as play does.
		start bool
	}
)

const (
	// noDevicesFound is what devices writes when Spotify lists none.
	noDevicesFound = "No devices found: open Spotify on a phone, a computer or a speaker, or run spot-go"
	// cantBeControlled is what devices writes, as the player's list does,
	// for a device that takes no commands from the Web API, and notRunningNote
	// for spot-go's own device while its Soloist doesn't run.
	cantBeControlled = "can't be controlled"
	notRunningNote   = "not running"
	// completeTimeout is how long the shell completion of devices waits for
	// Spotify to list them.
	completeTimeout = 5 * time.Second
)

var (
	errOwnNotSetUp = errors.New("Soloist isn't set up to play on this computer: run spot-go to set it up")

	devicesAsJSON  bool
	devicesVerbose bool

	devicesCmd = &cobra.Command{
		Use:   "devices [device]",
		Short: "List the devices Spotify can play on, or move the playback to one",
		Long: `List the devices of your account that Spotify can play on, as the Spotify
app does to connect to one, numbered: the one Spotify plays on first, marked
with *, and then the others, with their kind, such as Computer, Smartphone
or Speaker, and their volume. spot-go's own device is spot-go@ and the name
of the computer, and it shows "not running" while its Soloist doesn't run
on this computer, as when spot-go isn't open. Devices that take no commands
from apps show "can't be controlled".

With a device, it moves the playback there, as connecting to a device does
in the Spotify app: what plays goes on playing there, and a pause stays
paused. Give the number the list shows, or name the device in full, or by a
part of its name that no other device has, in any case, or by its ID, from
--json. Moving the playback to spot-go's own device while its Soloist
doesn't run starts one, as play does, which keeps running once the command
ends, with spot-go in the background. It prints nothing, and does nothing
when Spotify plays there already. With -v, it then shows what Spotify
plays, as status does, once Spotify reports the move, or after 10 seconds
what Spotify reports then, with a warning.

The Spotify Web API only lists the devices that are online with your
account: unlike the Spotify app, it doesn't find the speakers and TVs of
the local network that are asleep.

It uses the Spotify login of spot-go, so log in with spot-go first. It runs
while spot-go runs too.`,
		Example: `  spot-go devices
  spot-go devices 2
  spot-go devices "Pixel 7"
  spot-go devices pixel -v
  spot-go devices --json | jq -r '.[] | select(.is_active) | .name'`,
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: completeDevices,
		SilenceUsage:      true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				if devicesVerbose {
					return errors.New("-v needs a device to move the playback to")
				}
				return listDevices(cmd, devicesAsJSON)
			}
			if devicesAsJSON {
				return errors.New("--json only lists the devices, and takes no device")
			}
			return moveTo(cmd, args[0], devicesVerbose)
		},
	}
)

func init() {
	devicesCmd.Flags().BoolVar(&devicesAsJSON, "json", false, "print the devices as JSON")
	devicesCmd.Flags().BoolVarP(&devicesVerbose, "verbose", "v", false, "show what Spotify plays once the playback moved, as status does")
	rootCmd.AddCommand(devicesCmd)
}

// listDevices writes the devices Spotify can play on, the one it plays on
// first, for people to read, numbered, with spot-go's own device when
// Spotify doesn't list it, or as JSON, as Spotify lists them.
func listDevices(cmd *cobra.Command, asJSON bool) error {
	return spotifyRun(cmd, func(ctx context.Context, client *spotify.Client) error {
		ctx, cancel := context.WithTimeout(ctx, requestTimeout)
		defer cancel()
		devices, err := client.Devices(ctx)
		if err != nil {
			return fmt.Errorf("fail to list your Spotify devices: %w", err)
		}
		if asJSON {
			return writeDevicesJSON(cmd.OutOrStdout(), activeFirst(devices))
		}
		targets := switchTargets(devices, ownRunning(ctx))
		return writeDevices(colorWriter(cmd.OutOrStdout(), os.Environ()), targets)
	})
}

// ownRunning reports whether spot-go's own Soloist runs on this computer,
// or may run, as when it doesn't answer within ownTimeout.
func ownRunning(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, ownTimeout)
	defer cancel()
	_, err := ownSoloist.State(ctx)
	return !errors.Is(err, soloist.ErrNotRunning)
}

// activeFirst is devices with the one Spotify plays on first, as the player
// lists them, and the others in the order Spotify gives them.
func activeFirst(devices []spotify.Device) []spotify.Device {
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

// writeDevices writes targets for people to read, one line for each, in
// columns: its number, from 1, a * for the one Spotify plays on, the name,
// the kind, such as Smartphone, and the volume, or that it can't be
// controlled, or that spot-go's own Soloist doesn't run, as the README
// shows. The * is green, which w drops when the output can't show it, as a
// colorprofile.Writer does.
func writeDevices(w io.Writer, targets []switchTarget) error {
	if len(targets) == 0 {
		_, err := io.WriteString(w, noDevicesFound+"\n")
		return err
	}

	rows := make([][3]string, len(targets))
	nameWidth, typeWidth := 0, 0
	for i, t := range targets {
		about := ""
		switch {
		case t.start:
			about = notRunningNote
		case !controllable(t.Device):
			about = cantBeControlled
		case t.SupportsVolume:
			about = fmt.Sprintf("volume %d%%", t.Volume)
		}
		rows[i] = [3]string{deviceName(t.Device), printable(t.Type), about}
		nameWidth = max(nameWidth, ansi.StringWidth(rows[i][0]))
		typeWidth = max(typeWidth, ansi.StringWidth(rows[i][1]))
	}

	numberWidth := len(strconv.Itoa(len(targets)))
	active := lipgloss.NewStyle().Foreground(styles.LipglossColorForegroundGreenSpotify).Render("*")
	var b strings.Builder
	for i, t := range targets {
		marker := " "
		if t.Active {
			marker = active
		}
		line := fmt.Sprintf("%*d %s ", numberWidth, i+1, marker) +
			padded(rows[i][0], nameWidth) + "  " + padded(rows[i][1], typeWidth) + "  " + rows[i][2]
		b.WriteString(strings.TrimRight(line, " ") + "\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func writeDevicesJSON(w io.Writer, devices []spotify.Device) error {
	out := make([]deviceJSON, len(devices))
	for i, d := range devices {
		out[i] = deviceJSON{
			ID:           string(d.ID),
			Name:         d.Name,
			Type:         d.Type,
			IsActive:     d.Active,
			IsRestricted: d.Restricted,
		}
		if d.SupportsVolume {
			volume := d.Volume
			out[i].VolumePercent = &volume
		}
	}
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	return e.Encode(out)
}

// deviceName is the name of d on one line, or its ID when it has none.
func deviceName(d spotify.Device) string {
	if name := printable(d.Name); name != "" {
		return name
	}
	if id := printable(string(d.ID)); id != "" {
		return id
	}
	return "Unknown"
}

// controllable reports whether the playback can move to d: Spotify doesn't
// let apps control a restricted device, nor one it gives no ID.
func controllable(d spotify.Device) bool {
	return !d.Restricted && d.ID != ""
}

// padded is s, padded with spaces to width columns.
func padded(s string, width int) string {
	return s + strings.Repeat(" ", max(width-ansi.StringWidth(s), 0))
}

// moveTo moves the playback to the device name names: see findTarget. While
// another run of spot-go, such as a play a moment before, starts spot-go's
// own Soloist, it waits for it, and moves the playback from there.
func moveTo(cmd *cobra.Command, name string, verbose bool) error {
	err := moveToOnce(cmd, name, verbose)
	if errors.Is(err, soloist.ErrRunning) {
		// Another run of spot-go started spot-go's own Soloist since this
		// one found none running: the move goes to that one.
		err = moveToOnce(cmd, name, verbose)
	}
	return err
}

func moveToOnce(cmd *cobra.Command, name string, verbose bool) error {
	if err := waitStart(cmd.Context()); err != nil {
		return fmt.Errorf("fail to wait for Soloist: %w", err)
	}
	ownRuns := ownRunning(cmd.Context())

	var (
		status spotify.Status
		// moved is true once the playback moved, or didn't need to, and
		// reported once status shows it.
		moved, reported bool
		left            error
	)
	err := spotifyRun(cmd, func(ctx context.Context, client *spotify.Client) error {
		var (
			to  switchTarget
			err error
		)
		status, to, err = findMove(ctx, client, name, ownRuns)
		switch {
		case err != nil:
			return err
		case !to.start && status.Device != nil && status.Device.ID == to.ID:
			// Spotify plays there already, as status shows.
			moved, reported = true, true
			return nil
		case !to.start && !controllable(to.Device):
			return fmt.Errorf("Spotify doesn't let apps control %s", deviceName(to.Device))
		}

		id := to.ID
		if to.start {
			id, left, err = moveToNewSoloist(ctx, client, status.Playing)
		} else {
			askCtx, cancel := context.WithTimeout(ctx, requestTimeout)
			err = client.Transfer(askCtx, id, status.Playing)
			cancel()
			if err != nil {
				err = fmt.Errorf("fail to move the playback to %s: %w", deviceName(to.Device), err)
			}
		}
		if err != nil || !verbose {
			moved = err == nil
			return err
		}
		moved = true
		ctx, cancel := context.WithTimeout(ctx, requestTimeout)
		defer cancel()
		status, reported, err = settledStatusWhen(ctx, client, func(s spotify.Status) bool {
			return s.Device != nil && s.Device.ID == id
		})
		return err
	})
	if left != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: the media keys won't reach the music Soloist plays: %v\n", left)
	}
	switch {
	case err != nil && moved:
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: the playback moved, but fail to show what Spotify plays: %v\n", err)
		return nil
	case err != nil:
		return err
	case !verbose:
		return nil
	}
	if !reported {
		fmt.Fprintln(cmd.ErrOrStderr(), "Warning: Spotify doesn't report the move yet, so this is what it reported last")
	}
	return writeStatus(colorWriter(cmd.OutOrStdout(), os.Environ()), status)
}

// findMove finds the device name names, among the devices Spotify lists and
// spot-go's own device, which runs on this computer when ownRuns, and asks
// Spotify what plays, to keep it playing, or paused, there. Asking takes
// requestTimeout at most.
func findMove(ctx context.Context, client *spotify.Client, name string, ownRuns bool) (spotify.Status, switchTarget, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	devices, err := client.Devices(ctx)
	if err != nil {
		return spotify.Status{}, switchTarget{}, fmt.Errorf("fail to list your Spotify devices: %w", err)
	}
	to, err := findTarget(switchTargets(devices, ownRuns), name)
	if err != nil {
		return spotify.Status{}, switchTarget{}, err
	}
	status, err := client.Status(ctx)
	if err != nil {
		return status, to, fmt.Errorf("fail to ask Spotify what plays: %w", err)
	}
	return status, to, nil
}

// switchTargets is the devices Spotify lists, the one it plays on first,
// and spot-go's own device, on this computer, when Spotify doesn't list it:
// as its Soloist doesn't run, when ownRuns is false. The move to spot-go's
// own device then starts it.
func switchTargets(devices []spotify.Device, ownRuns bool) []switchTarget {
	own := libspotify.ID(ownDevice())
	targets := make([]switchTarget, 0, len(devices)+1)
	listed := false
	for _, d := range activeFirst(devices) {
		t := switchTarget{Device: d}
		if own != "" && d.ID == own {
			// Spotify may list it a while after it stopped.
			t.start, listed = !ownRuns, true
		}
		targets = append(targets, t)
	}
	if !listed && (!ownRuns || own != "") {
		targets = append(targets, switchTarget{
			Device: spotify.Device{ID: own, Name: soloist.DeviceName(), Type: "Computer"},
			start:  !ownRuns,
		})
	}
	return targets
}

// findTarget finds the device name names among targets: the one with that
// ID, or else the one with that number, from 1, as devices lists them, or
// else that name, in any case, or else the only one whose name has name in
// it, in any case. It fails when none does, or more than one does.
func findTarget(targets []switchTarget, name string) (switchTarget, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return switchTarget{}, errors.New("name the device to move the playback to")
	}
	for _, t := range targets {
		if t.ID != "" && string(t.ID) == name {
			return t, nil
		}
	}
	if strings.Trim(name, "0123456789") == "" {
		n, err := strconv.Atoi(name)
		if err != nil || n < 1 || n > len(targets) {
			return switchTarget{}, fmt.Errorf("no device number %s: spot-go devices lists %d", name, len(targets))
		}
		return targets[n-1], nil
	}
	var exact, partial []switchTarget
	for _, t := range targets {
		switch device := deviceName(t.Device); {
		case strings.EqualFold(device, name):
			exact = append(exact, t)
		case strings.Contains(strings.ToLower(device), strings.ToLower(name)):
			partial = append(partial, t)
		}
	}
	matches := exact
	if len(matches) == 0 {
		matches = partial
	}
	switch len(matches) {
	case 0:
		return switchTarget{}, fmt.Errorf("no device matches %q: spot-go devices lists them", name)
	case 1:
		return matches[0], nil
	}
	names := make([]string, len(matches))
	for i, t := range matches {
		names[i] = fmt.Sprintf("%q", deviceName(t.Device))
	}
	return switchTarget{}, fmt.Errorf("%q matches %d devices, %s: name one in full, or by its ID, from spot-go devices --json",
		name, len(matches), strings.Join(names, ", "))
}

// moveToNewSoloist moves the playback to spot-go's own device, on this
// computer, while its Soloist doesn't run: it starts Soloist, as play does,
// and once Spotify lists it, moves the playback there, playing when
// playing. Soloist then keeps running once the command ends, with spot-go
// in the background on it: left is why spot-go couldn't start in the
// background. id is the device ID of that Soloist.
func moveToNewSoloist(ctx context.Context, client *spotify.Client, playing bool) (id libspotify.ID, left error, err error) {
	left, err = startOwn(ctx, func(device string) error {
		id = libspotify.ID(device)
		if err := waitListed(ctx, client, device); err != nil {
			return err
		}
		askCtx, cancel := context.WithTimeout(ctx, requestTimeout)
		defer cancel()
		if err := client.Transfer(askCtx, id, playing); err != nil {
			return fmt.Errorf("fail to move the playback to %s: %w", soloist.DeviceName(), err)
		}
		if playing {
			waitPlaying(ctx)
		}
		return nil
	}, errOwnNotSetUp)
	return id, left, err
}

// completeDevices completes the device of devices with the names of the
// devices Spotify lists, and spot-go's own device, with their kind. It
// completes nothing when Spotify doesn't list them within completeTimeout,
// as when spot-go isn't logged in.
func completeDevices(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}

	// spotifyRun has no timeout of its own, but for the context of the
	// command, which a shell waiting for the completion can't end.
	parent := cmd.Context()
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, completeTimeout)
	defer func() {
		cancel()
		cmd.SetContext(parent)
	}()
	cmd.SetContext(ctx)

	var names []cobra.Completion
	_ = spotifyRun(cmd, func(ctx context.Context, client *spotify.Client) error {
		devices, err := client.Devices(ctx)
		if err != nil {
			return err
		}
		for _, t := range switchTargets(devices, ownRunning(ctx)) {
			if controllable(t.Device) || t.start {
				names = append(names, cobra.CompletionWithDesc(deviceName(t.Device), printable(t.Type)))
			}
		}
		return nil
	})
	return names, cobra.ShellCompDirectiveNoFileComp
}
