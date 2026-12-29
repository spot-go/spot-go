package player

import (
	"context"
	"fmt"
	"image"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi/kitty"
	"github.com/spot-go/spot-go/internal/ui/cover"
	"github.com/spot-go/spot-go/internal/ui/styles"
)

type (
	// coverArt is the cover of what plays, which the player shows in the
	// terminals that draw images over text with the Kitty graphics protocol.
	// spot-go sends a cover to the terminal once, with an id, and the player
	// then writes placeholders, characters the terminal draws the cover over.
	// They are text like the rest of the window, so the cover needs no care
	// when the window changes.
	coverArt struct {
		// terminal is how the terminal draws covers, once it said what it
		// is.
		terminal coverTerminal
		// colors is true when the player has at least 256 colors.
		colors bool
		// url is the cover of what plays, or "" when it has none.
		url string
		// shown is the id of the cover that shows, or 0 for none. Until the
		// cover at url loads, the one before it still shows.
		shown int
		// sent are the covers the terminal has, the one shown last at the
		// end, so a song played again shows its cover at once.
		sent []sentCover
		// fetch gets the image at a URL.
		fetch func(ctx context.Context, url string) ([]byte, error)
	}

	// coverTerminal is how a terminal knows which image to draw over a
	// placeholder.
	coverTerminal int

	sentCover struct {
		url string
		id  int
	}

	coverLoaded struct {
		url   string
		image image.Image
		err   error
	}

	// coverSent is after the terminal got the cover at url.
	coverSent struct {
		url string
	}

	coverRetry struct {
		url string
	}
)

const (
	// noCovers is a terminal that doesn't draw covers.
	noCovers coverTerminal = iota
	// coversByCharacter is Ghostty and Kitty, which take the most significant
	// byte of the id of the image from a character of the placeholder.
	coversByCharacter
	// coversByColor is iTerm2, which needs a color in the placeholder too: the
	// rest of the id.
	coversByColor
)

const (
	// coverRows is how many rows tall the cover is.
	coverRows = 4
	coverGap  = "  "
	// keptCovers is how many covers the terminal keeps.
	keptCovers = 8
	// coverRetryAfter is how long after failing, as while offline, a cover
	// is fetched again.
	coverRetryAfter = time.Minute
	noCover         = "♪"
)

// coverColumns is how many columns wide the cover is.
var coverColumns = cover.Columns(coverRows)

// noCoverStyle is the square in place of the cover while spot-go has none.
var noCoverStyle = lipgloss.NewStyle().
	Foreground(styles.LipglossColorForegroundGreenSpotify).
	Background(styles.LipglossColorDarkGreen).
	Width(coverColumns).
	Height(coverRows).
	Align(lipgloss.Center, lipgloss.Center)

// coverTerminalOf is how the terminal that calls itself name, such as
// "ghostty 1.3.1", "kitty(0.46.2)" or "iTerm2 3.7.11", draws images over
// placeholders. Kitty does since 0.28, and iTerm2 since 3.6.7: the ones before
// look for the image by another number. Most other terminals with Kitty's
// graphics protocol don't. A multiplexer such as tmux answers with its own
// name, so it gets no covers.
func coverTerminalOf(name string) coverTerminal {
	version := func(format string, since ...int) bool {
		v := make([]int, len(since))
		// A version may have fewer numbers than since, and the rest are 0.
		n, _ := fmt.Sscanf(name, format, &v[0], &v[1], &v[2])
		return n >= 2 && slices.Compare(v, since) >= 0
	}
	switch {
	case strings.HasPrefix(name, "ghostty"), version("kitty(%d.%d.%d", 0, 28, 0):
		return coversByCharacter
	case version("iTerm2 %d.%d.%d", 3, 6, 7):
		return coversByColor
	}
	return noCovers
}

// supported reports whether the player shows covers.
func (c coverArt) supported() bool {
	return c.terminal == coversByCharacter || c.terminal == coversByColor && c.colors
}

// terminalKnown shows covers in a terminal that draws them.
func (m Model) terminalKnown(msg tea.TerminalVersionMsg) (Model, tea.Cmd) {
	c := m.cover
	c.terminal = coverTerminalOf(msg.Name)
	return m.coverSupport(c)
}

// colorsKnown shows covers in a terminal that draws them by color, unless the
// player has too few colors, as with NO_COLOR set.
func (m Model) colorsKnown(msg tea.ColorProfileMsg) (Model, tea.Cmd) {
	c := m.cover
	c.colors = msg.Profile >= colorprofile.ANSI256
	return m.coverSupport(c)
}

