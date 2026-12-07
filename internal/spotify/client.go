package spotify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/zmb3/spotify/v2"
)

const (
	maxItemsPerPage = 50
	apiBaseURL      = "https://api.spotify.com/v1/"
	maxRetries      = 3
	maxRetryAfter   = 10 * time.Second
	// maxDrained is how much of the body of an answer spot-go doesn't need
	// it reads before closing it.
	maxDrained = 4 << 10

	playableFields     = "type,name,uri,duration_ms,is_playable,artists(name),show(name)"
	playlistItemFields = "total,items(is_local,item(" + playableFields + "),track(" + playableFields + "))"
)

type (
	Client struct {
		*spotify.Client
		httpClient *http.Client
		baseURL    string
	}

	PlaylistItem struct {
		Position int
		Name     string
		Artists  []string
		Duration time.Duration
		URI      spotify.URI
		IsLocal  bool
		Playable bool
	}

	PlaylistItemsPage struct {
		Items []PlaylistItem
		Next  int
		Total int
		Last  bool
	}

	PlayedContext struct {
		URI spotify.URI
		At  time.Time
	}

	playlistItemsResponse struct {
		Total int `json:"total"`
		Items []struct {
			IsLocal bool      `json:"is_local"`
			Item    *playable `json:"item"`
			Track   *playable `json:"track"`
		} `json:"items"`
	}

	playable struct {
		Type       string      `json:"type"`
		Name       string      `json:"name"`
		URI        spotify.URI `json:"uri"`
		DurationMs int         `json:"duration_ms"`
		IsPlayable *bool       `json:"is_playable"`
		IsLocal    bool        `json:"is_local"`
		Artists    []named     `json:"artists"`
		Show       *named      `json:"show"`
	}

	savedTracksResponse struct {
		Total int `json:"total"`
		Items []struct {
			Track *playable `json:"track"`
		} `json:"items"`
	}

	named struct {
		Name string `json:"name"`
	}

	recentlyPlayedResponse struct {
		Items []struct {
			PlayedAt time.Time        `json:"played_at"`
			Context  *playbackContext `json:"context"`
		} `json:"items"`
	}

	NowPlaying struct {
		Playing bool
		Context spotify.URI
		Item    spotify.URI
		Name    string
		Artist  string
		// Artwork is the URL of the cover of Item: see Playback.Artwork.
		Artwork        string
		Progress       time.Duration
		Duration       time.Duration
		PausedItem     spotify.URI
		PausedProgress time.Duration
		Device         spotify.ID
		DeviceName     string
		// DeviceRestricted is true when Device takes no commands from the
		// Web API.
		DeviceRestricted bool
		Volume           int
		SupportsVolume   bool
		Shuffle          bool
		Repeat           Repeat
	}

	Playback struct {
		Playing    bool
		Device     spotify.ID
		DeviceName string
		Item       spotify.URI
		Name       string
		Artist     string
		// Artwork is the URL of the cover of Item: its album for a song, or
		// the episode's image, or else its show's. It is empty when Spotify
		// has none, as for a local file.
		Artwork        string
		Progress       time.Duration
		Duration       time.Duration
		Volume         int
		SupportsVolume bool
		Shuffle        bool
		Repeat         Repeat
	}

	// Repeat is the repeat mode of the playback: RepeatOff, RepeatContext
	// or RepeatTrack. It is empty when Spotify doesn't say.
	Repeat string

	playerResponse struct {
		IsPlaying    bool             `json:"is_playing"`
		ProgressMs   int              `json:"progress_ms"`
		ShuffleState bool             `json:"shuffle_state"`
		RepeatState  Repeat           `json:"repeat_state"`
		Context      *playbackContext `json:"context"`
		Device       *struct {
			ID             spotify.ID `json:"id"`
			Name           string     `json:"name"`
			Type           string     `json:"type"`
			VolumePercent  *int       `json:"volume_percent"`
			SupportsVolume *bool      `json:"supports_volume"`
			IsRestricted   bool       `json:"is_restricted"`
		} `json:"device"`
		// CurrentlyPlayingType is track, episode, ad or unknown.
		CurrentlyPlayingType string      `json:"currently_playing_type"`
		Item                 *playerItem `json:"item"`
	}

	playerItem struct {
		// Type is track or episode.
		Type       string      `json:"type"`
		URI        spotify.URI `json:"uri"`
		Name       string      `json:"name"`
		DurationMs int         `json:"duration_ms"`
		Artists    []named     `json:"artists"`
		Album      *struct {
			Name   string  `json:"name"`
			Images []image `json:"images"`
		} `json:"album"`
		// Images are those of an episode.
		Images []image `json:"images"`
		Show   *struct {
			URI    spotify.URI `json:"uri"`
			Name   string      `json:"name"`
			Images []image     `json:"images"`
		} `json:"show"`
	}

	image struct {
		URL   string `json:"url"`
		Width int    `json:"width"`
	}

	playbackContext struct {
		Type string      `json:"type"`
		URI  spotify.URI `json:"uri"`
	}
)

