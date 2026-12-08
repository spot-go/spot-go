package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/spf13/cobra"
	"github.com/spot-go/spot-go/internal/config"
	"github.com/spot-go/spot-go/internal/path"
	"github.com/spot-go/spot-go/internal/spotify"
	"github.com/spot-go/spot-go/internal/ui/styles"
)

// statuslineAnswer is what Spotify answered statusline last, which the next
// runs show until it is statuslineFresh old.
type statuslineAnswer struct {
	// At is when Spotify answered.
	At time.Time `json:"at"`
	// Status is what plays, as `spot-go status --json` prints it, or nil
	// when Error says why statusline couldn't ask Spotify.
	Status *statusJSON `json:"status,omitempty"`
	Error  string      `json:"error,omitempty"`
}

const (
	// statuslineFresh is how long statusline shows what Spotify answered
	// before it asks again, in the background, as the player asks every 5
	// seconds too.
	statuslineFresh = 5 * time.Second
	// statuslineShown is how old an answer statusline still shows while it
	// asks again in the background. An older one, as after a night, could
	// show what no longer plays, so statusline asks Spotify then, and waits
	// for its answer.
	statuslineShown = time.Minute

	// statuslineBarWidth is how many columns the bar of statusline takes.
	statuslineBarWidth = 10
	// statuslineMargin is how many columns narrower than COLUMNS statusline
	// keeps its line, as Claude Code asks of a status line.
	statuslineMargin = 4
	// statuslineMinColumns is how many columns the name and the artists
	// take at least, however narrow the status line is.
	statuslineMinColumns = 8

	// statuslineRefreshFlag makes statusline ask Spotify what plays and keep
	// the answer for the next runs, and print nothing: the run that found
	// its answer old starts statusline again with it, in the background.
	statuslineRefreshFlag = "refresh"
)

var (
	statuslineRefresh bool

	// statuslineFolder has the answer statusline keeps, and the lock of the
	// run that asks Spotify in the background. The tests change it, and
	// statuslineNow, which is time.Now.
	statuslineFolder = config.CachePath
	statuslineNow    = time.Now

	// startStatuslineRefresh starts spot-go statusline --refresh, in the
	// background, which the tests fake.
	startStatuslineRefresh = func() error {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		c := exec.Command(exe, "statusline", "--"+statuslineRefreshFlag)
		// In a session of its own, so it goes on when Claude Code ends the
		// run that started it, as it does once the status line changes
		// meanwhile. Its standard streams are /dev/null, so Claude Code
		// doesn't wait for it either.
		c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := c.Start(); err != nil {
			return err
		}
		return c.Process.Release()
	}

	statuslineTitle = lipgloss.NewStyle().Bold(true).Foreground(styles.LipglossColorLightGrey)
	statuslineBy    = lipgloss.NewStyle().Foreground(styles.LipglossColorLightGrey)

	statuslineCmd = &cobra.Command{
		Use:   "statusline",
		Short: "Show what Spotify is playing on one line, for the Claude Code status line",
		Long: `Show what Spotify is playing, on any device, on one line, for the status line
of Claude Code: the song and its artists, or the episode and its podcast, and
how far it played, as a bar and as time, such as

  🎧 ▶ Paranoid — Black Sabbath ███░░░░░░░ 1:00 / 2:48 🎧

▶ is a song or an episode that plays, and ⏸ one that is paused. It prints
nothing when nothing is playing. With COLUMNS set, as Claude Code sets it, it
keeps the line 4 columns narrower, as Claude Code asks, and shortens the name
and the artists that don't fit, with …. It has colors, though its output
isn't a terminal, but with NO_COLOR set.

The status line runs it often, so it answers at once: it keeps what Spotify
answered, and counts how far it played since. Once the answer is 5 seconds
old, or the song ended, it shows it, and asks Spotify again in the
background, for the next run. When it has no answer, or one over a minute
old, it asks Spotify, and waits for the answer.

It uses the Spotify login of spot-go, so log in with spot-go first. It runs
while spot-go runs too.`,
		Example: `  spot-go statusline

  # In ~/.claude/settings.json
  "statusLine": {"type": "command", "command": "spot-go statusline", "refreshInterval": 1}`,
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		SilenceUsage:      true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if statuslineRefresh {
				return refreshStatusline(cmd)
			}
			answer, ok := readStatuslineAnswer()
			switch age := statuslineNow().Sub(answer.At); {
			case !ok || age < 0 || age >= statuslineShown:
				var err error
				if answer, err = askStatusline(cmd); err != nil {
					return err
				}
			case answer.stale(statuslineNow()):
				_ = startStatuslineRefresh()
			}
			if answer.Error != "" {
				return errors.New(answer.Error)
			}
			w := statuslineWriter(cmd.OutOrStdout(), os.Environ())
			return writeStatusline(w, *answer.Status, answer.played(statuslineNow()), statuslineWidth(os.Environ()))
		},
	}
)

