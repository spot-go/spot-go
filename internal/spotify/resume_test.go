package spotify

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakePlayer is the Web API of an account whose device has nothing loaded,
// as Soloist right after it became the device Spotify plays on: Spotify
// refuses to resume there, as "Restriction violated".
type fakePlayer struct {
	// loaded is true when the device has something to resume.
	loaded bool
	// resumeStatus and resumeMessage are what Spotify answers a resume
	// instead, when set.
	resumeStatus  int
	resumeMessage string
	// recent is the item recently played lists, as JSON, or empty for none,
	// and recentStatus fails the list.
	recent       string
	recentStatus int
	// contextStatus fails the plays of a context, and silent makes Spotify
	// take them and then play nothing, as for a playlist without the song.
	contextStatus int
	silent        bool
	// lag is how many asks of what plays Spotify answers with nothing after
	// a play, before it reports it.
	lag int
	// ad makes Spotify report an ad, with no item.
	ad bool
	// requests are the requests, as "GET recently-played?limit=1" or "PUT
	// play device=d {...}", and asks the asks of what plays.
	requests []string
	asks     int
	playing  bool
}

func (f *fakePlayer) client(t *testing.T) *Client {
	t.Helper()
	oldEvery := startEvery
	startEvery = time.Millisecond
	t.Cleanup(func() { startEvery = oldEvery })
	return testClient(f.roundTrip)
}

func (f *fakePlayer) roundTrip(r *http.Request) *http.Response {
	path := strings.TrimPrefix(r.URL.Path, "/v1/")
	switch {
	case r.Method == http.MethodGet && path == "me/player/recently-played":
		f.requests = append(f.requests, "GET recently-played?"+r.URL.RawQuery)
		if f.recentStatus != 0 {
			return jsonResponse(r, f.recentStatus, fmt.Sprintf(`{"error":{"status":%d,"message":"Internal error"}}`, f.recentStatus))
		}
		return jsonResponse(r, http.StatusOK, `{"items":[`+f.recent+`]}`)

	case r.Method == http.MethodGet && path == "me/player":
		f.asks++
		if f.ad {
			return jsonResponse(r, http.StatusOK, `{"is_playing":false,"device":{"id":"d"},"currently_playing_type":"ad","item":null}`)
		}
		if !f.playing || f.lag > 0 {
			if f.playing {
				f.lag--
			}
			return jsonResponse(r, http.StatusOK, `{"is_playing":false,"device":{"id":"d"},"item":null,"actions":{"disallows":{"resuming":true}}}`)
		}
		return jsonResponse(r, http.StatusOK, `{"is_playing":true,"device":{"id":"d"},"item":{"type":"track","uri":"spotify:track:t","name":"Mil Vezes"}}`)

	case r.Method == http.MethodPut && path == "me/player/play":
		body, _ := io.ReadAll(r.Body)
		request := "PUT play"
		if device := r.URL.Query().Get("device_id"); device != "" {
			request += " device=" + device
		}
		if b := strings.TrimSpace(string(body)); b != "" && b != "{}" {
			request += " " + b
		}
		f.requests = append(f.requests, request)

		var play struct {
			Context string   `json:"context_uri"`
			URIs    []string `json:"uris"`
		}
		_ = json.Unmarshal(body, &play)
		switch {
		case play.Context == "" && len(play.URIs) == 0 && f.resumeStatus != 0:
			return jsonResponse(r, f.resumeStatus, fmt.Sprintf(`{"error":{"status":%d,"message":%q}}`, f.resumeStatus, f.resumeMessage))
		case play.Context == "" && len(play.URIs) == 0 && !f.loaded:
			return jsonResponse(r, http.StatusForbidden, `{"error":{"status":403,"message":"Player command failed: Restriction violated","reason":"UNKNOWN"}}`)
		case play.Context != "" && f.contextStatus != 0:
			return jsonResponse(r, f.contextStatus, fmt.Sprintf(`{"error":{"status":%d,"message":"Not found"}}`, f.contextStatus))
		case play.Context != "" && f.silent:
			return jsonResponse(r, http.StatusNoContent, "")
		}
		f.playing = true
		return jsonResponse(r, http.StatusNoContent, "")
	}
	return jsonResponse(r, http.StatusNotFound, `{"error":{"status":404,"message":"unexpected request"}}`)
}

func recentJSON(track, album, contextType, contextURI string) string {
	context := "null"
	if contextURI != "" {
		context = fmt.Sprintf(`{"type":%q,"uri":%q}`, contextType, contextURI)
	}
	return fmt.Sprintf(`{"played_at":"2026-12-08T03:38:38.784Z","track":{"uri":%q,"name":"Mil Vezes","album":{"uri":%q}},"context":%s}`, track, album, context)
}

