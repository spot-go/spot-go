package cmd

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"regexp"
	"slices"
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
}

func fakeCover(t *testing.T) *coverHarness {
	t.Helper()
	// TTY_FORCE makes the buffer the tests write to a terminal for
	// colorprofile, and NO_COLOR leaves the progress bar without colors.
	for name, value := range map[string]string{"TTY_FORCE": "1", "NO_COLOR": "1", "TERM": "xterm-ghostty", "TERM_PROGRAM": "ghostty"} {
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

// drawn is what comes before the cover in out, the size of the cover, as the
// sequence that draws it says, and the text after it.
func drawn(t *testing.T, out string) (before, size, after string) {
	t.Helper()
	image := regexp.MustCompile(`(?s)^(.*?)((?:\x1b_G[^\x1b]*\x1b\\)+)(.*)$`).FindStringSubmatch(out)
	if image == nil {
		return "", "", ansi.Strip(out)
	}
	return image[1], regexp.MustCompile(`c=\d+,r=\d+`).FindString(image[2]), ansi.Strip(image[3])
}

func TestStatusShowsTheCover(t *testing.T) {
	long := playingWithCover(spotify.KindTrack)
	long.Item.Name = "Symphony No. 9 in D Minor, Op. 125 \"Choral\": IV. Finale. Presto - Allegro assai vivace"
	long.Item.Artists = []string{"坂本龍一坂本龍一坂本龍一坂本龍一坂本龍一坂本龍一坂本龍一坂本龍一"}
	tests := []struct {
		name       string
		status     spotify.Status
		columns    int
		rows       int
		wantBefore string
		wantSize   string
		want       string
	}{
		{"song", playingWithCover(spotify.KindTrack), 80, 24, "\n\n\n\n\n\n\n\x1b[7A", "c=14,r=7", `
                Playing   Paranoid
                Artist    Black Sabbath
                Album     Paranoid
                Progress  ███████░░░░░░░░░░░░░ (1:00 / 2:48)
                Device    Pixel 7 (Smartphone, volume 55%)
                Shuffle   off
                Repeat    off
`},
		{"episode", playingWithCover(spotify.KindEpisode), 80, 24, "\n\n\n\n\n\n\x1b[6A", "c=12,r=6", `
              Playing   The Episode
              Podcast   The Daily
              Progress  ███████░░░░░░░░░░░░░ (1:00 / 2:48)
              Device    Pixel 7 (Smartphone, volume 55%)
              Shuffle   off
              Repeat    off
`},
		// The cover needs 70 columns, and a line of the terminal more than
		// it takes, where the cursor ends.
		{"smallest terminal, names that don't fit", long, 70, 8, "\n\n\n\n\n\n\n\x1b[7A", "c=14,r=7", `
                Playing   Symphony No. 9 in D Minor, Op. 125 "Choral":
                          IV. Finale. Presto - Allegro assai vivace
                Artist    坂本龍一坂本龍一坂本龍一坂本龍一坂本龍一坂本
                          龍一坂本龍一坂本龍一
                Album     Paranoid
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
		fetched bool
		want    string
	}{
		{name: "not a terminal", env: "TTY_FORCE="},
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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, s := fakeCover(t), playingWithCover(spotify.KindTrack)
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
			if err := showStatus(t.Context(), &b, s); err != nil {
				t.Fatal(err)
			}
			if got := ansi.Strip(b.String()); got != want || strings.Contains(b.String(), "\x1b_G") {
				t.Errorf("status =\n%s\nwant\n%s", got, want)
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

func TestDrawsImages(t *testing.T) {
	tests := []struct {
		env  string
		want bool
	}{
		{"TERM=xterm-ghostty TERM_PROGRAM=ghostty", true},
		// Over SSH, only TERM gets there.
		{"TERM=xterm-ghostty", true},
		{"TERM=xterm-kitty", true},
		{"TERM=xterm-256color TERM_PROGRAM=ghostty", true},
		{"TERM=xterm-ghostty TMUX=", true},
		{"TERM=xterm-256color", false},
		{"TERM=xterm-256color TERM_PROGRAM=iTerm.app", false},
		{"TERM=xterm-256color TERM_PROGRAM=vscode", false},
		{"TERM=dumb TERM_PROGRAM=ghostty", false},
		// Terminals started from Ghostty, or in it.
		{"TERM=alacritty TERM_PROGRAM=ghostty", false},
		{"TERM=tmux-256color TERM_PROGRAM=tmux TMUX=/tmp/tmux-501/default,1,0", false},
		{"TERM=xterm-ghostty TMUX=/tmp/tmux-501/default,1,0", false},
		{"TERM=xterm-ghostty TERM_PROGRAM=ghostty ZELLIJ=0", false},
		{"TERM=xterm-256color TERM_PROGRAM=ghostty NVIM=/tmp/nvim.sock", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := drawsImages(strings.Fields(tt.env)); got != tt.want {
			t.Errorf("drawsImages(%q) = %t, want %t", tt.env, got, tt.want)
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
			if size != "c=14,r=7" || !strings.HasPrefix(after, tt.want) {
				t.Errorf("spot-go %s draws the cover with %q, and then writes\n%s\nwant it with c=14,r=7, and then\n%s", strings.Join(tt.args, " "), size, after, tt.want)
			}
		})
	}
}
