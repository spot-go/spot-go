package player

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi/kitty"
)

const (
	ghostty = "ghostty 1.4.0"
	iTerm   = "iTerm2 3.7.11"
)

// covers is where the player fetches covers in the tests.
type covers struct {
	size    int
	err     error
	fetched []string
}

func (c *covers) fetch(_ context.Context, url string) ([]byte, error) {
	c.fetched = append(c.fetched, url)
	if c.err != nil {
		return nil, c.err
	}
	cover := image.NewRGBA(image.Rect(0, 0, c.size, c.size))
	for i := range c.size {
		cover.Set(i, i, color.White)
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, cover, nil); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// newCoverHarness is the player with So What playing, in a terminal that
// calls itself name.
func newCoverHarness(t *testing.T, name string, width, height int) (*harness, *covers) {
	t.Helper()

	api := soWhatOnPixel()
	api.covers = true
	h := newHarnessWith(t, api, width, height)
	c := &covers{size: 300}
	m := h.player()
	m.cover.fetch = c.fetch
	h.model = m
	h.send(tea.ColorProfileMsg{Profile: colorprofile.TrueColor}, tea.TerminalVersionMsg{Name: name}, pollPlayback{})
	return h, c
}

// playing makes Spotify report item.
func (h *harness) playing(item string) {
	h.t.Helper()

	h.api.set(func(f *fakeAPI) { f.playingItem = item })
	h.send(pollPlayback{})
}

// shownCover is the id of the cover the player shows, or 0 when it shows
// none.
func (h *harness) shownCover() int {
	h.t.Helper()

	view := h.model.View().Content
	for n := range keptCovers + 1 {
		id := h.player().cover.terminal.id(n)
		shown := true
		for _, line := range strings.Split(coverPlaceholder(id), "\n") {
			shown = shown && strings.Contains(view, line)
		}
		if shown {
			return id
		}
	}
	if strings.ContainsRune(view, kitty.Placeholder) {
		h.t.Fatalf("view shows part of a cover:\n%q", view)
	}
	return 0
}

func (h *harness) wantCover(id, sent int) {
	h.t.Helper()

	if got := h.shownCover(); got != id {
		h.t.Fatalf("player shows cover %#x, want %#x", got, id)
	}
	if len(h.raw) != sent {
		h.t.Fatalf("player sent %d covers, want %d", len(h.raw), sent)
	}
}

// firstCoverID is the id of the first cover in Ghostty, and the others are its
// multiples.
const firstCoverID = 1 << 24

func TestPlayerShowsTheCoverOfWhatPlays(t *testing.T) {
	h, c := newCoverHarness(t, ghostty, 120, 40)

	h.wantCover(firstCoverID, 1)
	if want := []string{coverURL("spotify:track:so-what")}; !slices.Equal(c.fetched, want) {
		t.Fatalf("fetched %q, want %q", c.fetched, want)
	}
	// The two rows of the player are in the middle of the cover's four.
	h.wantPlayerRow(1, "So What — Miles Davis", "on Pixel 7")
	lines := strings.Split(h.view(), "\n")
	top := slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, "├") && strings.HasSuffix(line, "┤") })
	for _, text := range []string{"1:00 / 9:22", "60%"} {
		if !strings.Contains(lines[top+3], text) {
			t.Fatalf("third row of the player = %q, want %q in it", lines[top+3], text)
		}
	}
	if !strings.HasPrefix(lines[top+5], "└") {
		t.Fatalf("line under the cover = %q, want the bottom line", lines[top+5])
	}

	h.send(pollPlayback{}, tea.WindowSizeMsg{Width: 100, Height: 30})
	h.wantCover(firstCoverID, 1)
}

// TestPlaceholdersNameTheCoverTheTerminalGot has the values of the Kitty
// graphics protocol: a placeholder says the row and the column of its cell, and
// the most significant byte of the id of the image, with a diacritic each, as
// U+0305 for 0 and U+030D for 1. The rest of the id is its color, so it must
// have none.
func TestPlaceholdersNameTheCoverTheTerminalGot(t *testing.T) {
	h, _ := newCoverHarness(t, ghostty, 120, 40)

	if want := "i=16777216,"; !strings.Contains(h.raw[0], want) {
		t.Errorf("player sent %.60q, want %s in it", h.raw[0], want)
	}
	view := h.model.View().Content
	for _, want := range []string{
		" \U0010EEEE\u0305\u0305\u030D\U0010EEEE\u0305\u030D\u030D",
		" \U0010EEEE\u030D\u0305\u030D\U0010EEEE\u030D\u030D\u030D",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("view has no placeholders %+q:\n%+q", want, view)
		}
	}
}

