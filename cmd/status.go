package cmd

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"charm.land/bubbles/v2/progress"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"
	"github.com/spot-go/spot-go/internal/spotify"
	"github.com/spot-go/spot-go/internal/ui/styles"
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
		// Queue is what plays next, with --queue, and left out without it.
		Queue []statusItemJSON `json:"queue,omitzero"`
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
	// queueHeading heads what plays next, with --queue, and nothingNext
	// takes its place when nothing does.
	queueHeading = "Queue"
	nothingNext  = "Nothing plays next"

	// queueMinColumns is how many columns the names and the artists of the
	// queue take at least, however narrow the terminal is.
	queueMinColumns = 8

	// queueLength is how many of the songs and episodes that play next
	// --queue shows at most. The Web API usually returns that many.
	queueLength = 20

	// progressBarWidth is how many columns the bar of the Progress line
	// takes.
	progressBarWidth = 20
)

var (
	statusAsJSON bool
	statusQueue  bool

	errAskNext = errors.New("fail to ask Spotify what plays next")

	// queueAgainAfter is how long status waits to ask Spotify again what
	// plays, and what plays next, when its answers don't agree on what
	// plays now.
	queueAgainAfter = 500 * time.Millisecond

	statusCmd = &cobra.Command{
		Use:   "status",
		Short: "Show what Spotify is playing",
		Long: `Show what Spotify is playing, on any device: the song and its artists and
album, or the episode and its podcast, how far it played, the device, its
volume, and shuffle and repeat.

In Ghostty, Kitty and iTerm2, when the terminal is at least 70 columns wide and
taller than the status, it also shows the cover of the album, or of the
episode, on the left.

With --queue, it also shows the next 20 songs and episodes in the queue,
numbered, with their artists, or their podcast, and how long they last. On a
terminal, it shortens the names and the artists that don't fit its width.
Spotify doesn't tell which ones were added to the queue, and which come from
the playlist, album or podcast.

With --line, it shows what plays on one line, for the status line of Claude
Code, or of another program that runs a command for it: the song and its
artists, or the episode and its podcast, and how far it played, such as

  🎧 ▶ Paranoid — Black Sabbath ███░░░░░░░ 1:00 / 2:48 🎧

▶ is a song or an episode that plays, and ⏸ one that is paused. It prints
nothing when nothing is playing. With COLUMNS set, as Claude Code sets it, it
keeps the line 4 columns narrower, as Claude Code asks, and shortens the name
and the artists that don't fit, with …. On a status line too narrow for 8
columns of them, it leaves out the last 🎧, then the bar, then the time. It
has the colors TERM allows, though its output isn't a terminal, but none with
NO_COLOR set.

A status line runs it often, so, unlike status, --line answers at once: it
keeps what Spotify answered, and counts how far it played since. Once the
answer is 5 seconds old, or the song ended, it shows it, and asks Spotify
again in the background, for the next run. When it has no answer, or one over
a minute old, it waits for the answer, up to 15 seconds, which it asks in the
background too, so the next run finds it when Claude Code ends this one. When
it can't ask in the background, or the run that asked kept no answer, it asks
Spotify itself. When it can't keep the answer, as when it can't write to its
cache folder, it still shows what plays, but says why on standard error. When
it can't tell what plays, as when spot-go isn't logged in, or Spotify doesn't
answer, it prints nothing, says why on standard error, and still exits with
status 0, so a status line script that runs it shows its other lines.

It uses the Spotify login of spot-go, so log in with spot-go first. It runs
while spot-go runs too.`,
		Example: `  spot-go status
  spot-go status --queue
  spot-go status --json | jq -r '.item.name // empty'
  spot-go status --queue --json | jq -r '.queue[].name'
  spot-go status --line

  # The status line of Claude Code, in ~/.claude/settings.json
  "statusLine": {"type": "command", "command": "spot-go status --line", "refreshInterval": 5}`,
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		SilenceUsage:      true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if statusLine || statuslineRefresh {
				return statusline(cmd)
			}
			return spotifyRun(cmd, func(ctx context.Context, client *spotify.Client) error {
				ctx, cancel := context.WithTimeout(ctx, requestTimeout)
				defer cancel()
				status, queue, err := readStatus(ctx, client, statusQueue)
				// Without what plays next, it still shows what plays, but
				// as JSON, which has all or nothing.
				if err != nil && (statusAsJSON || !errors.Is(err, errAskNext)) {
					return err
				}
				if statusAsJSON {
					return writeStatusJSON(cmd.OutOrStdout(), status, queue)
				}
				out := cmd.OutOrStdout()
				if werr := showStatus(ctx, out, status); werr != nil || err != nil || !statusQueue {
					return cmp.Or(werr, err)
				}
				columns, _ := terminalSize(out)
				return writeQueue(out, queue, columns)
			})
		},
	}
)