const (
	cacheKeyAllCurrentUsersPlaylists = "AllCurrentUsersPlaylists"
)

// artworkWidth is how wide, in pixels, the cover of what plays should be at
// least: Spotify gives a cover in a few sizes, usually 640, 300 and 64
// pixels wide, and Now Playing shows it at up to about 150 points.
const artworkWidth = 300

const (
	// RepeatOff plays the context once.
	RepeatOff Repeat = "off"
	// RepeatContext plays the context, such as a playlist or an album,
	// again from the start when it ends.
	RepeatContext Repeat = "context"
	// RepeatTrack plays the same song or episode again.
	RepeatTrack Repeat = "track"
)

func NewClient(httpClient *http.Client) *Client {
	return &Client{
		Client:     spotify.New(httpClient),
		httpClient: httpClient,
		baseURL:    apiBaseURL,
	}
}

func (c Client) AllCurrentUsersPlaylists(ctx context.Context) ([]spotify.SimplePlaylist, error) {
	return cacheMapGet(cacheKeyAllCurrentUsersPlaylists,
		func() ([]spotify.SimplePlaylist, error) {
			res := make([]spotify.SimplePlaylist, 0)
			seen := make(map[spotify.ID]bool)
			for offset := 0; ; offset += maxItemsPerPage {
				page, err := c.CurrentUsersPlaylists(
					ctx,
					spotify.Limit(maxItemsPerPage),
					spotify.Offset(offset),
				)
				if err != nil {
					return res, err
				}
				for _, pl := range page.Playlists {
					if !seen[pl.ID] {
						seen[pl.ID] = true
						res = append(res, pl)
					}
				}
				if page.Next == "" || offset+maxItemsPerPage >= int(page.Total) {
					return res, nil
				}
			}
		},
	)
}

func (c Client) PlaylistItemsPage(ctx context.Context, playlistID spotify.ID, offset int) (PlaylistItemsPage, error) {
	query := url.Values{
		"limit":            {strconv.Itoa(maxItemsPerPage)},
		"offset":           {strconv.Itoa(offset)},
		"market":           {"from_token"},
		"additional_types": {"track,episode"},
		"fields":           {playlistItemFields},
	}
	endpoint := fmt.Sprintf("%splaylists/%s/items?%s", c.baseURL, url.PathEscape(string(playlistID)), query.Encode())

	var resp playlistItemsResponse
	if err := c.getJSON(ctx, endpoint, &resp); err != nil {
		return PlaylistItemsPage{}, err
	}

	page := PlaylistItemsPage{
		Items: make([]PlaylistItem, 0, len(resp.Items)),
		Next:  offset + len(resp.Items),
		Total: resp.Total,
	}
	page.Last = len(resp.Items) == 0 || page.Next >= resp.Total
	for i, entry := range resp.Items {
		p := entry.Item
		if p == nil {
			p = entry.Track
		}
		if p != nil {
			page.Items = append(page.Items, p.playlistItem(offset+i, entry.IsLocal))
		}
	}
	return page, nil
}

