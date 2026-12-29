package cmd

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/spot-go/spot-go/internal/soloist"
	"github.com/spot-go/spot-go/internal/spotify"
)

const coverURL = "https://i.scdn.co/image/300"

// coverHarness is a Ghostty with room for the cover, and the server of the
// covers.
type coverHarness struct {
	columns, rows int
	fetched       []string
	fetch         func(ctx context.Context) ([]byte, error)
	realSize      func(io.Writer) (int, int)
}

// iTerm and iTermOverSSH are what iTerm2 sets, in place of what Ghostty does.
var (
	iTerm        = map[string]string{"TERM": "xterm-256color", "TERM_PROGRAM": "iTerm.app", "LC_TERMINAL": "iTerm2"}
	iTermOverSSH = map[string]string{"TERM": "xterm-256color", "TERM_PROGRAM": "", "LC_TERMINAL": "iTerm2"}
)

func fakeCover(t *testing.T) *coverHarness {
	t.Helper()
	// TTY_FORCE makes the buffer the tests write to a terminal for
	// colorprofile, and NO_COLOR leaves the progress bar without colors.
	for name, value := range map[string]string{"TTY_FORCE": "1", "NO_COLOR": "1", "TERM": "xterm-ghostty", "TERM_PROGRAM": "ghostty", "LC_TERMINAL": ""} {
		t.Setenv(name, value)
	}
	for _, name := range innerTerminals {
		t.Setenv(name, "")
	}
	h := &coverHarness{columns: 80, rows: 24, fetch: func(context.Context) ([]byte, error) {
		var data bytes.Buffer
		err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 300, 300)))
		return data.Bytes(), err
	}}
	oldFetch, oldSize, oldTimeout := fetchCover, terminalSize, coverTimeout
	h.realSize = oldSize
	fetchCover = func(ctx context.Context, url string) ([]byte, error) {
		h.fetched = append(h.fetched, url)
		return h.fetch(ctx)
	}
	terminalSize = func(io.Writer) (int, int) { return h.columns, h.rows }
	t.Cleanup(func() { fetchCover, terminalSize, coverTimeout = oldFetch, oldSize, oldTimeout })
	return h
}

// playingWithCover is what plays in the tests: a song, or an episode, with a
// cover, whose status takes 7 lines, or 6.
func playingWithCover(kind string) spotify.Status {
	s := spotify.Status{
		Playing: true, Kind: kind, Progress: time.Minute, Repeat: spotify.RepeatOff,
		Device: &spotify.StatusDevice{Name: "Pixel 7", Type: "Smartphone", Volume: 55, SupportsVolume: true},
		Item: &spotify.StatusItem{
			Kind: kind, Name: "Paranoid", Artists: []string{"Black Sabbath"}, Album: "Paranoid", Duration: 168 * time.Second, Artwork: coverURL,
		},
	}
	if kind == spotify.KindEpisode {
		s.Item.Name, s.Item.Show = "The Episode", "The Daily"
	}
	return s
}

// drawn is what comes before the cover in out, the size of the cover, in
// columns and rows, as the sequence that draws it says, and in pixels, and the
// text after it, as the terminal shows it, to the right of the cover.
func drawn(t *testing.T, out string) (before, size, after string) {
	t.Helper()
	// As Kitty takes it, in chunks, and as iTerm2 does, with the cursor
	// saved and restored.
	image := regexp.MustCompile(`(?s)^(.*?)((?:\x1b_G[^\x1b]*\x1b\\)+|\x1b7\x1b\]1337;File=[^\a]*\a\x1b8)(.*)$`).FindStringSubmatch(out)
	if image == nil {
		return "", "", ansi.Strip(out)
	}
	var encoded strings.Builder
	for _, chunk := range regexp.MustCompile(`(?:_G[^;]*;|:)([^\x1b\a]*)[\x1b\a]`).FindAllStringSubmatch(image[2], -1) {
		encoded.WriteString(chunk[1])
	}
	cover, err := png.DecodeConfig(base64.NewDecoder(base64.StdEncoding, strings.NewReader(encoded.String())))
	if err != nil {
		t.Fatal(err)
	}
	size = fmt.Sprintf("%s %dx%d", regexp.MustCompile(`c=\d+,r=\d+|width=\d+;height=\d+`).FindString(image[2]), cover.Width, cover.Height)
	// Spaces erase the cover in iTerm2, so the lines get past it without them.
	if regexp.MustCompile(`(?m)^ `).MatchString(image[3]) {
		t.Errorf("status writes spaces over the cover:\n%q", image[3])
	}
	after = regexp.MustCompile(`\x1b\[\d+C`).ReplaceAllStringFunc(image[3], func(forward string) string {
		n, _ := strconv.Atoi(strings.Trim(forward, "\x1b[C"))
		return strings.Repeat(" ", n)
	})
	return image[1], size, ansi.Strip(after)
}