func init() {
	statuslineCmd.Flags().BoolVar(&statuslineRefresh, statuslineRefreshFlag, false, "ask Spotify what plays for the next runs, and print nothing")
	_ = statuslineCmd.Flags().MarkHidden(statuslineRefreshFlag)
	rootCmd.AddCommand(statuslineCmd)
}

func statuslineFile() string { return filepath.Join(statuslineFolder, "statusline.json") }
func statuslineLock() string { return filepath.Join(statuslineFolder, "statusline.lock") }

// askStatusline asks Spotify what plays, and keeps the answer for the next
// runs: what plays, or why it couldn't ask, but that spot-go isn't logged in,
// which the next runs find out at once, and a signal that interrupted it. The
// error is why it couldn't ask.
func askStatusline(cmd *cobra.Command) (statuslineAnswer, error) {
	var status spotify.Status
	err := spotifyRun(cmd, func(ctx context.Context, client *spotify.Client) error {
		ctx, cancel := context.WithTimeout(ctx, requestTimeout)
		defer cancel()
		var err error
		status, _, err = readStatus(ctx, client, false)
		return err
	})
	answer := statuslineAnswer{At: statuslineNow()}
	if err != nil {
		answer.Error = err.Error()
	} else {
		s := statusJSONOf(status, nil)
		answer.Status = &s
	}
	if !errors.Is(err, errLoggedOut) && !errors.Is(err, errInterrupted) {
		_ = saveStatuslineAnswer(answer)
	}
	return answer, err
}

// refreshStatusline asks Spotify what plays for the next runs of statusline,
// in the background, unless another run asks already, or asked since the run
// that started it found the answer old.
func refreshStatusline(cmd *cobra.Command) error {
	unlock, err := path.Lock(cmd.Context(), statuslineLock(), 0)
	if errors.Is(err, path.ErrLocked) {
		return nil
	}
	if err != nil {
		return err
	}
	defer unlock()
	if answer, ok := readStatuslineAnswer(); ok && !answer.stale(statuslineNow()) {
		return nil
	}
	_, err = askStatusline(cmd)
	return err
}

// readStatuslineAnswer reads the answer statusline kept, and reports whether
// there is one.
func readStatuslineAnswer() (statuslineAnswer, bool) {
	var a statuslineAnswer
	b, err := os.ReadFile(statuslineFile())
	if err != nil || json.Unmarshal(b, &a) != nil {
		return statuslineAnswer{}, false
	}
	return a, a.Status != nil || a.Error != ""
}

// saveStatuslineAnswer keeps a for the next runs of statusline, in a file
// only the user can open, as it tells what they listen to.
func saveStatuslineAnswer(a statuslineAnswer) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(statuslineFolder, 0700); err != nil {
		return err
	}
	return path.WriteFile(statuslineFile(), b)
}