// colorWriter writes to w, in the environment env, the colors of the
// progress bar as the terminal shows them, and none when w isn't a
// terminal, or with NO_COLOR set to anything, as https://no-color.org asks:
// colorprofile only takes the values strconv.ParseBool reads as true.
func colorWriter(w io.Writer, env []string) *colorprofile.Writer {
	cw := colorprofile.NewWriter(w, env)
	for _, kv := range env {
		if value, ok := strings.CutPrefix(kv, "NO_COLOR="); ok && value != "" {
			cw.Profile = min(cw.Profile, colorprofile.ASCII)
		}
	}
	return cw
}

func init() {
	statusCmd.Flags().BoolVar(&statusAsJSON, "json", false, "print the status as JSON")
	statusCmd.Flags().BoolVar(&statusQueue, "queue", false, "also show the next 20 songs and episodes in the queue")
	statusCmd.Flags().BoolVar(&statusLine, statusLineFlag, false, "show it on one line, for status lines, such as the one of Claude Code")
	statusCmd.Flags().BoolVar(&statuslineRefresh, statuslineRefreshFlag, false, "ask Spotify what plays for the next runs of --line, and print nothing")
	_ = statusCmd.Flags().MarkHidden(statuslineRefreshFlag)
	statusCmd.MarkFlagsMutuallyExclusive(statusLineFlag, "json")
	statusCmd.MarkFlagsMutuallyExclusive(statusLineFlag, "queue")
	rootCmd.AddCommand(statusCmd)
}

// readStatus asks Spotify what plays, and, with queue, what plays next: at
// most queueLength items, and none, but not nil, when nothing does. Without
// queue, the queue is nil. When only the ask what plays next fails, it
// returns what plays, and an error that is errAskNext.
//
// It asks for both at once. Spotify may still answer one from before a song
// changed and the other from after, and the queue would then start with what
// plays now, or miss what plays next: when the queue doesn't play what the
// status does, it asks for both again, once, a moment later, and keeps the
// first answers when it can't. When they still don't agree, and the queue
// starts with what plays now, it leaves that out of the queue.
func readStatus(ctx context.Context, client *spotify.Client, queue bool) (spotify.Status, []spotify.StatusItem, error) {
	if !queue {
		status, err := client.Status(ctx)
		if err != nil {
			return status, nil, fmt.Errorf("fail to ask Spotify what plays: %w", err)
		}
		return status, nil, nil
	}

	status, next, err := readStatusAndQueue(ctx, client)
	if err != nil {
		return status, nil, err
	}
	if !agree(status, next) && wait(ctx, queueAgainAfter) == nil {
		if againStatus, againNext, err := readStatusAndQueue(ctx, client); err == nil {
			status, next = againStatus, againNext
		}
	}
	if !agree(status, next) && len(next.Items) > 0 && next.Items[0].URI == status.Item.URI {
		next.Items = next.Items[1:]
	}
	items := next.Items[:min(len(next.Items), queueLength)]
	if items == nil {
		items = []spotify.StatusItem{}
	}
	return status, items, nil
}

// readStatusAndQueue asks Spotify what plays, and what plays next, at once.
func readStatusAndQueue(ctx context.Context, client *spotify.Client) (spotify.Status, spotify.StatusQueue, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	type answer struct {
		queue spotify.StatusQueue
		err   error
	}
	answered := make(chan answer, 1)
	go func() {
		queue, err := client.StatusQueue(ctx)
		answered <- answer{queue, err}
	}()

	status, err := client.Status(ctx)
	if err != nil {
		cancel()
		<-answered
		return status, spotify.StatusQueue{}, fmt.Errorf("fail to ask Spotify what plays: %w", err)
	}
	a := <-answered
	if a.err != nil {
		return status, a.queue, fmt.Errorf("%w: %w", errAskNext, a.err)
	}
	return status, a.queue, nil
}