func TestStatusShowsTheCover(t *testing.T) {
	long := playingWithCover(spotify.KindTrack)
	long.Item.Name = "Symphony No. 9 in D Minor, Op. 125 \"Choral\": IV. Finale. Presto - Allegro assai vivace"
	long.Item.Artists = []string{"坂本龍一坂本龍一坂本龍一坂本龍一坂本龍一坂本龍一坂本龍一坂本龍一"}
	tests := []struct {
		name       string
		env        map[string]string
		status     spotify.Status
		columns    int
		rows       int
		wantBefore string
		wantSize   string
		want       string
	}{
		{"song", nil, playingWithCover(spotify.KindTrack), 80, 24, "\n\n\n\n\n\n\n\x1b[7A", "c=14,r=7 300x300", `
                Playing   Paranoid
                Artist    Black Sabbath
                Album     Paranoid
                Progress  ███████░░░░░░░░░░░░░ (1:00 / 2:48)
                Device    Pixel 7 (Smartphone, volume 55%)
                Shuffle   off
                Repeat    off
`},
		{"episode", nil, playingWithCover(spotify.KindEpisode), 80, 24, "\n\n\n\n\n\n\x1b[6A", "c=12,r=6 288x288", `
              Playing   The Episode
              Podcast   The Daily
              Progress  ███████░░░░░░░░░░░░░ (1:00 / 2:48)
              Device    Pixel 7 (Smartphone, volume 55%)
              Shuffle   off
              Repeat    off
`},
		// The cover needs 70 columns, and a line of the terminal more than
		// it takes, where the cursor ends.
		{"smallest terminal, names that don't fit", nil, long, 70, 8, "\n\n\n\n\n\n\n\x1b[7A", "c=14,r=7 300x300", `
                Playing   Symphony No. 9 in D Minor, Op. 125
                          "Choral": IV. Finale. Presto - Allegro
                          assai vivace
                Artist    坂本龍一坂本龍一坂本龍一坂本龍一坂本龍一坂
                          本龍一坂本龍一坂本龍一
                Album     Paranoid
                Progress  ███████░░░░░░░░░░░░░ (1:00 / 2:48)
                Device    Pixel 7 (Smartphone, volume 55%)
                Shuffle   off
                Repeat    off
`},
		{"iTerm2", iTerm, long, 80, 24, "\n\n\n\n\n\n\n\x1b[7A", "width=14;height=7 300x300", `
                Playing   Symphony No. 9 in D Minor, Op. 125 "Choral": IV.
                          Finale. Presto - Allegro assai vivace
                Artist    坂本龍一坂本龍一坂本龍一坂本龍一坂本龍一坂本龍一坂本
                          龍一坂本龍一
                Album     Paranoid
                Progress  ███████░░░░░░░░░░░░░ (1:00 / 2:48)
                Device    Pixel 7 (Smartphone, volume 55%)
                Shuffle   off
                Repeat    off
`},
		{"episode in iTerm2, over SSH", iTermOverSSH, playingWithCover(spotify.KindEpisode), 80, 24, "\n\n\n\n\n\n\x1b[6A", "width=12;height=6 288x288", `
              Playing   The Episode
              Podcast   The Daily
              Progress  ███████░░░░░░░░░░░░░ (1:00 / 2:48)
              Device    Pixel 7 (Smartphone, volume 55%)
              Shuffle   off
              Repeat    off
`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := fakeCover(t)
			h.columns, h.rows = tt.columns, tt.rows
			for name, value := range tt.env {
				t.Setenv(name, value)
			}

			var b bytes.Buffer
			if err := showStatus(t.Context(), &b, tt.status); err != nil {
				t.Fatal(err)
			}
			before, size, after := drawn(t, b.String())
			if before != tt.wantBefore || size != tt.wantSize {
				t.Errorf("status draws the cover after %q, with %q, want it after %q, with %q", before, size, tt.wantBefore, tt.wantSize)
			}
			if want := strings.TrimPrefix(tt.want, "\n"); after != want {
				t.Errorf("status =\n%s\nwant\n%s", after, want)
			}
			if !slices.Equal(h.fetched, []string{coverURL}) {
				t.Errorf("fetched %q, want the cover once", h.fetched)
			}
		})
	}
}

