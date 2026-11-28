package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"

	"github.com/spf13/cobra"
	"github.com/spot-go/spot-go/internal/spotify"
)

type (
	// statusJSON is what `spot-go status --json` prints. Its values follow
	// the Spotify Web API's: repeat is off, context or track, and
	// currently_playing_type is track, episode, ad or unknown, or both are
	// empty when Spotify plays on no device. Device, Context and Item are
	// null when Spotify doesn't say.
	statusJSON struct {
		Playing              bool               `json:"playing"`
		CurrentlyPlayingType string             `json:"currently_playing_type"`
		ProgressMs           int64              `json:"progress_ms"`
		Shuffle              bool               `json:"shuffle"`
		Repeat               spotify.Repeat     `json:"repeat"`
		Device               *statusDeviceJSON  `json:"device"`
		Context              *statusContextJSON `json:"context"`
		Item                 *statusItemJSON    `json:"item"`
	}

	statusDeviceJSON struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Type string `json:"type"`
		// VolumePercent is null when the device doesn't let Spotify change
		// its volume.
		VolumePercent *int `json:"volume_percent"`
	}

	statusContextJSON struct {
		Type string `json:"type"`
		URI  string `json:"uri"`
	}

	statusItemJSON struct {
		Type       string   `json:"type"`
		URI        string   `json:"uri"`
		Name       string   `json:"name"`
		Artists    []string `json:"artists"`
		Album      string   `json:"album"`
		Show       string   `json:"show"`
		DurationMs int64    `json:"duration_ms"`
		ArtworkURL string   `json:"artwork_url"`
	}
)

const (
	nothingPlaying = "Nothing is playing"

	// progressBarWidth is how many columns the bar of the Progress line
	// takes, and barFilled, barHalf and barEmpty draw it.
	progressBarWidth = 20
	barFilled        = "━"
	barHalf          = "╸"
	barEmpty         = "─"
)

var (
	statusAsJSON bool

	statusCmd = &cobra.Command{
		Use:   "status",
		Short: "Show what Spotify is playing",
		Long: `Show what Spotify is playing, on any device: the song and its artists and
album, or the episode and its podcast, how far it played, the device, its
volume, and shuffle and repeat.

It uses the Spotify login of spot-go, so log in with spot-go first. It runs
while spot-go runs too.`,
		Example: `  spot-go status
  spot-go status --json | jq -r '.item.name // empty'`,
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		SilenceUsage:      true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return withSpotify(cmd, func(ctx context.Context, client *spotify.Client) error {
				status, err := client.Status(ctx)
				if err != nil {
					return fmt.Errorf("fail to ask Spotify what plays: %w", err)
				}
				if statusAsJSON {
					return writeStatusJSON(cmd.OutOrStdout(), status)
				}
				return writeStatus(cmd.OutOrStdout(), status)
			})
		},
	}
)

func init() {
	statusCmd.Flags().BoolVar(&statusAsJSON, "json", false, "print the status as JSON")
	rootCmd.AddCommand(statusCmd)
}