// agree reports whether status and queue agree on what plays now, or don't
// both say.
func agree(status spotify.Status, queue spotify.StatusQueue) bool {
	return status.Item == nil || status.Item.URI == "" || queue.Playing == "" || status.Item.URI == queue.Playing
}

// terminalSize is how many columns and rows the terminal w writes to has, or
// 0 of both when w doesn't write to a terminal.
var terminalSize = func(w io.Writer) (columns, rows int) {
	f, ok := w.(*os.File)
	if !ok || !term.IsTerminal(f.Fd()) {
		return 0, 0
	}
	columns, rows, err := term.GetSize(f.Fd())
	if err != nil {
		return 0, 0
	}
	return columns, rows
}

// writeStatus writes s for people to read, one line for each thing it
// shows: what plays, its artists and album, or its podcast, how far it
// played, and the device. The progress bar has colors, which w drops when
// the output can't show them, as a colorprofile.Writer does.
func writeStatus(w io.Writer, s spotify.Status) error {
	return writeLines(w, statusLines(s), 0, 0)
}

// statusLines are the lines writeStatus writes of s: the label of each one
// and its value, or only the label.
func statusLines(s spotify.Status) [][2]string {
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
		// Not through add, which would take the colors of the bar for
		// control characters.
		lines = append(lines, [2]string{"Progress", progressLine(s.Progress, item.Duration)})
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

	return lines
}