func TestStatusLinesFitBesideTheCover(t *testing.T) {
	names := []string{
		"While My Guitar Gently Weeps (feat. Eric Clapton) - Live at Madison Square Garden - Remastered 2011",
		"Symphony No. 9 in D Minor, Op. 125 - \"Choral\" - - IV. Finale. Presto -- Allegro assai vivace",
		"坂本龍一坂本龍一坂本龍一坂本龍一 - 坂本龍一坂本龍一坂本龍一坂本龍一坂本龍一",
		strings.Repeat("a", 200) + " - b",
	}
	spaces := regexp.MustCompile(`\s+`)
	h := fakeCover(t)
	for h.columns = 70; h.columns <= 130; h.columns++ {
		for _, name := range names {
			s := playingWithCover(spotify.KindTrack)
			s.Item.Name = name
			s.Progress, s.Item.Duration = 10*time.Hour, 11*time.Hour
			var b bytes.Buffer
			if err := showStatus(t.Context(), &b, s); err != nil {
				t.Fatal(err)
			}
			_, _, after := drawn(t, b.String())
			for line := range strings.Lines(after) {
				line = strings.TrimSuffix(line, "\n")
				if width := ansi.StringWidth(line); width > h.columns || strings.TrimSpace(line) == "" {
					t.Errorf("on %d columns, status has a line of %d: %q", h.columns, width, line)
				}
			}
			before, _, _ := strings.Cut(after, "Artist ")
			if got, want := spaces.ReplaceAllString(before, ""), spaces.ReplaceAllString("Playing"+name, ""); got != want {
				t.Errorf("on %d columns, status shows the name as %q, want %q", h.columns, got, want)
			}
			if !strings.Contains(after, "(10:00:00 / 11:00:00)\n") {
				t.Errorf("on %d columns, status wraps the progress:\n%s", h.columns, after)
			}
		}
	}
}

func TestStatusWithoutTheCover(t *testing.T) {
	const song = `Playing   Paranoid
Artist    Black Sabbath
Album     Paranoid
Progress  ███████░░░░░░░░░░░░░ (1:00 / 2:48)
Device    Pixel 7 (Smartphone, volume 55%)
Shuffle   off
Repeat    off
`
	tests := []struct {
		name    string
		env     string
		change  func(*coverHarness, *spotify.Status)
		timeout time.Duration
		fetched bool
		want    string
	}{
		{name: "not a terminal", change: func(h *coverHarness, _ *spotify.Status) { terminalSize = h.realSize }},
		{name: "terminal without images", env: "TERM=xterm"},
		{name: "terminal of tmux", env: "TMUX=/tmp/tmux-501/default,1,0"},
		{name: "narrow terminal", change: func(h *coverHarness, _ *spotify.Status) { h.columns = 69 }},
		{name: "short terminal", change: func(h *coverHarness, _ *spotify.Status) { h.rows = 7 }},
		{name: "terminal of no known size", change: func(h *coverHarness, _ *spotify.Status) { h.columns, h.rows = 0, 0 }},
		{name: "song without a cover", change: func(_ *coverHarness, s *spotify.Status) { s.Item.Artwork = "" }},
		{
			name:   "ad",
			change: func(_ *coverHarness, s *spotify.Status) { *s = spotify.Status{Playing: true, Kind: "ad"} },
			want:   "Playing  An ad\n",
		},
		{
			name: "cover that fails",
			change: func(h *coverHarness, _ *spotify.Status) {
				h.fetch = func(context.Context) ([]byte, error) { return nil, errors.New("offline") }
			},
			fetched: true,
		},
		{
			name: "cover that is no image",
			change: func(h *coverHarness, _ *spotify.Status) {
				h.fetch = func(context.Context) ([]byte, error) { return []byte("no image"), nil }
			},
			fetched: true,
		},
		{
			name: "cover that takes long",
			change: func(h *coverHarness, _ *spotify.Status) {
				coverTimeout = time.Millisecond
				h.fetch = func(ctx context.Context) ([]byte, error) {
					<-ctx.Done()
					return nil, ctx.Err()
				}
			},
			fetched: true,
		},
		{
			name:    "time of the command that ends",
			timeout: time.Millisecond,
			change: func(h *coverHarness, _ *spotify.Status) {
				h.fetch = func(ctx context.Context) ([]byte, error) {
					<-ctx.Done()
					return nil, ctx.Err()
				}
			},
			fetched: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, s := fakeCover(t), playingWithCover(spotify.KindTrack)
			ctx, cancel := context.WithTimeout(t.Context(), cmp.Or(tt.timeout, time.Minute))
			defer cancel()
			if name, value, ok := strings.Cut(tt.env, "="); ok {
				t.Setenv(name, value)
			}
			if tt.change != nil {
				tt.change(h, &s)
			}
			want := tt.want
			if want == "" {
				want = song
			}

			var b bytes.Buffer
			if err := showStatus(ctx, &b, s); err != nil {
				t.Fatal(err)
			}
			if got := strings.ReplaceAll(b.String(), "\x1b[m", ""); got != want {
				t.Errorf("status =\n%q\nwant\n%q", got, want)
			}
			if got := len(h.fetched) > 0; got != tt.fetched {
				t.Errorf("fetched %q, want a cover: %t", h.fetched, tt.fetched)
			}
		})
	}
}