func TestResumePlaybackWithNothingLoadedPlaysWhatPlayedLast(t *testing.T) {
	const (
		playlist = "spotify:playlist:4Ij1R0C84D7wsZYaxXecDe"
		track    = "spotify:track:4PKS0P67iuPUchqCbXhnwL"
		album    = "spotify:album:a"
		liked    = "spotify:user:u:collection"
	)
	from := func(context string) string {
		return fmt.Sprintf(`PUT play device=d {"context_uri":%q,"offset":{"uri":%q}}`, context, track)
	}
	alone := fmt.Sprintf(`PUT play device=d {"uris":[%q]}`, track)

	for _, tt := range []struct {
		name string
		f    fakePlayer
		want []string
		// asks is how many times it asks Spotify what plays, once it
		// played.
		asks int
	}{
		{"from its playlist", fakePlayer{recent: recentJSON(track, album, "playlist", playlist)}, []string{from(playlist)}, 1},
		{
			"from its playlist, which Spotify reports late", fakePlayer{recent: recentJSON(track, album, "playlist", playlist), lag: 3},
			[]string{from(playlist)}, 4,
		},
		{
			"alone when its playlist doesn't play it", fakePlayer{recent: recentJSON(track, album, "playlist", playlist), silent: true},
			[]string{from(playlist), alone}, startPolls,
		},
		{
			"alone when Spotify refuses its playlist", fakePlayer{recent: recentJSON(track, album, "playlist", playlist), contextStatus: http.StatusNotFound},
			[]string{from(playlist), alone}, 0,
		},
		{
			"from its album, which has it for sure", fakePlayer{recent: recentJSON(track, album, "album", album), lag: 1000},
			[]string{from(album)}, 0,
		},
		{"from another album", fakePlayer{recent: recentJSON(track, album, "album", "spotify:album:b")}, []string{from("spotify:album:b")}, 1},
		{"from Liked Songs", fakePlayer{recent: recentJSON(track, album, "collection", liked)}, []string{from(liked)}, 1},
		{
			"alone when Liked Songs refuses to start from the song", fakePlayer{recent: recentJSON(track, album, "collection", liked), contextStatus: http.StatusBadRequest},
			[]string{from(liked), alone}, 0,
		},
		{"alone when it played alone", fakePlayer{recent: recentJSON(track, album, "", "")}, []string{alone}, 0},
		{"alone when it played from an artist", fakePlayer{recent: recentJSON(track, album, "artist", "spotify:artist:a")}, []string{alone}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := tt.f

			if err := f.client(t).ResumePlayback(context.Background(), "d"); err != nil {
				t.Fatal(err)
			}

			want := append([]string{"PUT play device=d", "GET recently-played?limit=1"}, tt.want...)
			if !slices.Equal(f.requests, want) {
				t.Errorf("requests =\n%s\nwant\n%s", strings.Join(f.requests, "\n"), strings.Join(want, "\n"))
			}
			// It first makes sure nothing is loaded.
			if f.asks != 1+tt.asks {
				t.Errorf("asked what plays %d times, want %d", f.asks, 1+tt.asks)
			}
		})
	}
}

func TestResumePlaybackFails(t *testing.T) {
	for _, tt := range []struct {
		name string
		f    fakePlayer
		want string
		// last is true when it asks what played last.
		last bool
	}{
		{
			"for another reason", fakePlayer{resumeStatus: http.StatusForbidden, resumeMessage: "Player command failed: Premium required"},
			"Player command failed: Premium required", false,
		},
		{
			"on no device", fakePlayer{resumeStatus: http.StatusNotFound, resumeMessage: "Player command failed: No active device found"},
			"Player command failed: No active device found", false,
		},
		{
			// As a resume of what started playing elsewhere a moment
			// before.
			"with something loaded", fakePlayer{resumeStatus: http.StatusForbidden, resumeMessage: "Player command failed: Restriction violated", playing: true},
			"Player command failed: Restriction violated", false,
		},
		{
			"on an ad", fakePlayer{resumeStatus: http.StatusForbidden, resumeMessage: "Player command failed: Restriction violated", ad: true},
			"Player command failed: Restriction violated", false,
		},
		{"with nothing played lately", fakePlayer{}, ErrNothingToResume.Error(), true},
		{"to tell what played last", fakePlayer{recentStatus: http.StatusInternalServerError}, "Internal error", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := tt.f

			err := f.client(t).ResumePlayback(context.Background(), "")

			if err == nil || err.Error() != tt.want {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
			asked := slices.ContainsFunc(f.requests, func(r string) bool { return strings.HasPrefix(r, "GET recently-played") })
			if asked != tt.last {
				t.Errorf("requests = %q, asked what played last: %t, want %t", f.requests, asked, tt.last)
			}
			if slices.ContainsFunc(f.requests, func(r string) bool { return strings.HasPrefix(r, "PUT play device=") || strings.Contains(r, "{") }) {
				t.Errorf("requests = %q, want no play but the resume", f.requests)
			}
		})
	}
}
