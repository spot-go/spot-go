package cmd

import (
	"context"
	"errors"
	"image"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/spot-go/spot-go/internal/media"
	"github.com/spot-go/spot-go/internal/spotify"
	"github.com/spot-go/spot-go/internal/ui/cover"
)

const (
	coverGap = "  "
	// minCoverColumns is how many columns wide the terminal has to be for the
	// cover, as for the player's: the lines beside it then have room for the
	// progress of an episode of hours.
	minCoverColumns = 70
)

var (
	// coverTimeout is how long the status waits for the cover.
	coverTimeout = 2 * time.Second
	fetchCover   = media.FetchArtwork
)

// innerTerminals are the variables of the programs that draw a terminal of
// their own in the terminal: what they run may still have the TERM,
// TERM_PROGRAM and LC_TERMINAL of the terminal, but they don't draw its images.
var innerTerminals = []string{"TMUX", "STY", "ZELLIJ", "NVIM", "VIM_TERMINAL", "INSIDE_EMACS", "TERMINAL_EMULATOR"}

// drawing is what draws an image, some rows tall, in the terminal of the
// environment env, which is Ghostty, Kitty or iTerm2, or nil in the others. The
// player asks the terminal what it is, but the answer can take a while, as over
// SSH, and a command that ended without it would leave it to the shell, as
// typed text. TERM says so too, but in Ghostty some set it to xterm-256color,
// which more hosts know. iTerm2 is an xterm by TERM, and says what it is in
// LC_TERMINAL too, which gets to other hosts over SSH, but also to the programs
// started from iTerm2: when they are terminals, most set TERM_PROGRAM.
func drawing(env []string) func(img image.Image, rows int) string {
	vars := make(map[string]string, len(env))
	for _, kv := range env {
		name, value, _ := strings.Cut(kv, "=")
		vars[name] = value
	}
	if slices.ContainsFunc(innerTerminals, func(name string) bool { return vars[name] != "" }) {
		return nil
	}
	term, program := vars["TERM"], vars["TERM_PROGRAM"]
	switch {
	case term == "xterm-ghostty", term == "xterm-kitty", term == "xterm-256color" && program == "ghostty":
		return cover.Draw
	case strings.HasPrefix(term, "xterm") && (program == "iTerm.app" || program == "" && vars["LC_TERMINAL"] == "iTerm2"):
		return cover.DrawITerm
	}
	return nil
}

// showStatus writes s to out for people to read, with the colors out shows,
// as writeStatus does, and with the cover of what plays on its left, as tall
// as its lines, when out is a terminal that draws images and has room for
// both: it then wraps the lines beside the cover. When it can't get the
// cover, it writes the status without it, but nothing once ctx is canceled, as
// when the command is interrupted.
func showStatus(ctx context.Context, out io.Writer, s spotify.Status) error {
	env := os.Environ()
	w := colorWriter(out, env)
	lines := statusLines(s)
	columns, rows := terminalSize(out)
	draw := drawing(env)
	if s.Item == nil || s.Item.Artwork == "" || draw == nil || columns < minCoverColumns || rows <= len(lines) {
		return writeStatus(w, s)
	}
	img, err := loadCover(ctx, s.Item.Artwork, len(lines))
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return ctx.Err()
	case err != nil:
		return writeStatus(w, s)
	}

	// The new lines first make room for the cover, at the bottom of the
	// terminal too. The lines then go beside it.
	room := strings.Repeat("\n", len(lines)) + ansi.CursorUp(len(lines))
	if _, err := io.WriteString(out, room+draw(img, len(lines))); err != nil {
		return err
	}
	return writeLines(w, lines, cover.Columns(len(lines))+len(coverGap), columns)
}

// loadCover is the cover at url, for rows rows of the terminal.
func loadCover(ctx context.Context, url string, rows int) (image.Image, error) {
	ctx, cancel := context.WithTimeout(ctx, coverTimeout)
	defer cancel()
	data, err := fetchCover(ctx, url)
	if err != nil {
		return nil, err
	}
	return cover.Decode(data, rows)
}