// stale reports whether a is too old at now for statusline to show it
// without asking Spotify again: statuslineFresh old, or the song or episode
// that plays ended since.
func (a statuslineAnswer) stale(now time.Time) bool {
	if age := now.Sub(a.At); age < 0 || age >= statuslineFresh {
		return true
	}
	s := a.Status
	return s != nil && s.Playing && s.Item != nil && s.Item.DurationMs > 0 &&
		a.played(now) >= time.Duration(s.Item.DurationMs)*time.Millisecond
}

// played is how far what plays in a played at now: as far as Spotify
// answered, and, while it plays, the time since.
func (a statuslineAnswer) played(now time.Time) time.Duration {
	played := time.Duration(a.Status.ProgressMs) * time.Millisecond
	if a.Status.Playing {
		played += max(now.Sub(a.At), 0)
	}
	return played
}

// statuslineWriter writes to w, in the environment env, the colors as a
// terminal there would show them, though w isn't one, as the status line
// of Claude Code shows them, and none with NO_COLOR set, as colorWriter.
func statuslineWriter(w io.Writer, env []string) *colorprofile.Writer {
	return colorWriter(w, append(env[:len(env):len(env)], "TTY_FORCE=1"))
}

// statuslineWidth is how many columns statusline takes at most, in the
// environment env: statuslineMargin fewer than COLUMNS, or 0, for no limit,
// without COLUMNS.
func statuslineWidth(env []string) int {
	columns := 0
	for _, kv := range env {
		if value, ok := strings.CutPrefix(kv, "COLUMNS="); ok {
			columns, _ = strconv.Atoi(value)
		}
	}
	if columns <= 0 {
		return 0
	}
	return max(columns-statuslineMargin, 1)
}

// writeStatusline writes s on one line, with what plays played that far,
// such as 🎧 ▶ Paranoid — Black Sabbath ███░░░░░░░ 1:00 / 2:48 🎧, or nothing
// when nothing plays. With width, it shortens the name and the artists that
// don't fit width columns, with …; with width 0, it writes them whole.
func writeStatusline(w io.Writer, s statusJSON, played time.Duration, width int) error {
	marker := "⏸ "
	if s.Playing {
		marker = "▶ "
	}
	var text, progress string
	switch item := s.Item; {
	case item != nil:
		name := printable(item.Name)
		if name == "" {
			name = "Unknown"
		}
		text = statuslineTitle.Render(name)
		if by := printable(itemBy(*item)); by != "" {
			text += statuslineBy.Render(" — " + by)
		}
		progress = " " + statuslineProgress(played, time.Duration(item.DurationMs)*time.Millisecond)
	case s.CurrentlyPlayingType == "ad":
		text = statuslineTitle.Render("An ad")
	case !s.Playing:
		return nil
	default:
		// Spotify plays something it doesn't name.
		text = statuslineTitle.Render("Unknown")
	}

	head := "🎧 " + statuslineTitle.Render(marker)
	tail := progress + " 🎧"
	if width > 0 {
		room := max(width-ansi.StringWidth(head)-ansi.StringWidth(tail), statuslineMinColumns)
		text = ansi.Truncate(text, room, "…")
	}
	_, err := io.WriteString(w, head+text+tail+"\n")
	return err
}

// statuslineProgress is how far something that lasts duration played, as a
// bar and the time, such as ██████░░░░ 1:40 / 2:48. Without a duration, it is
// the time it played, with no bar.
func statuslineProgress(played, duration time.Duration) string {
	played = max(played, 0)
	if duration <= 0 {
		return clock(played)
	}
	played = min(played, duration)
	return progressBar(played, duration, statuslineBarWidth) + " " + clock(played) + " / " + clock(duration)
}

// itemBy is who item is by, as `spot-go status --json` prints it: the
// artists of a song, or the podcast of an episode.
func itemBy(item statusItemJSON) string {
	if item.Type == spotify.KindEpisode || len(item.Artists) == 0 {
		return item.Show
	}
	return strings.Join(item.Artists, ", ")
}
