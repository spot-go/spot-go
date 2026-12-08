package spotify

import (
	"context"
	"net/http"
	"reflect"
	"testing"
	"time"
)

func TestStatus(t *testing.T) {
	phone := &StatusDevice{ID: "phone", Name: "Pixel 7", Type: "Smartphone", Volume: 55, SupportsVolume: true}
	tests := []struct {
		name   string
		status int
		body   string
		want   Status
		err    bool
	}{
		{
			"song",
			http.StatusOK,
			`{"is_playing":true,"progress_ms":60000,"shuffle_state":true,"repeat_state":"context","currently_playing_type":"track",
			"device":{"id":"phone","name":"Pixel 7","type":"Smartphone","volume_percent":55,"supports_volume":true},
			"context":{"type":"playlist","uri":"spotify:playlist:p"},
			"item":{"type":"track","uri":"spotify:track:t","name":"Paranoid","duration_ms":168000,"artists":[{"name":"Black Sabbath"},{"name":"Ozzy"}],
			"album":{"name":"Paranoid","images":[{"url":"https://i.scdn.co/image/640","width":640},{"url":"https://i.scdn.co/image/300","width":300}]}}}`,
			Status{
				Playing: true, Progress: time.Minute, Shuffle: true, Repeat: RepeatContext, Kind: KindTrack,
				Device:  phone,
				Context: &StatusContext{Type: "playlist", URI: "spotify:playlist:p"},
				Item: &StatusItem{
					Kind: KindTrack, URI: "spotify:track:t", Name: "Paranoid", Artists: []string{"Black Sabbath", "Ozzy"},
					Album: "Paranoid", Duration: 168 * time.Second, Artwork: "https://i.scdn.co/image/300",
				},
			},
			false,
		},
		{
			"paused episode",
			http.StatusOK,
			`{"is_playing":false,"progress_ms":1000,"repeat_state":"off","currently_playing_type":"episode",
			"device":{"id":"tv","name":"TV","type":"TV","volume_percent":40,"supports_volume":false},"context":null,
			"item":{"type":"episode","uri":"spotify:episode:e","name":"E","duration_ms":3600000,"images":[],
			"show":{"uri":"spotify:show:s","name":"The Daily","images":[{"url":"https://i.scdn.co/image/show","width":300}]}}}`,
			Status{
				Progress: time.Second, Repeat: RepeatOff, Kind: KindEpisode,
				Device: &StatusDevice{ID: "tv", Name: "TV", Type: "TV"},
				Item: &StatusItem{
					Kind: KindEpisode, URI: "spotify:episode:e", Name: "E", Artists: []string{},
					Show: "The Daily", Duration: time.Hour, Artwork: "https://i.scdn.co/image/show",
				},
			},
			false,
		},
		{
			"ad",
			http.StatusOK,
			`{"is_playing":true,"currently_playing_type":"ad","device":{"id":"phone","name":"Pixel 7","type":"Smartphone","volume_percent":55,"supports_volume":true},"item":null}`,
			Status{Playing: true, Kind: "ad", Device: phone},
			false,
		},
		{
			"item without its type",
			http.StatusOK,
			`{"is_playing":true,"currently_playing_type":"track","item":{"uri":"spotify:track:t","name":"Song"}}`,
			Status{Playing: true, Kind: KindTrack, Item: &StatusItem{Kind: KindTrack, URI: "spotify:track:t", Name: "Song", Artists: []string{}}},
			false,
		},
		{
			"empty context",
			http.StatusOK,
			`{"is_playing":false,"context":{"type":"","uri":""},"device":{"id":"phone","name":"Pixel 7","type":"Smartphone","volume_percent":55,"supports_volume":true}}`,
			Status{Device: phone},
			false,
		},
		{"nothing plays", http.StatusNoContent, ``, Status{}, false},
		{"error", http.StatusUnauthorized, `{"error":{"status":401,"message":"The access token expired"}}`, Status{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := testClient(func(r *http.Request) *http.Response {
				if r.Method != http.MethodGet || r.URL.Path != "/v1/me/player" || r.URL.Query().Get("additional_types") != "episode" {
					return jsonResponse(r, http.StatusNotFound, `{"error":{"status":404,"message":"not found"}}`)
				}
				return jsonResponse(r, tt.status, tt.body)
			})

			got, err := c.Status(context.Background())

			if !reflect.DeepEqual(got, tt.want) || (err != nil) != tt.err {
				t.Fatalf("Status = %+v, %v\nwant %+v, error %v", got, err, tt.want, tt.err)
			}
		})
	}
}

func TestStatusQueue(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   StatusQueue
		err    bool
	}{
		{
			"songs and an episode",
			http.StatusOK,
			`{"currently_playing":{"type":"track","uri":"spotify:track:t","name":"Paranoid","duration_ms":168000,"artists":[{"name":"Black Sabbath"}]},
			"queue":[
				{"type":"track","uri":"spotify:track:i","name":"Iron Man","duration_ms":356000,"artists":[{"name":"Black Sabbath"},{"name":"Ozzy"}],
				"album":{"name":"Paranoid","images":[{"url":"https://i.scdn.co/image/640","width":640},{"url":"https://i.scdn.co/image/300","width":300}]}},
				null,
				{"type":"track","uri":"","name":"No URI"},
				{"type":"episode","uri":"spotify:episode:e","name":"E","duration_ms":3600000,"images":[],
				"show":{"uri":"spotify:show:s","name":"The Daily","images":[{"url":"https://i.scdn.co/image/show","width":300}]}}
			]}`,
			StatusQueue{
				Playing: "spotify:track:t",
				Items: []StatusItem{
					{
						Kind: KindTrack, URI: "spotify:track:i", Name: "Iron Man", Artists: []string{"Black Sabbath", "Ozzy"},
						Album: "Paranoid", Duration: 356 * time.Second, Artwork: "https://i.scdn.co/image/300",
					},
					{
						Kind: KindEpisode, URI: "spotify:episode:e", Name: "E", Artists: []string{},
						Show: "The Daily", Duration: time.Hour, Artwork: "https://i.scdn.co/image/show",
					},
				},
			},
			false,
		},
		{
			"items without their type",
			http.StatusOK,
			`{"currently_playing":null,"queue":[{"uri":"spotify:track:t","name":"Song"},{"uri":"spotify:episode:e","name":"E","show":{"name":"The Daily"}}]}`,
			StatusQueue{Items: []StatusItem{
				{Kind: KindTrack, URI: "spotify:track:t", Name: "Song", Artists: []string{}},
				{Kind: KindEpisode, URI: "spotify:episode:e", Name: "E", Artists: []string{}, Show: "The Daily"},
			}},
			false,
		},
		{"nothing plays", http.StatusOK, `{"currently_playing":null,"queue":[]}`, StatusQueue{}, false},
		{"no content", http.StatusNoContent, ``, StatusQueue{}, false},
		{"error", http.StatusUnauthorized, `{"error":{"status":401,"message":"The access token expired"}}`, StatusQueue{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := testClient(func(r *http.Request) *http.Response {
				if r.Method != http.MethodGet || r.URL.Path != "/v1/me/player/queue" {
					return jsonResponse(r, http.StatusNotFound, `{"error":{"status":404,"message":"not found"}}`)
				}
				return jsonResponse(r, tt.status, tt.body)
			})

			got, err := c.StatusQueue(context.Background())

			if !reflect.DeepEqual(got, tt.want) || (err != nil) != tt.err {
				t.Fatalf("StatusQueue = %+v, %v\nwant %+v, error %v", got, err, tt.want, tt.err)
			}
		})
	}
}
