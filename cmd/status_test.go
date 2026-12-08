package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/spot-go/spot-go/internal/soloist"
	"github.com/spot-go/spot-go/internal/spotify"
	libspotify "github.com/zmb3/spotify/v2"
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
			if err := writeStatusJSON(&b, tt.status, nil); err != nil {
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

func TestWriteQueue(t *testing.T) {
	song := func(name string, seconds int, artists ...string) spotify.StatusItem {
		return spotify.StatusItem{Kind: spotify.KindTrack, URI: libspotify.URI("spotify:track:" + name), Name: name, Artists: artists, Duration: time.Duration(seconds) * time.Second}
	}
	sabbath := []spotify.StatusItem{
		song("Iron Man", 356, "Black Sabbath"),
		song("War Pigs / Luke's Wall", 477, "Black Sabbath"),
		song("Under Pressure", 248, "Queen", "David Bowie"),
		{Kind: spotify.KindEpisode, URI: "spotify:episode:e", Name: "The Episode", Show: "The Daily", Duration: time.Hour + 2*time.Minute + 3*time.Second},
	}
	var twelve []spotify.StatusItem
	for i := range 12 {
		twelve = append(twelve, song(fmt.Sprintf("Song %d", i+1), 60+i, "Band"))
	}
	tests := []struct {
		name  string
		queue []spotify.StatusItem
		width int
		want  string
	}{
		{"songs and an episode", sabbath, 0, `
Queue
1  Iron Man                Black Sabbath          5:56
2  War Pigs / Luke's Wall  Black Sabbath          7:57
3  Under Pressure          Queen, David Bowie     4:08
4  The Episode             The Daily           1:02:03
`},
		// 1 + 2 + 22 + 2 + 18 + 2 + 7 = 54 columns.
		{"fits the terminal", sabbath, 54, `
Queue
1  Iron Man                Black Sabbath          5:56
2  War Pigs / Luke's Wall  Black Sabbath          7:57
3  Under Pressure          Queen, David Bowie     4:08
4  The Episode             The Daily           1:02:03
`},
		// 2 columns less for the artists, as the names need their 3/5 of
		// the 38 columns left.
		{"shortens the artists", sabbath, 52, `
Queue
1  Iron Man                Black Sabbath        5:56
2  War Pigs / Luke's Wall  Black Sabbath        7:57
3  Under Pressure          Queen, David Bo…     4:08
4  The Episode             The Daily         1:02:03
`},
		// The names take 15 columns, 3/5 of the 26 left, and the artists
		// 11.
		{"shortens both", sabbath, 40, `
Queue
1  Iron Man         Black Sabb…     5:56
2  War Pigs / Luk…  Black Sabb…     7:57
3  Under Pressure   Queen, Dav…     4:08
4  The Episode      The Daily    1:02:03
`},
		// The names and the artists take 8 columns at least.
		{"narrow terminal", sabbath[:2], 10, `
Queue
1  Iron Man  Black S…  5:56
2  War Pig…  Black S…  7:57
`},
		{"numbers aligned", twelve[8:], 0, `
Queue
1  Song 9   Band  1:08
2  Song 10  Band  1:09
3  Song 11  Band  1:10
4  Song 12  Band  1:11
`},
		{"local files without artists nor duration", []spotify.StatusItem{{Kind: spotify.KindTrack, URI: "spotify:local:::Demo:0", Name: "Demo", Artists: []string{}}}, 0, `
Queue
1  Demo
`},
		{
			"names with control characters",
			[]spotify.StatusItem{
				{Kind: spotify.KindTrack, Name: "\x1b]0;title\x07Song\n", Artists: []string{"\tArtist"}, Duration: time.Minute},
				{Kind: spotify.KindTrack, Artists: []string{"Nobody"}},
			},
			0,
			`
Queue
1  ]0;title Song  Artist  1:00
2  Unknown        Nobody
`,
		},
		// Each takes 2 columns: the names take 10, as 4 and … take 9.
		{"wide characters", []spotify.StatusItem{song("東京の夜と朝と", 200, "椎名林檎")}, 29, `
Queue
1  東京の夜…   椎名林檎  3:20
`},
		{"nothing next", []spotify.StatusItem{}, 0, "\nNothing plays next\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b bytes.Buffer
			if err := writeQueue(&b, tt.queue, tt.width); err != nil {
				t.Fatal(err)
			}
			if got := b.String(); got != tt.want {
				t.Fatalf("queue =\n%s\nwant\n%s", got, tt.want)
			}
			if tt.width >= 40 {
				for line := range strings.Lines(b.String()) {
					if w := ansi.StringWidth(strings.TrimSuffix(line, "\n")); w > tt.width {
						t.Errorf("%q takes %d columns, more than %d", line, w, tt.width)
					}
				}
			}
		})
	}
}