// TestPlaceholdersInITermHaveAColor has what iTerm2 takes the id of the image
// from: the color, by its number among the 256, and the third diacritic, which
// has to be there, U+0305 for 0. With no color, it finds no image.
func TestPlaceholdersInITermHaveAColor(t *testing.T) {
	h, _ := newCoverHarness(t, iTerm, 120, 40)

	h.wantCover(240, 1)
	if want := "i=240,"; !strings.Contains(h.raw[0], want) {
		t.Errorf("player sent %.60q, want %s in it", h.raw[0], want)
	}
	view := h.model.View().Content
	for _, want := range []string{
		"\x1b[38;5;240m\U0010EEEE\u0305\u0305\u0305\U0010EEEE\u0305\u030D\u0305",
		"\x1b[38;5;240m\U0010EEEE\u030D\u0305\u0305\U0010EEEE\u030D\u030D\u0305",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("view has no placeholders %+q:\n%+q", want, view)
		}
	}

	h.playing("spotify:track:freddie")
	h.wantCover(241, 2)
}

func TestITermShowsCoversOnlyWithColors(t *testing.T) {
	for profile, want := range map[colorprofile.Profile]bool{
		colorprofile.TrueColor: true,
		colorprofile.ANSI256:   true,
		colorprofile.ANSI:      false,
		colorprofile.ASCII:     false,
	} {
		for _, name := range []string{iTerm, ghostty} {
			h, _ := newCoverHarness(t, "", 120, 40)
			// The terminal may answer before the player knows its colors.
			h.send(tea.ColorProfileMsg{Profile: colorprofile.ASCII}, tea.TerminalVersionMsg{Name: name}, tea.ColorProfileMsg{Profile: profile}, pollPlayback{})

			want := want || name == ghostty
			if got := h.shownCover() != 0; got != want {
				t.Errorf("%s with %v shows the cover: %t, want %t", name, profile, got, want)
			}
			wantHeight := 40 - 3 - fullPlayerChrome
			if want {
				wantHeight = 40 - 3 - coverPlayerChrome
			}
			if got := h.playlists().height; got != wantHeight {
				t.Errorf("%s with %v leaves %d lines to the tab, want %d", name, profile, got, wantHeight)
			}
		}
	}
}

func TestPlayerSendsTheCoverBeforeItShows(t *testing.T) {
	h, _ := newCoverHarness(t, ghostty, 120, 40)
	h.playing("spotify:track:freddie")
	m := h.player()
	m.cover.url, m.cover.sent = coverURL("spotify:track:new"), nil

	loaded, cmd := m.coverLoaded(coverLoaded{url: m.cover.url, image: image.NewRGBA(image.Rect(0, 0, 1, 1))})

	if loaded.cover.shown != 2*firstCoverID {
		t.Fatalf("player shows cover %#x before the terminal has the new one, want the one before it", loaded.cover.shown)
	}
	msgs := h.exec(cmd)
	if len(msgs) != 2 {
		t.Fatalf("got %d messages, want the cover and then coverSent", len(msgs))
	}
	if _, ok := msgs[0].(tea.RawMsg); !ok || msgs[1] != tea.Msg(coverSent{url: m.cover.url}) {
		t.Fatalf("got %T and %v, want the cover and then coverSent", msgs[0], msgs[1])
	}
}

func TestPlayerSendsTheCoverAsASmallPNG(t *testing.T) {
	h, _ := newCoverHarness(t, ghostty, 120, 40)

	var data string
	// It first deletes the image that had the id.
	raw, ok := strings.CutPrefix(h.raw[0], fmt.Sprintf("\x1b_Gq=2,i=%d,d=I,a=d\x1b\\", firstCoverID))
	if !ok {
		t.Fatalf("player sends %.60q, want it to delete the image first", h.raw[0])
	}
	for i, chunk := range strings.Split(strings.TrimSuffix(raw, "\x1b\\"), "\x1b\\") {
		options, payload, ok := strings.Cut(strings.TrimPrefix(chunk, "\x1b_G"), ";")
		if !ok || !strings.HasPrefix(chunk, "\x1b_G") {
			t.Fatalf("chunk %d = %.40q, want a Kitty graphics command", i, chunk)
		}
		data += payload
		if i > 0 {
			continue
		}
		for _, want := range []string{"a=T", "U=1", "q=2", "f=100", fmt.Sprintf("i=%d", firstCoverID), "c=8", "r=4"} {
			if !slices.Contains(strings.Split(options, ","), want) {
				t.Errorf("options = %q, want %s in them", options, want)
			}
		}
	}
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		t.Fatal(err)
	}
	cover, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := cover.Bounds(), image.Rect(0, 0, 192, 192); got != want {
		t.Fatalf("cover is %v, want %v", got, want)
	}
}