// writeLines writes lines, with their values in a column. On a terminal columns
// columns wide, it writes them indent columns to the right, without clearing
// what is there, and wraps the values that don't fit, in their column. With
// indent 0 and columns 0, it writes them whole, and doesn't move the cursor.
func writeLines(w io.Writer, lines [][2]string, indent, columns int) error {
	labels := 0
	for _, l := range lines {
		if l[1] != "" {
			labels = max(labels, len(l[0]))
		}
	}
	margin := ""
	if indent > 0 {
		margin = ansi.CursorForward(indent)
	}
	var b strings.Builder
	for _, l := range lines {
		label, value := l[0], l[1]
		if value == "" {
			b.WriteString(margin + label + "\n")
			continue
		}
		if columns > 0 {
			// ansi.Wrap can put a space and a hyphen past its limit.
			room := columns - indent - labels - 2
			value = ansi.Hardwrap(ansi.Wrap(value, room-len(" -"), ""), room, false)
		}
		for part := range strings.SplitSeq(value, "\n") {
			fmt.Fprintf(&b, "%s%-*s  %s\n", margin, labels, label, part)
			label = ""
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// writeQueue writes queue, what plays next, for people to read, after the
// status: under a heading, one line for each item, in columns: its number,
// from 1, its name, its artists, or its podcast, and how long it lasts. On a
// terminal width columns wide, it shortens the names and the artists that
// don't fit, with …; with width 0, it writes them whole.
func writeQueue(w io.Writer, queue []spotify.StatusItem, width int) error {
	if len(queue) == 0 {
		_, err := io.WriteString(w, "\n"+nothingNext+"\n")
		return err
	}

	rows := make([]queueRow, len(queue))
	var columns queueColumns
	for i, item := range queue {
		r := queueRow{number: strconv.Itoa(i + 1), name: printable(item.Name), by: printable(by(item))}
		if r.name == "" {
			r.name = "Unknown"
		}
		if item.Duration > 0 {
			r.duration = clock(item.Duration)
		}
		rows[i] = r
		columns = columns.widen(r)
	}
	columns = columns.fit(width)

	var b strings.Builder
	b.WriteString("\n" + queueHeading + "\n")
	for _, r := range rows {
		line := strings.Repeat(" ", columns.number-ansi.StringWidth(r.number)) + r.number +
			"  " + padded(ansi.Truncate(r.name, columns.name, "…"), columns.name)
		if columns.by > 0 {
			line += "  " + padded(ansi.Truncate(r.by, columns.by, "…"), columns.by)
		}
		if columns.duration > 0 {
			line += "  " + strings.Repeat(" ", columns.duration-ansi.StringWidth(r.duration)) + r.duration
		}
		b.WriteString(strings.TrimRight(line, " ") + "\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

type (
	// queueRow is an item of the queue as writeQueue writes it.
	queueRow struct {
		number, name, by, duration string
	}

	// queueColumns is how many columns each column of the queue takes.
	queueColumns struct {
		number, name, by, duration int
	}
)

// widen is c, with each column as wide as that of r when r is wider.
func (c queueColumns) widen(r queueRow) queueColumns {
	return queueColumns{
		number:   max(c.number, ansi.StringWidth(r.number)),
		name:     max(c.name, ansi.StringWidth(r.name)),
		by:       max(c.by, ansi.StringWidth(r.by)),
		duration: max(c.duration, ansi.StringWidth(r.duration)),
	}
}

// fit is c, the columns as wide as what they show, on a terminal width
// columns wide, or 0 for no terminal. Without room for all, the names take
// 3/5 of what the number and the duration leave, and the artists the rest,
// but for what one of them doesn't need, which the other takes. Each takes
// queueMinColumns at least, however narrow the terminal is.
func (c queueColumns) fit(width int) queueColumns {
	// The number, and the spaces between the columns.
	used := c.number + 2
	if c.by > 0 {
		used += 2
	}
	if c.duration > 0 {
		used += c.duration + 2
	}
	room := width - used
	if width <= 0 || c.name+c.by <= room {
		return c
	}

	fits := c
	nameShare := room * 3 / 5
	switch {
	case c.by <= room-nameShare:
		fits.name = room - c.by
	case c.name <= nameShare:
		fits.by = room - c.name
	default:
		fits.name, fits.by = nameShare, room-nameShare
	}
	fits.name = max(fits.name, min(c.name, queueMinColumns))
	fits.by = max(fits.by, min(c.by, queueMinColumns))
	return fits
}

// by is who item is by: the artists of a song, or the podcast of an episode.
func by(item spotify.StatusItem) string {
	if item.Kind == spotify.KindEpisode || len(item.Artists) == 0 {
		return item.Show
	}
	return strings.Join(item.Artists, ", ")
}

func writeStatusJSON(w io.Writer, s spotify.Status, queue []spotify.StatusItem) error {
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	return e.Encode(statusJSONOf(s, queue))
}

// statusJSONOf is s, with queue, what plays next, as `spot-go status --json`
// prints it.
func statusJSONOf(s spotify.Status, queue []spotify.StatusItem) statusJSON {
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
		item := itemJSON(*i)
		out.Item = &item
	}
	if queue != nil {
		out.Queue = make([]statusItemJSON, len(queue))
		for n, i := range queue {
			out.Queue[n] = itemJSON(i)
		}
	}
	return out
}

func itemJSON(i spotify.StatusItem) statusItemJSON {
	item := statusItemJSON{
		Type:       i.Kind,
		URI:        string(i.URI),
		Name:       i.Name,
		Artists:    i.Artists,
		Album:      i.Album,
		Show:       i.Show,
		DurationMs: i.Duration.Milliseconds(),
		ArtworkURL: i.Artwork,
	}
	if item.Artists == nil {
		item.Artists = []string{}
	}
	return item
}

// progressLine is how far something that lasts duration played, as a bar
// and the time, such as ███████░░░░░░░░░░░░░ (1:00 / 2:48). Without a duration,
// it is the time it played, with no bar.
func progressLine(played, duration time.Duration) string {
	played = max(played, 0)
	if duration <= 0 {
		return clock(played)
	}
	played = min(played, duration)
	return progressBar(played, duration, progressBarWidth) + " (" + clock(played) + " / " + clock(duration) + ")"
}

// progressBar is a bar width columns wide, filled for played out of duration
// in the green of the player, and the rest in the dark green of the player's
// bar. As the player's bars, it fills a column once it played all of it, so
// it is full only at the end. played is from 0 to duration.
func progressBar(played, duration time.Duration, width int) string {
	bar := progress.New(
		progress.WithWidth(width),
		progress.WithoutPercentage(),
		progress.WithFillCharacters(progress.DefaultFullCharFullBlock, progress.DefaultEmptyCharBlock),
		progress.WithColors(styles.LipglossColorForegroundGreenSpotify),
	)
	bar.EmptyColor = styles.LipglossColorDarkGreen
	// Whole columns, which Bubbles would round to the nearest one.
	columns := int64(width) * int64(played) / int64(duration)
	return bar.ViewAs(float64(columns) / float64(width))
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