func TestWriteStatusJSONWithQueue(t *testing.T) {
	status := spotify.Status{Playing: true, Kind: spotify.KindTrack, Repeat: spotify.RepeatOff}
	const statusJSON = `{"playing":true,"currently_playing_type":"track","progress_ms":0,"shuffle":false,"repeat":"off","device":null,"context":null,"item":null`
	tests := []struct {
		name  string
		queue []spotify.StatusItem
		want  string
	}{
		{"without --queue", nil, statusJSON + `}`},
		{"nothing next", []spotify.StatusItem{}, statusJSON + `,"queue":[]}`},
		{
			"a song and an episode",
			[]spotify.StatusItem{
				{Kind: spotify.KindTrack, URI: "spotify:track:t", Name: "Iron Man", Artists: []string{"Black Sabbath"}, Album: "Paranoid", Duration: 356 * time.Second, Artwork: "https://i.scdn.co/image/300"},
				{Kind: spotify.KindEpisode, URI: "spotify:episode:e", Name: "E", Show: "The Daily", Duration: time.Hour},
			},
			statusJSON + `,"queue":[` +
				`{"type":"track","uri":"spotify:track:t","name":"Iron Man","artists":["Black Sabbath"],"album":"Paranoid","show":"","duration_ms":356000,"artwork_url":"https://i.scdn.co/image/300"},` +
				`{"type":"episode","uri":"spotify:episode:e","name":"E","artists":[],"album":"","show":"The Daily","duration_ms":3600000,"artwork_url":""}]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b bytes.Buffer
			if err := writeStatusJSON(&b, status, tt.queue); err != nil {
				t.Fatal(err)
			}
			var compact bytes.Buffer
			if err := json.Compact(&compact, b.Bytes()); err != nil {
				t.Fatalf("status is no JSON: %v\n%s", err, b.String())
			}
			if got := compact.String(); got != tt.want {
				t.Fatalf("status =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

// fakeQueueAPI is the Spotify Web API, for GET /me/player and
// /me/player/queue. Each ask gets the next of its answers, or the last one
// once none is left: a song, by its URI, or an HTTP status, for an error.
type fakeQueueAPI struct {
	mu sync.Mutex
	// players and queues are what plays now, as GET /me/player and
	// /me/player/queue answer, and next what plays next, as the queue
	// answers, by its number. Either can be an HTTP status instead.
	players, queues []string
	next            int
	// together makes each ask what plays wait for an ask what plays next,
	// as the command asks both at once.
	together chan struct{}
	asks     []string
}

func (f *fakeQueueAPI) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	path := strings.TrimPrefix(r.URL.Path, "/v1/")
	f.asks = append(f.asks, path)
	answer := func(answers []string) string {
		n := 0
		for _, a := range f.asks {
			if a == path {
				n++
			}
		}
		if len(answers) == 0 {
			return strconv.Itoa(http.StatusNotFound)
		}
		return answers[min(n, len(answers))-1]
	}
	var player, queue string
	switch path {
	case "me/player":
		player = answer(f.players)
	case "me/player/queue":
		queue = answer(f.queues)
	}
	f.mu.Unlock()

	song := func(uri string) string {
		return fmt.Sprintf(`{"type":"track","uri":%q,"name":%q,"duration_ms":60000,"artists":[{"name":"Band"}]}`, uri, strings.TrimPrefix(uri, "spotify:track:"))
	}
	switch {
	case path == "me/player" && f.together != nil:
		select {
		case <-f.together:
		case <-time.After(5 * time.Second):
			// Not a status the client asks again for.
			return playbackError(r, http.StatusConflict, "asked what plays next only once Spotify answered what plays"), nil
		}
		fallthrough
	case path == "me/player":
		if status, err := strconv.Atoi(player); err == nil {
			return playbackError(r, status, http.StatusText(status)), nil
		}
		return playbackResponse(r, http.StatusOK, `{"is_playing":true,"currently_playing_type":"track","item":`+song(player)+`}`), nil
	case path == "me/player/queue":
		if f.together != nil {
			f.together <- struct{}{}
		}
		if status, err := strconv.Atoi(queue); err == nil {
			return playbackError(r, status, http.StatusText(status)), nil
		}
		next := make([]string, f.next)
		for i := range next {
			next[i] = song(fmt.Sprintf("spotify:track:n%d", i+1))
		}
		return playbackResponse(r, http.StatusOK, `{"currently_playing":`+song(queue)+`,"queue":[`+strings.Join(next, ",")+`]}`), nil
	}
	return playbackError(r, http.StatusNotFound, "unexpected "+path), nil
}

func TestReadStatus(t *testing.T) {
	old := queueAgainAfter
	queueAgainAfter = time.Millisecond
	t.Cleanup(func() { queueAgainAfter = old })

	tests := []struct {
		name            string
		players, queues []string
		next            int
		queue           bool
		// want is the song status shows, and wantNext how many play next,
		// from n<wantFrom>. wantAsks is how many times it asks what plays.
		want      string
		wantNext  int
		wantFrom  int
		wantAsks  int
		wantErr   string
		wantQueue bool
	}{
		{"without --queue", []string{"spotify:track:a"}, nil, 3, false, "spotify:track:a", 0, 1, 1, "", false},
		{"queue", []string{"spotify:track:a"}, []string{"spotify:track:a"}, 3, true, "spotify:track:a", 3, 1, 1, "", true},
		{"nothing next", []string{"spotify:track:a"}, []string{"spotify:track:a"}, 0, true, "spotify:track:a", 0, 1, 1, "", true},
		{"20 at most", []string{"spotify:track:a"}, []string{"spotify:track:a"}, 25, true, "spotify:track:a", 20, 1, 1, "", true},
		// As when the song changed between the answers.
		{"asks again", []string{"spotify:track:b"}, []string{"spotify:track:a", "spotify:track:b"}, 3, true, "spotify:track:b", 3, 1, 2, "", true},
		{"asks again once", []string{"spotify:track:b", "spotify:track:c"}, []string{"spotify:track:a", "spotify:track:b"}, 3, true, "spotify:track:c", 3, 1, 2, "", true},
		{"keeps the first answers", []string{"spotify:track:b", "500"}, []string{"spotify:track:a"}, 3, true, "spotify:track:b", 3, 1, 2, "", true},
		// As when the queue is from before the song changed, twice.
		{"leaves out what plays now", []string{"spotify:track:n1"}, []string{"spotify:track:a"}, 3, true, "spotify:track:n1", 2, 2, 2, "", true},
		// Repeating the song, Spotify plays it next too.
		{"what plays now plays next", []string{"spotify:track:n1"}, []string{"spotify:track:n1"}, 3, true, "spotify:track:n1", 3, 1, 1, "", true},
		{"fails to ask what plays", []string{"404"}, []string{"spotify:track:a"}, 3, true, "", 0, 1, 1, "fail to ask Spotify what plays: Not Found", false},
		{"fails to ask what plays next", []string{"spotify:track:a"}, []string{"403"}, 3, true, "spotify:track:a", 0, 1, 1, "fail to ask Spotify what plays next: Forbidden", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := &fakeQueueAPI{players: tt.players, queues: tt.queues, next: tt.next}
			if tt.queue {
				api.together = make(chan struct{}, 1)
			}
			client := spotify.NewClient(&http.Client{Transport: api})

			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			status, next, err := readStatus(ctx, client, tt.queue)
			switch {
			case tt.wantErr != "":
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("readStatus() = %v, want %s", err, tt.wantErr)
				}
				if errors.Is(err, errAskNext) != (tt.want != "") {
					t.Errorf("readStatus() = %v, which is errAskNext: %t, want %t", err, errors.Is(err, errAskNext), tt.want != "")
				}
			case err != nil:
				t.Fatal(err)
			}
			if tt.want == "" {
				return
			}
			if status.Item == nil || string(status.Item.URI) != tt.want {
				t.Errorf("readStatus() shows %+v, want %s", status.Item, tt.want)
			}
			if (next != nil) != tt.wantQueue || len(next) != tt.wantNext {
				t.Errorf("readStatus() shows %d next (nil: %t), want %d (nil: %t)", len(next), next == nil, tt.wantNext, !tt.wantQueue)
			}
			for i, item := range next {
				if want := fmt.Sprintf("spotify:track:n%d", tt.wantFrom+i); string(item.URI) != want {
					t.Errorf("next %d is %s, want %s", i+1, item.URI, want)
				}
			}
			asks := 0
			for _, a := range api.asks {
				if a == "me/player" {
					asks++
				}
			}
			if asks != tt.wantAsks || (tt.queue && len(api.asks) != 2*asks) || (!tt.queue && len(api.asks) != asks) {
				t.Errorf("readStatus() asked %v, want what plays %d times, and what plays next as many with --queue", api.asks, tt.wantAsks)
			}
		})
	}
}

func TestStatusShowsTheQueue(t *testing.T) {
	iron := `{"type":"track","uri":"spotify:track:i","name":"Iron Man","duration_ms":356000,"artists":[{"name":"Black Sabbath"}],"album":{"name":"Paranoid","images":[]}}`
	episode := `{"type":"episode","uri":"spotify:episode:e","name":"The Episode","duration_ms":3600000,"images":[],"show":{"name":"The Daily","images":[]}}`
	tests := []struct {
		name string
		args []string
		api  *fakeWebAPI
		want string
	}{
		{"text", []string{"status", "--queue"}, &fakeWebAPI{device: "phone", playing: true, loaded: true, next: []string{iron, "null", episode}}, `Playing   Paranoid
Artist    Black Sabbath
Album     Paranoid
Progress  ███████░░░░░░░░░░░░░ (1:00 / 2:48)
Device    Pixel 7 (Smartphone, volume 55%)
Shuffle   off
Repeat    off

Queue
1  Iron Man     Black Sabbath     5:56
2  The Episode  The Daily      1:00:00
`},
		{"nothing plays", []string{"status", "--queue"}, &fakeWebAPI{}, "Nothing is playing\n\nNothing plays next\n"},
		{"JSON", []string{"status", "--queue", "--json"}, &fakeWebAPI{device: "phone", playing: true, loaded: true, next: []string{iron}}, `{
  "playing": true,
  "currently_playing_type": "track",
  "progress_ms": 60000,
  "shuffle": false,
  "repeat": "off",
  "device": {
    "id": "phone",
    "name": "Pixel 7",
    "type": "Smartphone",
    "volume_percent": 55
  },
  "context": null,
  "item": {
    "type": "track",
    "uri": "spotify:track:t",
    "name": "Paranoid",
    "artists": [
      "Black Sabbath"
    ],
    "album": "Paranoid",
    "show": "",
    "duration_ms": 168000,
    "artwork_url": ""
  },
  "queue": [
    {
      "type": "track",
      "uri": "spotify:track:i",
      "name": "Iron Man",
      "artists": [
        "Black Sabbath"
      ],
      "album": "Paranoid",
      "show": "",
      "duration_ms": 356000,
      "artwork_url": ""
    }
  ]
}
`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := fakePlayback(t, ownState(true, soloist.Playing), tt.api)

			out, errOut, err := executeSplit(t, tt.args...)
			if err != nil || errOut != "" {
				t.Fatalf("spot-go %s = %v, wrote %q to standard error", strings.Join(tt.args, " "), err, errOut)
			}
			if out != tt.want {
				t.Errorf("spot-go %s wrote\n%s\nwant\n%s", strings.Join(tt.args, " "), out, tt.want)
			}
			if h.logins != 1 || len(h.own.calls) != 0 || len(tt.api.sent()) != 0 {
				t.Errorf("spot-go %s logged in %d times, did %v to Soloist and sent %v, want only a login", strings.Join(tt.args, " "), h.logins, h.own.calls, tt.api.sent())
			}
		})
	}

	// Without what plays next, it shows what plays, but as JSON, and fails.
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"status", "--queue"}, "Playing   Paranoid\n"},
		{[]string{"status", "--queue", "--json"}, ""},
	} {
		api := &fakeWebAPI{device: "phone", playing: true, loaded: true, queueStatus: http.StatusForbidden}
		fakePlayback(t, ownState(true, soloist.Playing), api)
		out, _, err := executeSplit(t, tt.args...)
		if err == nil || err.Error() != "fail to ask Spotify what plays next: Forbidden" || !strings.HasPrefix(out, tt.want) || tt.want == "" && out != "" || strings.Contains(out, "Queue") {
			t.Errorf("spot-go %s = %v, wrote\n%s\nwant it to fail, and to start with %q", strings.Join(tt.args, " "), err, out, tt.want)
		}
	}

	// Without --queue, it doesn't ask what plays next.
	api := &fakeWebAPI{device: "phone", playing: true, loaded: true}
	fakePlayback(t, ownState(true, soloist.Playing), api)
	out, _, err := executeSplit(t, "status", "--json")
	if err != nil || strings.Contains(out, "queue") || slices.Contains(api.requests, "GET me/player/queue") {
		t.Fatalf("spot-go status --json = %v, asked %v and wrote\n%s\nwant no queue", err, api.requests, out)
	}
}