func TestStatusInterruptedWhileItGetsTheCover(t *testing.T) {
	h := fakeCover(t)
	ctx, cancel := context.WithCancel(t.Context())
	h.fetch = func(ctx context.Context) ([]byte, error) {
		cancel()
		<-ctx.Done()
		return nil, ctx.Err()
	}

	var b bytes.Buffer
	if err := showStatus(ctx, &b, playingWithCover(spotify.KindTrack)); !errors.Is(err, context.Canceled) {
		t.Errorf("showStatus() = %v, want %v", err, context.Canceled)
	}
	if b.Len() > 0 {
		t.Errorf("status wrote %q, want nothing", b.String())
	}
}

func TestTerminalsThatDrawImages(t *testing.T) {
	const kitty, iTerm = "\x1b_G", "\x1b7\x1b]1337;File="
	tests := []struct{ env, want string }{
		{"TERM=xterm-ghostty TERM_PROGRAM=ghostty", kitty},
		// Over SSH, only TERM gets there.
		{"TERM=xterm-ghostty", kitty},
		{"TERM=xterm-kitty", kitty},
		{"TERM=xterm-256color TERM_PROGRAM=ghostty", kitty},
		{"TERM=xterm-ghostty TMUX=", kitty},
		{"TERM=xterm-256color TERM_PROGRAM=iTerm.app LC_TERMINAL=iTerm2", iTerm},
		{"TERM=xterm TERM_PROGRAM=iTerm.app", iTerm},
		// Over SSH, LC_TERMINAL gets there too.
		{"TERM=xterm-256color LC_TERMINAL=iTerm2", iTerm},
		{"TERM=xterm-256color", ""},
		{"TERM=xterm-256color TERM_PROGRAM=Apple_Terminal", ""},
		{"TERM=dumb TERM_PROGRAM=ghostty", ""},
		{"TERM=dumb TERM_PROGRAM=iTerm.app LC_TERMINAL=iTerm2", ""},
		// Terminals started from Ghostty or iTerm2, or in them.
		{"TERM=xterm-ghostty TERM_PROGRAM=ghostty LC_TERMINAL=iTerm2", kitty},
		{"TERM=xterm-256color TERM_PROGRAM=vscode LC_TERMINAL=iTerm2", ""},
		{"TERM=alacritty TERM_PROGRAM=ghostty", ""},
		{"TERM=alacritty TERM_PROGRAM=iTerm.app LC_TERMINAL=iTerm2", ""},
		{"TERM=tmux-256color TERM_PROGRAM=tmux TMUX=/tmp/tmux-501/default,1,0", ""},
		{"TERM=xterm-ghostty TMUX=/tmp/tmux-501/default,1,0", ""},
		{"TERM=xterm-256color TERM_PROGRAM=iTerm.app LC_TERMINAL=iTerm2 TMUX=/tmp/tmux-501/default,1,0", ""},
		{"TERM=xterm-ghostty STY=1.pts-0.host", ""},
		{"TERM=xterm-ghostty TERM_PROGRAM=ghostty ZELLIJ=0", ""},
		{"TERM=xterm-256color TERM_PROGRAM=ghostty NVIM=/tmp/nvim.sock", ""},
		{"TERM=xterm-256color TERM_PROGRAM=ghostty TERMINAL_EMULATOR=JetBrains-JediTerm", ""},
		{"TERM=xterm-256color TERM_PROGRAM=ghostty VIM_TERMINAL=901", ""},
		{"TERM=xterm-256color TERM_PROGRAM=ghostty INSIDE_EMACS=30.1,comint", ""},
		{"", ""},
	}
	for _, tt := range tests {
		draw := drawing(strings.Fields(tt.env))
		if draw == nil {
			if tt.want != "" {
				t.Errorf("with %q, the terminal draws no images, want %q", tt.env, tt.want)
			}
			continue
		}
		if got := draw(image.NewRGBA(image.Rect(0, 0, 1, 1)), 7); tt.want == "" || !strings.HasPrefix(got, tt.want) {
			t.Errorf("with %q, the terminal draws images with %q, want %q", tt.env, got, tt.want)
		}
	}
}