// LikedSongsPage returns the songs you liked, from offset, newest first, as
// Liked Songs lists them in the Spotify app.
func (c Client) LikedSongsPage(ctx context.Context, offset int) (PlaylistItemsPage, error) {
	query := url.Values{
		"limit":  {strconv.Itoa(maxItemsPerPage)},
		"offset": {strconv.Itoa(offset)},
		"market": {"from_token"},
	}

	var resp savedTracksResponse
	if err := c.getJSON(ctx, c.baseURL+"me/tracks?"+query.Encode(), &resp); err != nil {
		return PlaylistItemsPage{}, err
	}

	page := PlaylistItemsPage{
		Items: make([]PlaylistItem, 0, len(resp.Items)),
		Next:  offset + len(resp.Items),
		Total: resp.Total,
	}
	page.Last = len(resp.Items) == 0 || page.Next >= resp.Total
	for i, entry := range resp.Items {
		if t := entry.Track; t != nil {
			page.Items = append(page.Items, t.playlistItem(offset+i, t.IsLocal))
		}
	}
	return page, nil
}

// InLibrary reports whether item, a song or an episode, is in your
// library: in Liked Songs for a song, in Your Episodes for an episode. It
// needs the user-library-read scope.
//
// Spotify replaced GET /me/tracks/contains and /me/episodes/contains with
// GET /me/library/contains, which takes URIs, for apps in development mode
// (February 2026).
func (c Client) InLibrary(ctx context.Context, item spotify.URI) (bool, error) {
	query := url.Values{"uris": {string(item)}}
	var saved []bool
	if err := c.getJSON(ctx, c.baseURL+"me/library/contains?"+query.Encode(), &saved); err != nil {
		return false, err
	}
	if len(saved) != 1 {
		return false, fmt.Errorf("spotify: %d answers about 1 item in the library", len(saved))
	}
	return saved[0], nil
}

// AddToLibrary adds item, a song or an episode, to your library: to Liked
// Songs for a song, to Your Episodes for an episode, as + does in the
// Spotify app. It needs the user-library-modify scope.
func (c Client) AddToLibrary(ctx context.Context, item spotify.URI) error {
	return c.changeLibrary(ctx, http.MethodPut, item)
}

// RemoveFromLibrary removes item, a song or an episode, from your library,
// as ✓ does in the Spotify app. It needs the user-library-modify scope.
func (c Client) RemoveFromLibrary(ctx context.Context, item spotify.URI) error {
	return c.changeLibrary(ctx, http.MethodDelete, item)
}

// changeLibrary saves item with PUT /me/library, or removes it with DELETE,
// which replaced PUT and DELETE /me/tracks and /me/episodes for apps in
// development mode (February 2026).
func (c Client) changeLibrary(ctx context.Context, method string, item spotify.URI) error {
	query := url.Values{"uris": {string(item)}}
	return c.send(ctx, method, c.baseURL+"me/library?"+query.Encode())
}

func (c Client) RecentlyPlayedPlaylists(ctx context.Context) ([]PlayedContext, error) {
	return c.recentlyPlayed(ctx, "playlist")
}

func (c Client) RecentlyPlayedAlbums(ctx context.Context) ([]PlayedContext, error) {
	return c.recentlyPlayed(ctx, "album")
}

func (c Client) RecentlyPlayedArtists(ctx context.Context) ([]PlayedContext, error) {
	return c.recentlyPlayed(ctx, "artist")
}

func (c Client) recentlyPlayed(ctx context.Context, contextType string) ([]PlayedContext, error) {
	query := url.Values{"limit": {strconv.Itoa(maxItemsPerPage)}}
	var resp recentlyPlayedResponse
	if err := c.getJSON(ctx, c.baseURL+"me/player/recently-played?"+query.Encode(), &resp); err != nil {
		return nil, err
	}

	var played []PlayedContext
	for _, item := range resp.Items {
		if uri, ok := item.Context.uriOf(contextType); ok {
			played = append(played, PlayedContext{URI: uri, At: item.PlayedAt})
		}
	}
	return played, nil
}