func TestOnlyTerminalsThatDrawCoversGetThem(t *testing.T) {
	for name, want := range map[string]bool{
		ghostty:                   true,
		"ghostty 1.3.0-dev+abc":   true,
		"kitty(0.51.1)":           true,
		"kitty(0.28.0)":           true,
		"kitty(0.27.1)":           false,
		"kitty(1.0.0)":            true,
		"kitty":                   false,
		"tmux 3.6a":               false,
		"WezTerm 20240203-110809": false,
		"iTerm2 3.7.11":           true,
		"iTerm2 3.6.7":            true,
		"iTerm2 3.6.10beta1":      true,
		"iTerm2 3.7.0beta1":       true,
		"iTerm2 4.0":              true,
		"iTerm2 3.6.6":            false,
		"iTerm2 3.5.14":           false,
		"iTerm2 3.6":              false,
		"iTerm2":                  false,
		"XTerm(390)":              false,
		"":                        false,
	} {
		h, c := newCoverHarness(t, name, 120, 40)

		if got := h.shownCover() != 0; got != want {
			t.Errorf("%q shows the cover: %t, want %t", name, got, want)
		}
		if got := len(c.fetched) > 0; got != want {
			t.Errorf("%q fetches the cover: %t, want %t", name, got, want)
		}
		wantHeight := 40 - 3 - fullPlayerChrome
		if want {
			wantHeight = 40 - 3 - coverPlayerChrome
		}
		if got := h.playlists().height; got != wantHeight {
			t.Errorf("%q leaves %d lines to the tab, want %d", name, got, wantHeight)
		}
	}
}

func TestCoverPlayerFitsTheWindow(t *testing.T) {
	h, _ := newCoverHarness(t, ghostty, 120, 40)
	for width := 40; width <= 130; width += 5 {
		for height := 8; height <= 40; height++ {
			h.send(tea.WindowSizeMsg{Width: width, Height: height})

			lines := strings.Split(h.view(), "\n")
			if len(lines) > height {
				t.Fatalf("%dx%d: view has %d lines", width, height, len(lines))
			}
			for _, line := range lines {
				if got := lipgloss.Width(line); got > width {
					t.Fatalf("%dx%d: line is %d columns wide: %q", width, height, got, line)
				}
			}
			want := width >= 70 && height >= 22
			if got := h.shownCover() != 0; got != want {
				t.Fatalf("%dx%d: shows the cover: %t, want %t", width, height, got, want)
			}
			if want {
				wantFrameEdges(t, h.view(), width)
			}
		}
	}
}

func TestPlayerShowsTheCoverOfTheNextSong(t *testing.T) {
	h, c := newCoverHarness(t, ghostty, 120, 40)

	h.playing("spotify:track:freddie")
	h.wantCover(2*firstCoverID, 2)

	// The terminal still has the cover of So What.
	h.playing("spotify:track:so-what")
	h.wantCover(firstCoverID, 2)
	if len(c.fetched) != 2 {
		t.Fatalf("fetched %q, want each cover once", c.fetched)
	}
}

func TestPlayerReplacesTheCoverShownLongestAgo(t *testing.T) {
	h, _ := newCoverHarness(t, ghostty, 120, 40)
	for i := 2; i <= keptCovers; i++ {
		h.playing(fmt.Sprintf("spotify:track:%d", i))
		h.wantCover(i*firstCoverID, i)
	}
	h.playing("spotify:track:so-what")
	h.wantCover(firstCoverID, keptCovers)

	h.playing("spotify:track:new")
	h.wantCover(2*firstCoverID, keptCovers+1)

	h.playing("spotify:track:2")
	h.wantCover(3*firstCoverID, keptCovers+2)
}

func TestPlayerDropsTheCoverOfASkippedSong(t *testing.T) {
	h, _ := newCoverHarness(t, ghostty, 120, 40)

	h.send(coverLoaded{url: coverURL("spotify:track:skipped"), image: image.NewRGBA(image.Rect(0, 0, 1, 1))})

	h.wantCover(firstCoverID, 1)
}