// writeStatus writes s for people to read, one line for each thing it
// shows: what plays, its artists and album, or its podcast, how far it
// played, and the device.
func writeStatus(w io.Writer, s spotify.Status) error {
	var lines [][2]string
	add := func(label, value string) {
		if value = printable(value); value != "" {
			lines = append(lines, [2]string{label, value})
		}
	}

	state := "Paused"
	if s.Playing {
		state = "Playing"
	}
	switch item := s.Item; {
	case item != nil:
		name := item.Name
		if printable(name) == "" {
			name = "Unknown"
		}
		add(state, name)
		if item.Kind == spotify.KindEpisode {
			add("Podcast", item.Show)
		} else {
			label := "Artist"
			if len(item.Artists) > 1 {
				label = "Artists"
			}
			add(label, strings.Join(item.Artists, ", "))
			add("Album", item.Album)
		}
		add("Progress", progress(s.Progress, item.Duration))
	case s.Kind == "ad":
		add(state, "An ad")
	case !s.Playing:
		lines = append(lines, [2]string{nothingPlaying, ""})
	default:
		// Spotify plays something it doesn't name.
		add(state, "Unknown")
	}
	if d := s.Device; d != nil {
		add("Device", device(*d))
		add("Shuffle", onOff(s.Shuffle))
		add("Repeat", repeat(s.Repeat))
	}

	width := 0
	for _, l := range lines {
		if l[1] != "" {
			width = max(width, len(l[0]))
		}
	}
	var b strings.Builder
	for _, l := range lines {
		if l[1] == "" {
			b.WriteString(l[0] + "\n")
			continue
		}
		fmt.Fprintf(&b, "%-*s  %s\n", width, l[0], l[1])
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func writeStatusJSON(w io.Writer, s spotify.Status) error {
	out := statusJSON{
		Playing:              s.Playing,
		CurrentlyPlayingType: s.Kind,
		ProgressMs:           s.Progress.Milliseconds(),
		Shuffle:              s.Shuffle,
		Repeat:               s.Repeat,
	}
	if d := s.Device; d != nil {
		out.Device = &statusDeviceJSON{ID: string(d.ID), Name: d.Name, Type: d.Type}
		if d.SupportsVolume {
			volume := d.Volume
			out.Device.VolumePercent = &volume
		}
	}
	if c := s.Context; c != nil {
		out.Context = &statusContextJSON{Type: c.Type, URI: string(c.URI)}
	}
	if i := s.Item; i != nil {
		out.Item = &statusItemJSON{
			Type:       i.Kind,
			URI:        string(i.URI),
			Name:       i.Name,
			Artists:    i.Artists,
			Album:      i.Album,
			Show:       i.Show,
			DurationMs: i.Duration.Milliseconds(),
			ArtworkURL: i.Artwork,
		}
		if out.Item.Artists == nil {
			out.Item.Artists = []string{}
		}
	}
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	return e.Encode(out)
}

// progress is how far something that lasts duration played, as a bar and
// the time, such as ━━━━━━━━╸─────────── - 1:40 / 3:45. Without a
// duration, it is the time it played, with no bar.
func progress(played, duration time.Duration) string {
	played = max(played, 0)
	if duration <= 0 {
		return clock(played)
	}
	played = min(played, duration)
	return progressBar(played, duration) + " - " + clock(played) + " / " + clock(duration)
}

// progressBar is a bar progressBarWidth columns wide, drawn as the player's,
// filled for played out of duration in steps of half a column.
func progressBar(played, duration time.Duration) string {
	halves := int(max(0, min(2*progressBarWidth, 2*progressBarWidth*int64(played)/int64(duration))))
	bar := strings.Repeat(barFilled, halves/2)
	if halves%2 == 1 {
		bar += barHalf
	}
	return bar + strings.Repeat(barEmpty, progressBarWidth-halves/2-halves%2)
}

// clock is d as minutes and seconds, such as 3:05, or with hours, such as
// 1:02:03.
func clock(d time.Duration) string {
	s := int(d / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// device is the name of d, with its type and volume, such as
// Pixel 7 (Smartphone, volume 55%).
func device(d spotify.StatusDevice) string {
	var about []string
	if d.Type != "" {
		about = append(about, d.Type)
	}
	if d.SupportsVolume {
		about = append(about, fmt.Sprintf("volume %d%%", d.Volume))
	}
	name := d.Name
	if name == "" {
		name = string(d.ID)
	}
	if len(about) == 0 {
		return name
	}
	return name + " (" + strings.Join(about, ", ") + ")"
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// repeat names the repeat mode as the player's notices do, or is empty when
// Spotify doesn't say.
func repeat(r spotify.Repeat) string {
	switch r {
	case spotify.RepeatOff:
		return "off"
	case spotify.RepeatContext:
		return "on"
	case spotify.RepeatTrack:
		return "one"
	}
	return ""
}

// printable is s on one line, without the control characters a name could
// have, such as the escape sequences a terminal would run.
func printable(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s))
}
