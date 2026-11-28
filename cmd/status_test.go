package cmd

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/spot-go/spot-go/internal/spotify"
)

func TestWriteStatus(t *testing.T) {
	phone := &spotify.StatusDevice{ID: "phone", Name: "Pixel 7", Type: "Smartphone", Volume: 55, SupportsVolume: true}
	song := &spotify.StatusItem{
		Kind:     spotify.KindTrack,
		URI:      "spotify:track:t",
		Name:     "Paranoid",
		Artists:  []string{"Black Sabbath"},
		Album:    "Paranoid",
		Duration: 168 * time.Second,
	}
	tests := []struct {
		name   string
		status spotify.Status
		want   string
	}{
		{
			"song",
			spotify.Status{Playing: true, Kind: spotify.KindTrack, Progress: time.Minute, Repeat: spotify.RepeatContext, Device: phone, Item: song},
			`
Playing   Paranoid
Artist    Black Sabbath
Album     Paranoid
Progress  ███████░░░░░░░░░░░░░ (1:00 / 2:48)
Device    Pixel 7 (Smartphone, volume 55%)
Shuffle   off
Repeat    on
`,
		},
		{
			"paused song of two artists",
			spotify.Status{
				Kind: spotify.KindTrack, Progress: 3*time.Minute + 5*time.Second, Shuffle: true, Repeat: spotify.RepeatTrack,
				Device: &spotify.StatusDevice{ID: "tv", Name: "Living Room", Type: "TV"},
				Item:   &spotify.StatusItem{Kind: spotify.KindTrack, Name: "Under Pressure", Artists: []string{"Queen", "David Bowie"}, Album: "Hot Space", Duration: 4 * time.Minute},
			},
			`
Paused    Under Pressure
Artists   Queen, David Bowie
Album     Hot Space
Progress  ███████████████░░░░░ (3:05 / 4:00)
Device    Living Room (TV)
Shuffle   on
Repeat    one
`,
		},
		{
			"episode",
			spotify.Status{
				Playing: true, Kind: spotify.KindEpisode, Progress: time.Hour + 2*time.Minute + 3*time.Second, Repeat: spotify.RepeatOff, Device: phone,
				Item: &spotify.StatusItem{Kind: spotify.KindEpisode, Name: "The Episode", Show: "The Daily", Duration: 2 * time.Hour},
			},
			`
Playing   The Episode
Podcast   The Daily
Progress  ██████████░░░░░░░░░░ (1:02:03 / 2:00:00)
Device    Pixel 7 (Smartphone, volume 55%)
Shuffle   off
Repeat    off
`,
		},
		{
			"local file without album nor duration",
			spotify.Status{
				Playing: true, Progress: 5 * time.Second,
				Device: &spotify.StatusDevice{Name: "spot-go@mac", Type: "Computer"},
				Item:   &spotify.StatusItem{Kind: spotify.KindTrack, URI: "spotify:local:::Demo:0", Name: "Demo"},
			},
			`
Playing   Demo
Progress  0:05
Device    spot-go@mac (Computer)
Shuffle   off
`,
		},
		{"nothing plays", spotify.Status{}, "\nNothing is playing\n"},
		{
			"nothing plays on a device",
			spotify.Status{Device: phone, Repeat: spotify.RepeatOff},
			`
Nothing is playing
Device   Pixel 7 (Smartphone, volume 55%)
Shuffle  off
Repeat   off
`,
		},
		{"ad", spotify.Status{Playing: true, Kind: "ad", Device: phone}, `
Playing  An ad
Device   Pixel 7 (Smartphone, volume 55%)
Shuffle  off
`},
		{"paused ad", spotify.Status{Kind: "ad", Device: phone, Repeat: spotify.RepeatOff}, `
Paused   An ad
Device   Pixel 7 (Smartphone, volume 55%)
Shuffle  off
Repeat   off
`},
		{"something unnamed", spotify.Status{Playing: true, Kind: "unknown"}, "\nPlaying  Unknown\n"},
		{
			"names with control characters",
			spotify.Status{Playing: true, Item: &spotify.StatusItem{Kind: spotify.KindTrack, Name: "\x1b]0;title\x07Song\n", Artists: []string{"\tArtist"}}},
			`
Playing   ]0;title Song
Artist    Artist
Progress  0:00
`,
		},
		{"no name", spotify.Status{Playing: true, Item: &spotify.StatusItem{Kind: spotify.KindTrack}}, "\nPlaying   Unknown\nProgress  0:00\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// As when the output isn't a terminal.
			var b bytes.Buffer
			if err := writeStatus(&colorprofile.Writer{Forward: &b, Profile: colorprofile.NoTTY}, tt.status); err != nil {
				t.Fatal(err)
			}
			if got, want := b.String(), strings.TrimPrefix(tt.want, "\n"); got != want {
				t.Fatalf("status =\n%s\nwant\n%s", got, want)
			}
		})
	}
}