// coverSupport takes c, which knows more about the terminal. When the player
// then shows covers, it takes more lines, from the tabs.
func (m Model) coverSupport(c coverArt) (Model, tea.Cmd) {
	before := m.cover.supported()
	m.cover = c
	if m.cover.supported() == before {
		return m, nil
	}
	return m, m.broadcast(m.contentDimension())
}

// followCover keeps the cover on what plays: it loads the one of a new song
// or episode, unless the terminal has it already, as for a song of the same
// album. Until Spotify reports the cover of a play started from a tab, for
// followGrace at most, the one before it still shows.
func (m Model) followCover(cmd tea.Cmd) (Model, tea.Cmd) {
	url := m.nowPlaying.info.Artwork
	if !m.cover.supported() || url == m.cover.url ||
		url == "" && m.nowPlaying.coverPending && time.Since(m.nowPlaying.commandAt) < followGrace {
		return m, cmd
	}
	m.cover.url = url
	if url == "" {
		m.cover.shown = 0
		return m, cmd
	}
	i := m.cover.find(url)
	if i < 0 {
		return m, tea.Batch(cmd, m.loadCover(url))
	}
	sent := m.cover.sent[i]
	m.cover.shown = sent.id
	m.cover.sent = append(slices.Delete(slices.Clone(m.cover.sent), i, i+1), sent)
	return m, cmd
}

func (m Model) loadCover(url string) tea.Cmd {
	ctx, fetch := m.ctx, m.cover.fetch
	return func() tea.Msg {
		data, err := fetch(ctx, url)
		if err != nil {
			return coverLoaded{url: url, err: err}
		}
		img, err := cover.Decode(data, coverRows)
		return coverLoaded{url: url, image: img, err: err}
	}
}

// coverLoaded sends the cover to the terminal, if it is still the one of what
// plays, and then shows it: Kitty may not draw a cover that gets there after
// its placeholders. A cover that failed to load is tried again later.
func (m Model) coverLoaded(msg coverLoaded) (Model, tea.Cmd) {
	switch {
	case msg.url != m.cover.url || m.cover.find(msg.url) >= 0:
		return m, nil
	case msg.err != nil:
		m.cover.shown = 0
		return m, m.after(coverRetryAfter, coverRetry{url: msg.url})
	}

	sent := slices.Clone(m.cover.sent)
	id := m.cover.terminal.id(len(sent))
	if len(sent) == keptCovers {
		// Send deletes the image that has the same id.
		id = sent[0].id
		sent = sent[1:]
	}
	m.cover.sent = append(sent, sentCover{url: msg.url, id: id})
	return m, tea.Sequence(
		func() tea.Msg { return tea.RawMsg{Msg: cover.Send(id, msg.image, coverRows)} },
		func() tea.Msg { return coverSent{url: msg.url} },
	)
}

func (m Model) coverSent(msg coverSent) Model {
	if i := m.cover.find(msg.url); i >= 0 && msg.url == m.cover.url {
		m.cover.shown = m.cover.sent[i].id
	}
	return m
}

func (m Model) coverRetry(msg coverRetry) (Model, tea.Cmd) {
	if msg.url != m.cover.url || m.cover.find(msg.url) >= 0 {
		return m, nil
	}
	return m, m.loadCover(msg.url)
}

// find is where in c.sent the cover at url is, or -1.
func (c coverArt) find(url string) int {
	return slices.IndexFunc(c.sent, func(s sentCover) bool { return s.url == url })
}

// id is the id of the nth cover sent to t, from 0. Only the most significant
// byte of an id is a character of the placeholder. The rest is its color, which
// some users turn off, so only iTerm2, which needs it, gets one: from the end of
// the 256 colors, as other programs use low ids.
func (t coverTerminal) id(n int) int {
	if t == coversByColor {
		return 240 + n
	}
	return (n + 1) << 24
}

// coverPlaceholder is the text the terminal draws the cover with id over.
// Each character says which cell of the cover it is, and has the most
// significant byte of id. The least significant one, if any, is their color.
func coverPlaceholder(id int) string {
	style := lipgloss.NewStyle()
	if color := id & 0xff; color != 0 {
		style = style.Foreground(lipgloss.ANSIColor(color))
	}
	lines := make([]string, coverRows)
	for row := range lines {
		var line strings.Builder
		for column := range coverColumns {
			line.WriteRune(kitty.Placeholder)
			line.WriteRune(kitty.Diacritic(row))
			line.WriteRune(kitty.Diacritic(column))
			line.WriteRune(kitty.Diacritic(id >> 24))
		}
		lines[row] = style.Render(line.String())
	}
	return strings.Join(lines, "\n")
}

// view is the cover, or a square with a note while there is none to show.
func (c coverArt) view() string {
	if c.shown != 0 {
		return coverPlaceholder(c.shown)
	}
	return noCoverStyle.Render(noCover)
}
