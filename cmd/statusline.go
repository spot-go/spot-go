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

	// statusLineFlag makes status show what plays on one line, for status
	// lines: see statusline.
	statusLineFlag = "line"
	// statuslineRefreshFlag makes status ask Spotify what plays and keep the
	// answer for the next runs of status --line, and print nothing: the run
	// that found its answer old starts status again with it, in the
	// background.
	statuslineRefreshFlag = "refresh"
)

var (
	statusLine        bool
	statuslineRefresh bool

	// statuslineFolder has the answer statusline keeps, and the lock of the
	// run that asks Spotify in the background. The tests change it, and
	// statuslineNow, which is time.Now, and statuslineWait, how long
	// statusline waits for an answer.
	statuslineFolder = config.CachePath
	statuslineNow    = time.Now
	statuslineWait   = requestTimeout

	// savedLogin reports whether spot-go saved a login, which the tests
	// fake: not before you first log in with spot-go, though opening spot-go
	// saves its settings already.
	savedLogin = func() (bool, error) {
		err := config.Read()
		if errors.Is(err, config.ErrNoSettings) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		auth := config.AppSettings.Auth
		return auth != nil && auth.Token != nil, nil
	}

	// startStatuslineRefresh starts spot-go status --line --refresh, in the
	// background, as startApart does, which the tests fake.
	startStatuslineRefresh = func() (func() error, error) {
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		return startApart(exe, "status", "--"+statusLineFlag, "--"+statuslineRefreshFlag)
	}

	statuslineTitle = lipgloss.NewStyle().Bold(true).Foreground(styles.LipglossColorLightGrey)
	statuslineBy    = lipgloss.NewStyle().Foreground(styles.LipglossColorLightGrey)
)

func statuslineFile() string { return filepath.Join(statuslineFolder, "statusline.json") }
func statuslineLock() string { return filepath.Join(statuslineFolder, "statusline.lock") }

// statusline runs status --line: it shows what plays on one line, or, when
// it can't tell, says why on standard error, but doesn't fail, which would
// blank the whole status line of a script that runs it. With --refresh, it
// asks Spotify for the next runs instead, in the background.
func statusline(cmd *cobra.Command) error {
	if statuslineRefresh {
		return refreshStatusline(cmd)
	}
	if err := showStatusline(cmd); err != nil {
		fmt.Fprintln(cmd.ErrOrStderr(), "Error:", err)
	}
	return nil
}

// showStatusline shows what plays on one line, or returns why it can't
// tell.
func showStatusline(cmd *cobra.Command) error {
	answer, ok := readStatuslineAnswer()
	switch {
	case !ok || !answer.shown(statuslineNow()):
		var err error
		if answer, err = waitStatusline(cmd, answer.At); err != nil {
			return err
		}
	case answer.stale(statuslineNow()):
		_, _ = startStatuslineRefresh()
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
// start that run, or that run ended, and no run asks Spotify anymore, but
// none kept an answer, it asks Spotify itself. When spot-go never logged in,
// it keeps nothing, and fails with errLoggedOut.
func waitStatusline(cmd *cobra.Command, kept time.Time) (statuslineAnswer, error) {
	if saved, err := savedLogin(); err != nil {
		return statuslineAnswer{}, err
	} else if !saved {
		return statuslineAnswer{}, errLoggedOut
	}
	deadline := time.Now().Add(statuslineWait)
	wait, err := startStatuslineRefresh()
	if err != nil {
		return askStatuslineHere(cmd, deadline)
	}
	ended := make(chan struct{})
	go func() {
		_ = wait()
		close(ended)
	}()
	tick := time.NewTicker(statuslineWaitEvery)
	defer tick.Stop()
	refreshed := false
	for {
		if answer, ok := newStatuslineAnswer(kept); ok {
			return answer, nil
		}
		if refreshed {
			unlock, err := path.Lock(cmd.Context(), statuslineLock(), 0)
			if !errors.Is(err, path.ErrLocked) {
				if err == nil {
					defer unlock()
				}
				if answer, ok := newStatuslineAnswer(kept); ok {
					return answer, nil
				}
				return askStatuslineHere(cmd, deadline)
			}
		}
		if !time.Now().Before(deadline) {
			return statuslineAnswer{}, errNoStatuslineAnswer()
		}
		select {
		case <-ended:
			ended, refreshed = nil, true
		case <-tick.C:
		}
	}
}

// newStatuslineAnswer reads the answer statusline kept, and reports whether
// it is one that statusline shows, other than the one kept at kept.
func newStatuslineAnswer(kept time.Time) (statuslineAnswer, bool) {
	answer, ok := readStatuslineAnswer()
	return answer, ok && !answer.At.Equal(kept) && answer.shown(statuslineNow())
}

func errNoStatuslineAnswer() error {
	return fmt.Errorf("fail to ask Spotify what plays: no answer within %v", statuslineWait)
}

// startApart starts the program name with args, and leaves it running, in a
// session of its own, so it goes on when Claude Code ends the run that
// started it, even with all of its process group. Its standard streams are
// /dev/null, so Claude Code doesn't wait for it either. It returns wait,
// which waits for the program to end, and fails when the program failed.
func startApart(name string, args ...string) (wait func() error, err error) {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := c.Start(); err != nil {
		return nil, err
	}
	return c.Wait, nil
}

// askStatuslineHere asks Spotify what plays, as askStatusline does, for a
// run of statusline that can't have it asked in the background, until
// deadline. When it can't keep what plays, it says why on standard error,
// but still shows it.
func askStatuslineHere(cmd *cobra.Command, deadline time.Time) (statuslineAnswer, error) {
	timeout := time.Until(deadline)
	if timeout <= 0 {
		return statuslineAnswer{}, errNoStatuslineAnswer()
	}
	answer, err := askStatusline(cmd, timeout)
	if err != nil && answer.Error == "" {
		fmt.Fprintln(cmd.ErrOrStderr(), "Error:", err)
	}
	return answer, nil
}

// askStatusline asks Spotify what plays, for up to timeout, and keeps the
// answer for the next runs: what plays, or why it couldn't ask, but a signal
// that interrupted it. The error is why it didn't keep the answer.
func askStatusline(cmd *cobra.Command, timeout time.Duration) (statuslineAnswer, error) {
	var status spotify.Status
	err := spotifyRun(cmd, func(ctx context.Context, client *spotify.Client) error {
		ctx, cancel := context.WithTimeout(ctx, timeout)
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
	if errors.Is(err, errInterrupted) {
		return answer, err
	}
	if err := saveStatuslineAnswer(answer); err != nil {
		return answer, fmt.Errorf("fail to keep what Spotify answered: %w", err)
	}
	return answer, nil
}

// refreshStatusline asks Spotify what plays for the next runs of statusline,
// in the background, unless another run asks already, which holds the lock,
// or asked since the run that started it found the answer old. When it
// can't lock, it asks all the same, as the lock only keeps the runs from
// asking Spotify at once. It fails when it asked, but didn't keep the
// answer.
func refreshStatusline(cmd *cobra.Command) error {
	if err := os.MkdirAll(statuslineFolder, 0700); err != nil {
		return err
	}
	unlock, err := path.Lock(cmd.Context(), statuslineLock(), 0)
	if errors.Is(err, path.ErrLocked) {
		return nil
	}
	if err == nil {
		defer unlock()
	}
	if answer, ok := readStatuslineAnswer(); ok && !answer.stale(statuslineNow()) {
		return nil
	}
	_, err = askStatusline(cmd, requestTimeout)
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
