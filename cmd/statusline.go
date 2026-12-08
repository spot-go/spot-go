package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	// show what no longer plays, so statusline waits for the answer then.
	statuslineShown = time.Minute
	// statuslineWaitEvery is how often statusline looks for the answer it
	// waits for.
	statuslineWaitEvery = 20 * time.Millisecond

	// statuslineBarWidth is how many columns the bar of statusline takes.
	statuslineBarWidth = 10
	// statuslineMargin is how many columns narrower than COLUMNS statusline
	// keeps its line, as Claude Code asks of a status line.
	statuslineMargin = 4
	// statuslineMinColumns is how many columns the name and the artists
	// take at least, but on a status line too narrow for them without the
	// bar and the time.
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
	// statuslineNow, which is time.Now, statuslineWait, how long statusline
	// waits for an answer, and readSettings, which is config.Read.
	statuslineFolder = config.CachePath
	statuslineNow    = time.Now
	statuslineWait   = requestTimeout
	readSettings     = config.Read

	// startStatuslineRefresh starts spot-go statusline --refresh, in the
	// background, which the tests fake.
	startStatuslineRefresh = func() error {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		return startApart(exe, "statusline", "--"+statuslineRefreshFlag)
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
and the artists that don't fit, with …. On a status line too narrow for 8
columns of them, it leaves out the last 🎧, then the bar, then the time. It
has colors, though its output isn't a terminal, but with NO_COLOR set.

The status line runs it often, so it answers at once: it keeps what Spotify
answered, and counts how far it played since. Once the answer is 5 seconds
old, or the song ended, it shows it, and asks Spotify again in the
background, for the next run. When it has no answer, or one over a minute
old, it waits for the answer, up to 15 seconds, which it asks in the
background too, so the next run finds it when Claude Code ends this one.

When it can't tell what plays, as when spot-go isn't logged in, or Spotify
doesn't answer, it prints nothing, says why on standard error, and still
exits with status 0, so a status line script that runs it shows its other
lines. It uses the Spotify login of spot-go, so log in with spot-go first.
It runs while spot-go runs too.`,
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
			if err := showStatusline(cmd); err != nil {
				// Not as the error of the command, which would blank the
				// whole status line of a script that runs statusline.
				fmt.Fprintln(cmd.ErrOrStderr(), "Error:", err)
			}
			return nil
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

// showStatusline shows what plays, as statusline does, or returns why it
// can't tell.
func showStatusline(cmd *cobra.Command) error {
	answer, ok := readStatuslineAnswer()
	switch {
	case !ok || !answer.shown(statuslineNow()):
		var err error
		if answer, err = waitStatusline(cmd, answer.At); err != nil {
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
}

// waitStatusline asks Spotify what plays in the background, as statusline
// does for a stale answer, and waits up to statuslineWait for an answer that
// statusline shows, other than the one kept at kept. The run in the
// background keeps the answer for the next runs when Claude Code ends this
// one before Spotify answers, as it does once the status line changes
// meanwhile, and only one of the runs that wait asks Spotify. When it can't
// start that run, it asks Spotify itself. When spot-go never logged in, it
// keeps nothing, and fails with errLoggedOut.
func waitStatusline(cmd *cobra.Command, kept time.Time) (statuslineAnswer, error) {
	if err := readSettings(); errors.Is(err, config.ErrNoSettings) {
		return statuslineAnswer{}, errLoggedOut
	} else if err != nil {
		return statuslineAnswer{}, err
	}
	if err := startStatuslineRefresh(); err != nil {
		return askStatusline(cmd)
	}
	deadline := time.Now().Add(statuslineWait)
	for {
		if answer, ok := readStatuslineAnswer(); ok && !answer.At.Equal(kept) && answer.shown(statuslineNow()) {
			return answer, nil
		}
		if !time.Now().Before(deadline) {
			return statuslineAnswer{}, fmt.Errorf("fail to ask Spotify what plays: no answer within %v", statuslineWait)
		}
		time.Sleep(statuslineWaitEvery)
	}
}

// startApart starts the program name with args, and leaves it running, in a
// session of its own, so it goes on when Claude Code ends the run that
// started it, even with all of its process group. Its standard streams are
// /dev/null, so Claude Code doesn't wait for it either.
func startApart(name string, args ...string) error {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
}

// askStatusline asks Spotify what plays, and keeps the answer for the next
// runs: what plays, or why it couldn't ask, but a signal that interrupted
// it. The error is why it couldn't ask.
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
	if !errors.Is(err, errInterrupted) {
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
	if err != nil || json.Unmarshal(b, &a) != nil || a.Status == nil && a.Error == "" {
		return statuslineAnswer{}, false
	}
	return a, true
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

// shown reports whether statusline shows a at now, though it may be stale:
// unless it is statuslineShown old, or from the future, as after the clock
// moved back.
func (a statuslineAnswer) shown(now time.Time) bool {
	age := now.Sub(a.At)
	return age >= 0 && age < statuslineShown
}

// stale reports whether a is too old at now for statusline to show it
// without asking Spotify again: statuslineFresh old, or the song or episode
// that plays ended since. One that played to its end as Spotify answered,
// as a device that went away while it played still does, is stale only
// once it is statuslineFresh old.
func (a statuslineAnswer) stale(now time.Time) bool {
	if age := now.Sub(a.At); age < 0 || age >= statuslineFresh {
		return true
	}
	s := a.Status
	if s == nil || !s.Playing || s.Item == nil || s.Item.DurationMs <= 0 {
		return false
	}
	return s.ProgressMs < s.Item.DurationMs && a.played(now) >= time.Duration(s.Item.DurationMs)*time.Millisecond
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
// when nothing plays. With width, it keeps the line within width columns: it
// shortens the name and the artists that don't fit, with …, and, when that
// leaves them fewer than statuslineMinColumns, it first leaves out the last
// 🎧, then the bar, then the time. With width 0, it writes all of it.
func writeStatusline(w io.Writer, s statusJSON, played time.Duration, width int) error {
	marker := "⏸ "
	if s.Playing {
		marker = "▶ "
	}
	var text string
	// tails is what follows the name, from all of it to nothing.
	tails := []string{" 🎧", ""}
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
		tails = statuslineTails(played, time.Duration(item.DurationMs)*time.Millisecond)
	case s.CurrentlyPlayingType == "ad":
		text = statuslineTitle.Render("An ad")
	case !s.Playing:
		return nil
	default:
		// Spotify plays something it doesn't name.
		text = statuslineTitle.Render("Unknown")
	}

	head := "🎧 " + statuslineTitle.Render(marker)
	tail := tails[0]
	if width > 0 {
		least := min(ansi.StringWidth(text), statuslineMinColumns)
		for _, tail = range tails {
			if width-ansi.StringWidth(head)-ansi.StringWidth(tail) >= least {
				break
			}
		}
		room := width - ansi.StringWidth(head) - ansi.StringWidth(tail)
		text = ansi.Truncate(text, max(room, 1), "…")
	}
	line := head + text + tail
	if width > 0 {
		line = ansi.Truncate(line, width, "")
	}
	_, err := io.WriteString(w, line+"\n")
	return err
}

// statuslineTails is what follows the name of something that lasts duration
// and played that far, on the status line, from all of it, the bar, the time
// and 🎧, such as ██████░░░░ 1:40 / 2:48 🎧, to nothing. Without a duration,
// it has the time it played, with no bar.
func statuslineTails(played, duration time.Duration) []string {
	played = max(played, 0)
	if duration <= 0 {
		at := " " + clock(played)
		return []string{at + " 🎧", at, ""}
	}
	played = min(played, duration)
	at := " " + clock(played) + " / " + clock(duration)
	bar := " " + progressBar(played, duration, statuslineBarWidth)
	return []string{bar + at + " 🎧", bar + at, at, ""}
}

// itemBy is who item is by, as `spot-go status --json` prints it: the
// artists of a song, or the podcast of an episode.
func itemBy(item statusItemJSON) string {
	if item.Type == spotify.KindEpisode || len(item.Artists) == 0 {
		return item.Show
	}
	return strings.Join(item.Artists, ", ")
}
