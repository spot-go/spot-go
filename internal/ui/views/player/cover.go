package player

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/jpeg" // Spotify's covers are JPEGs.
	_ "image/png"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi/kitty"
	"github.com/spot-go/spot-go/internal/ui/styles"
	"golang.org/x/image/draw"
)

type (
	// coverArt is the cover of what plays, which the player shows in the
	// terminals that draw images with the Kitty graphics protocol. spot-go
	// sends a cover to the terminal once, with an id, and the player then
	// writes placeholders, characters the terminal draws the cover over.
	// They are text like the rest of the window, so the cover needs no care
	// when the window changes.
	coverArt struct {
		// supported is true once the terminal said it is one that draws
		// covers.
		supported bool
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
	// coverRows and coverColumns are the size of the cover. Terminal cells
	// are about twice as tall as they are wide, so it shows as a square.
	coverRows    = 4
	coverColumns = 2 * coverRows
	coverGap     = "  "
	// coverPixels is the size of the images spot-go sends to the terminal,
	// enough for coverColumns on a high-density screen.
	coverPixels = 192
	// keptCovers is how many covers the terminal keeps.
	keptCovers = 8
	// coverRetryAfter is how long after failing, as while offline, a cover
	// is fetched again.
	coverRetryAfter = time.Minute
	noCover         = "♪"
)

// noCoverStyle is the square in place of the cover while spot-go has none.
var noCoverStyle = lipgloss.NewStyle().
	Foreground(styles.LipglossColorForegroundGreenSpotify).
	Background(styles.LipglossColorDarkGreen).
	Width(coverColumns).
	Height(coverRows).
	Align(lipgloss.Center, lipgloss.Center)

// drawsCovers reports whether the terminal that calls itself name, such as
// "ghostty 1.3.1" or "kitty(0.46.2)", draws images over placeholders. Kitty
// does since 0.28, and most other terminals with its graphics protocol don't.
// A multiplexer such as tmux answers with its own name, so it gets no covers.
func drawsCovers(name string) bool {
	if strings.HasPrefix(name, "ghostty") {
		return true
	}
	var major, minor int
	_, err := fmt.Sscanf(name, "kitty(%d.%d", &major, &minor)
	return err == nil && (major > 0 || minor >= 28)
}

// terminalKnown shows covers in a terminal that draws them. The player then
// takes more lines, from the tabs.
func (m Model) terminalKnown(msg tea.TerminalVersionMsg) (Model, tea.Cmd) {
	if m.cover.supported || !drawsCovers(msg.Name) {
		return m, nil
	}
	m.cover.supported = true
	return m, m.broadcast(m.contentDimension())
}

// followCover keeps the cover on what plays: it loads the one of a new song
// or episode, unless the terminal has it already, as for a song of the same
// album. Until Spotify reports the cover of a play started from a tab, for
// followGrace at most, the one before it still shows.
func (m Model) followCover(cmd tea.Cmd) (Model, tea.Cmd) {
	url := m.nowPlaying.info.Artwork
	if !m.cover.supported || url == m.cover.url ||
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
		cover, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return coverLoaded{url: url, err: err}
		}
		return coverLoaded{url: url, image: scaled(cover, coverPixels)}
	}
}

// scaled is img in at most size by size pixels. A terminal that draws a
// bigger image in a few cells may skip most of its pixels.
func scaled(img image.Image, size int) image.Image {
	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	longest := max(width, height)
	if longest <= size {
		return img
	}
	small := image.NewRGBA(image.Rect(0, 0, max(1, width*size/longest), max(1, height*size/longest)))
	draw.CatmullRom.Scale(small, small.Bounds(), img, img.Bounds(), draw.Src, nil)
	return small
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
	id := firstCoverID * (len(sent) + 1)
	if len(sent) == keptCovers {
		// The terminal replaces the image that has the same id.
		id = sent[0].id
		sent = sent[1:]
	}
	m.cover.sent = append(sent, sentCover{url: msg.url, id: id})
	return m, tea.Sequence(
		func() tea.Msg { return tea.RawMsg{Msg: sendCover(id, msg.image)} },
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

// firstCoverID is the first image id spot-go uses, and the others are its
// multiples: only the most significant byte of an id is a character of the
// placeholder, and the rest is its color, which some users turn off.
const firstCoverID = 1 << 24

// sendCover is the sequence that gives the terminal the cover, with id,
// without drawing it: the placeholders do (see coverPlaceholder).
func sendCover(id int, cover image.Image) string {
	var sequence strings.Builder
	// Encoding a PNG in memory doesn't fail.
	_ = kitty.EncodeGraphics(&sequence, cover, &kitty.Options{
		Action:           kitty.TransmitAndPut,
		Quiet:            2,
		ID:               id,
		Format:           kitty.PNG,
		Transmission:     kitty.Direct,
		Chunk:            true,
		VirtualPlacement: true,
		Columns:          coverColumns,
		Rows:             coverRows,
	})
	return sequence.String()
}

// coverPlaceholder is the text the terminal draws the cover with id over.
// Each character says which cell of the cover it is.
func coverPlaceholder(id int) string {
	lines := make([]string, coverRows)
	for row := range lines {
		var line strings.Builder
		for column := range coverColumns {
			line.WriteRune(kitty.Placeholder)
			line.WriteRune(kitty.Diacritic(row))
			line.WriteRune(kitty.Diacritic(column))
			line.WriteRune(kitty.Diacritic(id / firstCoverID))
		}
		lines[row] = line.String()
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