func TestWriteStatusJSON(t *testing.T) {
	tests := []struct {
		name   string
		status spotify.Status
		want   string
	}{
		{
			"song",
			spotify.Status{
				Playing: true, Kind: spotify.KindTrack, Progress: 61500 * time.Millisecond, Shuffle: true, Repeat: spotify.RepeatContext,
				Device:  &spotify.StatusDevice{ID: "phone", Name: "Pixel 7", Type: "Smartphone", Volume: 0, SupportsVolume: true},
				Context: &spotify.StatusContext{Type: "playlist", URI: "spotify:playlist:p"},
				Item: &spotify.StatusItem{
					Kind: spotify.KindTrack, URI: "spotify:track:t", Name: "Paranoid", Artists: []string{"Black Sabbath"},
					Album: "Paranoid", Duration: 168 * time.Second, Artwork: "https://i.scdn.co/image/300",
				},
			},
			`{"playing":true,"currently_playing_type":"track","progress_ms":61500,"shuffle":true,"repeat":"context",` +
				`"device":{"id":"phone","name":"Pixel 7","type":"Smartphone","volume_percent":0},` +
				`"context":{"type":"playlist","uri":"spotify:playlist:p"},` +
				`"item":{"type":"track","uri":"spotify:track:t","name":"Paranoid","artists":["Black Sabbath"],"album":"Paranoid","show":"","duration_ms":168000,"artwork_url":"https://i.scdn.co/image/300"}}`,
		},
		{
			"episode on a device without volume",
			spotify.Status{
				Kind: spotify.KindEpisode, Repeat: spotify.RepeatOff,
				Device: &spotify.StatusDevice{ID: "tv", Name: "TV", Type: "TV"},
				Item:   &spotify.StatusItem{Kind: spotify.KindEpisode, URI: "spotify:episode:e", Name: "E", Show: "The Daily", Duration: time.Hour},
			},
			`{"playing":false,"currently_playing_type":"episode","progress_ms":0,"shuffle":false,"repeat":"off",` +
				`"device":{"id":"tv","name":"TV","type":"TV","volume_percent":null},"context":null,` +
				`"item":{"type":"episode","uri":"spotify:episode:e","name":"E","artists":[],"album":"","show":"The Daily","duration_ms":3600000,"artwork_url":""}}`,
		},
		{
			"nothing plays",
			spotify.Status{},
			`{"playing":false,"currently_playing_type":"","progress_ms":0,"shuffle":false,"repeat":"","device":null,"context":null,"item":null}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b bytes.Buffer
			if err := writeStatusJSON(&b, tt.status); err != nil {
				t.Fatal(err)
			}
			var compact bytes.Buffer
			if err := json.Compact(&compact, b.Bytes()); err != nil {
				t.Fatalf("status is no JSON: %v\n%s", err, b.String())
			}
			if got := compact.String(); got != tt.want {
				t.Fatalf("status =\n%s\nwant\n%s", got, tt.want)
			}
			if !strings.HasSuffix(b.String(), "}\n") {
				t.Fatalf("status %q doesn't end with a new line", b.String())
			}
		})
	}
}

func TestClock(t *testing.T) {
	tests := map[time.Duration]string{
		0:                               "0:00",
		999 * time.Millisecond:          "0:00",
		59 * time.Second:                "0:59",
		3*time.Minute + 5*time.Second:   "3:05",
		59*time.Minute + 59*time.Second: "59:59",
		time.Hour:                       "1:00:00",
		10*time.Hour + 2*time.Minute + 3*time.Second: "10:02:03",
	}
	for d, want := range tests {
		if got := clock(d); got != want {
			t.Errorf("clock(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestProgressLine(t *testing.T) {
	tests := []struct {
		name             string
		played, duration time.Duration
		want             string
	}{
		{"start", 0, 40 * time.Second, "░░░░░░░░░░░░░░░░░░░░ (0:00 / 0:40)"},
		{"half a column", time.Second, 40 * time.Second, "░░░░░░░░░░░░░░░░░░░░ (0:01 / 0:40)"},
		{"a column", 2 * time.Second, 40 * time.Second, "█░░░░░░░░░░░░░░░░░░░ (0:02 / 0:40)"},
		{"half", 20 * time.Second, 40 * time.Second, "██████████░░░░░░░░░░ (0:20 / 0:40)"},
		// Full only at the end, as the player's bars.
		{"almost the end", 39 * time.Second, 40 * time.Second, "███████████████████░ (0:39 / 0:40)"},
		{"end", 40 * time.Second, 40 * time.Second, "████████████████████ (0:40 / 0:40)"},
		// Spotify can report a song further than its end, as it ends.
		{"past the end", 3 * time.Minute, 2 * time.Minute, "████████████████████ (2:00 / 2:00)"},
		{"before the start", -time.Second, 40 * time.Second, "░░░░░░░░░░░░░░░░░░░░ (0:00 / 0:40)"},
		{"hours", 3 * time.Hour, 10 * time.Hour, "██████░░░░░░░░░░░░░░ (3:00:00 / 10:00:00)"},
		{"no duration", 75 * time.Second, 0, "1:15"},
		{"no duration before the start", -time.Second, 0, "0:00"},
	}
	for _, tt := range tests {
		if got := ansi.Strip(progressLine(tt.played, tt.duration)); got != tt.want {
			t.Errorf("%s: progressLine(%v, %v) = %q, want %q", tt.name, tt.played, tt.duration, got, tt.want)
		}
	}
}

func TestWriteStatusColorsTheBarOnlyOnATerminal(t *testing.T) {
	status := spotify.Status{Playing: true, Progress: time.Minute, Item: &spotify.StatusItem{Kind: spotify.KindTrack, Name: "Song", Duration: 2 * time.Minute}}
	const (
		green     = "\x1b[38;2;29;185;84m"
		darkGreen = "\x1b[38;2;43;83;47m"
	)
	// TTY_FORCE makes the buffer a terminal for colorprofile.
	terminal := []string{"TERM=xterm-256color", "COLORTERM=truecolor", "TTY_FORCE=1"}
	tests := []struct {
		name   string
		env    []string
		colors bool
	}{
		{"terminal", terminal, true},
		{"NO_COLOR", append(terminal, "NO_COLOR=1"), false},
		// https://no-color.org: set to anything.
		{"NO_COLOR=yes", append(terminal, "NO_COLOR=yes"), false},
		{"NO_COLOR=0", append(terminal, "NO_COLOR=0"), false},
		{"NO_COLOR empty", append(terminal, "NO_COLOR="), true},
		{"NO_COLOR with CLICOLOR_FORCE", []string{"TERM=xterm-256color", "COLORTERM=truecolor", "CLICOLOR_FORCE=1", "NO_COLOR=1"}, false},
		{"not a terminal", []string{"TERM=xterm-256color", "COLORTERM=truecolor"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b bytes.Buffer
			if err := writeStatus(colorWriter(&b, tt.env), status); err != nil {
				t.Fatal(err)
			}
			got := b.String()
			colored := strings.Contains(got, green+"██████████") && strings.Contains(got, darkGreen+"░░░░░░░░░░")
			if colored != tt.colors || !tt.colors && strings.Contains(got, "\x1b[3") {
				t.Fatalf("status = %q, want colors: %v", got, tt.colors)
			}
			if want := "Progress  ██████████░░░░░░░░░░ (1:00 / 2:00)\n"; !strings.HasSuffix(ansi.Strip(got), want) {
				t.Fatalf("status = %q, want it to end with %q", ansi.Strip(got), want)
			}
		})
	}
}