func (c Client) NowPlaying(ctx context.Context) (NowPlaying, error) {
	resp, err := c.player(ctx)
	if err != nil {
		return NowPlaying{}, err
	}
	device, volume, supportsVolume := resp.deviceVolume()
	state := NowPlaying{
		Device:           device,
		DeviceName:       resp.deviceName(),
		DeviceRestricted: resp.Device != nil && resp.Device.IsRestricted,
		Volume:           volume,
		SupportsVolume:   supportsVolume,
		Shuffle:          resp.ShuffleState,
		Repeat:           resp.RepeatState,
	}
	if !resp.IsPlaying {
		paused := state
		if resp.Item != nil {
			paused.PausedItem = resp.Item.URI
			paused.PausedProgress = time.Duration(resp.ProgressMs) * time.Millisecond
		}
		return paused, nil
	}

	playing := state
	playing.Playing = true
	if uri, ok := resp.Context.uriOf("playlist", "show", "album", "artist"); ok {
		playing.Context = uri
	} else if uri, ok := resp.Context.likedSongs(); ok {
		playing.Context = uri
	}
	if item := resp.Item; item != nil {
		playing.Item, playing.Name, playing.Artist = item.URI, item.Name, item.artist()
		playing.Artwork = item.artwork()
		playing.Progress = time.Duration(resp.ProgressMs) * time.Millisecond
		playing.Duration = time.Duration(item.DurationMs) * time.Millisecond
		if playing.Context == "" && item.Show != nil {
			playing.Context = item.Show.URI
		}
	}
	return playing, nil
}

func (c Client) Playback(ctx context.Context) (Playback, error) {
	resp, err := c.player(ctx)
	if err != nil {
		return Playback{}, err
	}

	playback := Playback{
		Playing:    resp.IsPlaying,
		Progress:   time.Duration(resp.ProgressMs) * time.Millisecond,
		DeviceName: resp.deviceName(),
		Shuffle:    resp.ShuffleState,
		Repeat:     resp.RepeatState,
	}
	playback.Device, playback.Volume, playback.SupportsVolume = resp.deviceVolume()
	if resp.Item != nil {
		playback.Item, playback.Name, playback.Artist = resp.Item.URI, resp.Item.Name, resp.Item.artist()
		playback.Artwork = resp.Item.artwork()
		playback.Duration = time.Duration(resp.Item.DurationMs) * time.Millisecond
	}
	return playback, nil
}

func (r playerResponse) deviceVolume() (spotify.ID, int, bool) {
	d := r.Device
	if d == nil {
		return "", 0, false
	}
	if d.VolumePercent == nil || d.SupportsVolume != nil && !*d.SupportsVolume {
		return d.ID, 0, false
	}
	return d.ID, *d.VolumePercent, true
}

func (r playerResponse) deviceName() string {
	if r.Device == nil {
		return ""
	}
	return r.Device.Name
}

func (i playerItem) artist() string {
	names := make([]string, 0, len(i.Artists))
	for _, a := range i.Artists {
		names = append(names, a.Name)
	}
	if len(names) == 0 && i.Show != nil {
		return i.Show.Name
	}
	return strings.Join(names, ", ")
}

// artwork is the URL of the cover of the item: its album's for a song, and
// for an episode its own, or else its show's.
func (i playerItem) artwork() string {
	switch {
	case i.Album != nil:
		return artwork(i.Album.Images)
	case len(i.Images) > 0:
		return artwork(i.Images)
	case i.Show != nil:
		return artwork(i.Show.Images)
	}
	return ""
}

// artwork is the URL of the smallest of images at least artworkWidth wide,
// or else of the widest. An image of unknown width counts only when no other
// has a URL.
func artwork(images []image) string {
	var best image
	for _, img := range images {
		switch {
		case img.URL == "":
		case best.URL == "",
			img.Width >= artworkWidth && (best.Width < artworkWidth || img.Width < best.Width),
			best.Width < artworkWidth && img.Width > best.Width:
			best = img
		}
	}
	return best.URL
}

func (c Client) ResumePlayback(ctx context.Context, deviceID spotify.ID) error {
	opt := &spotify.PlayOptions{}
	if deviceID != "" {
		opt.DeviceID = &deviceID
	}
	return c.PlayOpt(ctx, opt)
}