func TestCommandsThatShowTheCover(t *testing.T) {
	const song = "                Playing   Paranoid\n                Artist    Black Sabbath\n"
	for _, tt := range []struct {
		args    []string
		playing bool
		want    string
	}{
		{[]string{"status"}, true, song},
		{[]string{"status", "--queue"}, true, song},
		{[]string{"toggle", "-v"}, false, song},
		{[]string{"play", "-v"}, false, song},
		{[]string{"pause", "-v"}, true, strings.Replace(song, "Playing", "Paused ", 1)},
		{[]string{"devices", "spot-go", "-v"}, true, song},
		{[]string{"status", "--json"}, true, ""},
		{[]string{"toggle"}, false, ""},
	} {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			h := fakeCover(t)
			fakeDevices(t, ownState(false, soloist.Playing), &fakeWebAPI{device: "phone", playing: tt.playing, loaded: true, artwork: coverURL, ownListed: true})

			if _, errOut, err := executeSplit(t, tt.args...); err != nil || errOut != "" {
				t.Fatalf("spot-go %s = %v, wrote %q to standard error", strings.Join(tt.args, " "), err, errOut)
			}
			_, size, after := drawn(t, output.String())
			if tt.want == "" {
				if size != "" || len(h.fetched) > 0 {
					t.Errorf("spot-go %s draws the cover, want none", strings.Join(tt.args, " "))
				}
				return
			}
			if size != "c=14,r=7 300x300" || !strings.HasPrefix(after, tt.want) {
				t.Errorf("spot-go %s draws the cover with %q, and then writes\n%s\nwant it with c=14,r=7 300x300, and then\n%s", strings.Join(tt.args, " "), size, after, tt.want)
			}
		})
	}
}

func TestStatusFitsTheQueueInTheTerminal(t *testing.T) {
	h := fakeCover(t)
	h.columns = 72
	long := `{"type":"track","uri":"spotify:track:l","name":"` + strings.Repeat("a", 100) + `","duration_ms":356000,"artists":[{"name":"Black Sabbath"}],"album":{"name":"Paranoid","images":[]}}`
	fakePlayback(t, ownState(false, soloist.Playing), &fakeWebAPI{device: "phone", playing: true, loaded: true, artwork: coverURL, next: []string{long}})

	out, errOut, err := executeSplit(t, "status", "--queue")
	if err != nil || errOut != "" {
		t.Fatalf("spot-go status --queue = %v, wrote %q to standard error", err, errOut)
	}
	_, queue, _ := strings.Cut(out, "Queue\n")
	if width := ansi.StringWidth(strings.TrimSuffix(queue, "\n")); width != h.columns || !strings.Contains(queue, "…") {
		t.Errorf("the queue takes %d columns, want %d:\n%s", width, h.columns, queue)
	}
}