func TestPlayerShowsANoteWithoutACover(t *testing.T) {
	h, _ := newCoverHarness(t, ghostty, 120, 40)

	h.api.set(func(f *fakeAPI) {
		f.covers = false
		f.nextItem, f.nextName = "spotify:local:demo", "Demo"
	})
	h.send(key("n"))

	h.wantPlayerRow(1, "Demo")
	h.wantCover(0, 1)
	if !strings.Contains(h.view(), noCover) {
		t.Fatalf("view has no %s in place of the cover:\n%s", noCover, h.view())
	}
}

func TestPlayerKeepsTheCoverUntilSpotifyReportsTheNextOne(t *testing.T) {
	h, _ := newCoverHarness(t, ghostty, 120, 40)
	h.send(playbackStarted{uri: "spotify:playlist:rock", item: "spotify:track:freddie", name: "Freddie Freeloader"})
	h.wantPlayerRow(1, "Freddie Freeloader")
	h.wantCover(firstCoverID, 1)

	// Spotify never reported a cover.
	m := h.player()
	m.nowPlaying.commandAt = time.Now().Add(-followGrace)
	h.model = m
	h.send(progressTicked{})
	h.wantCover(0, 1)
}

func TestPlayerShowsTheCoverOfAnEpisodePlayedFromSearch(t *testing.T) {
	h, c := newCoverHarness(t, ghostty, 120, 40)
	episode := episodeURI("How the Vote Count Works")
	h.api.set(func(f *fakeAPI) {
		f.searchItems = map[string][]string{
			"episode": {episodeJSON(testEpisode{name: "How the Vote Count Works", date: "2024-11-07", precision: "day", durationMs: 3134000})},
		}
		f.onPlay = func(f *fakeAPI) {
			// The episode plays on its own, and Spotify reports its show.
			f.playing, f.playingType, f.playingItem, f.playingName = "spotify:show:s0", "episode", episode, "How the Vote Count Works"
			f.progressMs = 0
		}
	})
	h.confirmStarts()
	h.openSearchTab()
	h.searchFor("beatles")
	h.selectSearchCategory("Episodes")

	h.send(key("enter"))

	h.wantPlayerRow(1, "How the Vote Count Works")
	h.wantCover(2*firstCoverID, 2)
	if got := c.fetched[len(c.fetched)-1]; got != coverURL(episode) {
		t.Fatalf("fetched %q, want the cover of the episode", got)
	}
}

func TestPlayerTriesACoverThatFailedAgain(t *testing.T) {
	h, c := newCoverHarness(t, ghostty, 120, 40)
	c.err = errors.New("offline")
	h.holdTimers = true

	h.playing("spotify:track:freddie")

	h.wantCover(0, 1)
	if want := (coverRetry{url: coverURL("spotify:track:freddie")}); !slices.Contains(h.timers, tea.Msg(want)) || !slices.Contains(h.delays, coverRetryAfter) {
		t.Fatalf("timers = %v after %v, want %v after %v", h.timers, h.delays, want, coverRetryAfter)
	}

	c.err = nil
	h.holdTimers = false
	h.send()
	h.wantCover(2*firstCoverID, 2)
}

func TestPlayerDoesNotRetryTheCoverOfASkippedSong(t *testing.T) {
	h, c := newCoverHarness(t, ghostty, 120, 40)

	h.send(coverRetry{url: coverURL("spotify:track:skipped")}, coverRetry{url: coverURL("spotify:track:so-what")})

	h.wantCover(firstCoverID, 1)
	if len(c.fetched) != 1 {
		t.Fatalf("fetched %q, want only the cover of what plays", c.fetched)
	}
}

func TestPlayerShowsANoteForACoverItCanNotRead(t *testing.T) {
	h, _ := newCoverHarness(t, ghostty, 120, 40)
	h.holdTimers = true
	m := h.player()
	m.cover.fetch = func(context.Context, string) ([]byte, error) { return []byte("not an image"), nil }
	h.model = m

	h.playing("spotify:track:freddie")

	h.wantCover(0, 1)
}

func TestPlayerAsksTheTerminalWhatItIs(t *testing.T) {
	m := newModel(120, 40)
	h := &harness{t: t, model: m}

	if msgs := h.exec(m.Init()); !slices.Contains(msgs, tea.RequestTerminalVersion()) {
		t.Fatalf("Init sends %v, want it to ask the terminal for its version", msgs)
	}
}