// PauseOn pauses Spotify on deviceID, or on the device it plays on when
// deviceID is empty.
func (c Client) PauseOn(ctx context.Context, deviceID spotify.ID) error {
	opt := &spotify.PlayOptions{}
	if deviceID != "" {
		opt.DeviceID = &deviceID
	}
	return c.PauseOpt(ctx, opt)
}

func (c Client) SetVolume(ctx context.Context, deviceID spotify.ID, percent int) error {
	opt := &spotify.PlayOptions{}
	if deviceID != "" {
		opt.DeviceID = &deviceID
	}
	return c.VolumeOpt(ctx, percent, opt)
}

// SetShuffle turns shuffle on or off on the device Spotify plays on.
func (c Client) SetShuffle(ctx context.Context, shuffle bool) error {
	return c.Shuffle(ctx, shuffle)
}

// SetRepeat sets the repeat mode on the device Spotify plays on.
func (c Client) SetRepeat(ctx context.Context, repeat Repeat) error {
	return c.Repeat(ctx, string(repeat))
}

// SeekTo moves the playback on the device Spotify plays on to position.
func (c Client) SeekTo(ctx context.Context, position time.Duration) error {
	return c.Seek(ctx, int(position.Milliseconds()))
}

func (c Client) player(ctx context.Context) (playerResponse, error) {
	query := url.Values{"additional_types": {"episode"}}
	var resp playerResponse
	err := c.getJSON(ctx, c.baseURL+"me/player?"+query.Encode(), &resp)
	return resp, err
}

func (c Client) PlayContext(ctx context.Context, deviceID spotify.ID, playbackContext spotify.URI, position int) error {
	return c.play(ctx, deviceID, playbackContext, &spotify.PlaybackOffset{Position: &position})
}

// PlayContextFrom plays playbackContext from item, one of its songs, or from
// the start when item is empty. Unlike a position, item keeps pointing at the
// same song when songs are added before it.
func (c Client) PlayContextFrom(ctx context.Context, deviceID spotify.ID, playbackContext, item spotify.URI) error {
	var offset *spotify.PlaybackOffset
	if item != "" {
		offset = &spotify.PlaybackOffset{URI: item}
	}
	return c.play(ctx, deviceID, playbackContext, offset)
}

// PlaySongs plays songs, in order, without a context. It says to start from
// the first one: given only the songs, Spotify may start from another one.
func (c Client) PlaySongs(ctx context.Context, deviceID spotify.ID, songs []spotify.URI) error {
	first := 0
	opt := &spotify.PlayOptions{URIs: songs, PlaybackOffset: &spotify.PlaybackOffset{Position: &first}}
	if deviceID != "" {
		opt.DeviceID = &deviceID
	}
	return c.PlayOpt(ctx, opt)
}

func (c Client) PlayArtist(ctx context.Context, deviceID spotify.ID, artist spotify.URI) error {
	return c.play(ctx, deviceID, artist, nil)
}

func (c Client) play(ctx context.Context, deviceID spotify.ID, playbackContext spotify.URI, offset *spotify.PlaybackOffset) error {
	opt := &spotify.PlayOptions{
		PlaybackContext: &playbackContext,
		PlaybackOffset:  offset,
	}
	if deviceID != "" {
		opt.DeviceID = &deviceID
	}
	return c.PlayOpt(ctx, opt)
}

func (c Client) getJSON(ctx context.Context, endpoint string, result any) error {
	return c.request(ctx, http.MethodGet, endpoint, nil, result)
}

// send sends a request with method to endpoint, with no body, and expects
// no content back.
func (c Client) send(ctx context.Context, method, endpoint string) error {
	return c.request(ctx, method, endpoint, nil, nil)
}

// sendJSON sends a request with method to endpoint, with body as JSON, and
// expects no content back.
func (c Client) sendJSON(ctx context.Context, method, endpoint string, body any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return c.request(ctx, method, endpoint, b, nil)
}

// request sends a request with method to endpoint, with body as JSON when
// there is one, and decodes the JSON Spotify answers into result. With no
// result, any success will do, and its body is left unread. While Spotify
// limits the rate or is busy, it tries again a few times.
func (c Client) request(ctx context.Context, method, endpoint string, body []byte, result any) error {
	for attempt := 0; ; attempt++ {
		resp, err := c.do(ctx, method, endpoint, body)
		if err != nil {
			return err
		}

		wait, retry := retryAfter(resp)
		if retry && attempt < maxRetries {
			resp.Body.Close()
			if err := sleep(ctx, wait); err != nil {
				return err
			}
			continue
		}

		defer resp.Body.Close()
		switch {
		case resp.StatusCode == http.StatusNoContent:
			return nil
		case result == nil && resp.StatusCode >= 200 && resp.StatusCode < 300:
			// What is left of a short body is read, so the connection can
			// take the next request.
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxDrained))
			return nil
		case resp.StatusCode != http.StatusOK:
			return decodeError(resp)
		}
		return json.NewDecoder(resp.Body).Decode(result)
	}
}

func (c Client) do(ctx context.Context, method, endpoint string, body []byte) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.httpClient.Do(req)
}

func retryAfter(resp *http.Response) (time.Duration, bool) {
	switch resp.StatusCode {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
	default:
		return 0, false
	}
	seconds, err := strconv.Atoi(resp.Header.Get("Retry-After"))
	if err != nil || seconds < 0 {
		return time.Second, true
	}
	wait := time.Duration(seconds) * time.Second
	return wait, wait <= maxRetryAfter
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func decodeError(resp *http.Response) error {
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	var e struct {
		E spotify.Error `json:"error"`
	}
	if err := json.NewDecoder(bytes.NewReader(body)).Decode(&e); err != nil || e.E.Message == "" {
		e.E.Message = fmt.Sprintf("spotify: unexpected HTTP %d: %s", resp.StatusCode, http.StatusText(resp.StatusCode))
		if text, ok := plainText(body); ok {
			e.E.Message = text
		}
	}
	e.E.Status = resp.StatusCode
	return e.E
}

// plainText returns body when it is a short line of text, as some of
// Spotify's errors are, such as the 403 of an account an app in development
// mode doesn't take, and not a page.
func plainText(body []byte) (string, bool) {
	text := strings.TrimSpace(string(body))
	if text == "" || len(text) > 300 || !utf8.ValidString(text) || strings.ContainsAny(text, "<>{}\n\r") {
		return "", false
	}
	for _, r := range text {
		if !unicode.IsPrint(r) {
			return "", false
		}
	}
	return text, true
}

// CurrentUser returns the user logged in. Unlike the one of the library,
// its errors keep their HTTP status, whatever the body: Spotify answers a
// 403 in plain text, or with no body, for an account an app in development
// mode doesn't take.
func (c Client) CurrentUser(ctx context.Context) (*spotify.PrivateUser, error) {
	var u spotify.PrivateUser
	if err := c.getJSON(ctx, c.baseURL+"me", &u); err != nil {
		return nil, err
	}
	return &u, nil
}

func (c *playbackContext) uriOf(types ...string) (spotify.URI, bool) {
	if c == nil || c.URI == "" || !slices.Contains(types, c.Type) {
		return "", false
	}
	return c.URI, true
}

// likedSongs is the URI of Liked Songs, spotify:user:<id>:collection, when it
// is the context. Your Episodes is a collection too, but its URI goes on,
// with :your-episodes, and its episodes count as played from their show.
func (c *playbackContext) likedSongs() (spotify.URI, bool) {
	if c == nil || c.Type != "collection" || !strings.HasSuffix(string(c.URI), ":collection") {
		return "", false
	}
	return c.URI, true
}

func (i PlaylistItem) Artist() string {
	return strings.Join(i.Artists, ", ")
}

func (p playable) playlistItem(position int, isLocal bool) PlaylistItem {
	artists := make([]string, 0, len(p.Artists))
	for _, a := range p.Artists {
		artists = append(artists, a.Name)
	}
	if len(artists) == 0 && p.Show != nil {
		artists = append(artists, p.Show.Name)
	}

	return PlaylistItem{
		Position: position,
		Name:     p.Name,
		Artists:  artists,
		Duration: time.Duration(p.DurationMs) * time.Millisecond,
		URI:      p.URI,
		IsLocal:  isLocal,
		Playable: !isLocal && (p.IsPlayable == nil || *p.IsPlayable),
	}
}
