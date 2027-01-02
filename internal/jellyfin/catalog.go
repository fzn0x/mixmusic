package jellyfin

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/sources"
)

const (
	// searchSongs, searchAlbums and searchArtists are how many of each a
	// search finds.
	searchSongs, searchAlbums, searchArtists = 50, 20, 20
	// listPage is how many items a page of a long list asks for, and
	// shelfSize how many a shelf holds.
	listPage  = 500
	shelfSize = 30
	// maxListed bounds the albums and artists of the library read.
	maxListed = 20000
	// coverSizes are the sizes the covers are asked at, in pixels.
	smallCover, largeCover = 600, 1200
	// ticksPerMs is how many of Jellyfin's ticks, of 100 ns, make a
	// millisecond.
	ticksPerMs = 10000
)

var _ sources.Source = (*Client)(nil)

// errLongList is why a list of the library stops at its bound.
var errLongList = errors.New("the list is longer than MixMusic reads")

// item is a BaseItemDto, with the fields MixMusic reads.
type item struct {
	ID                   string            `json:"Id"`
	Name                 string            `json:"Name"`
	Type                 string            `json:"Type"`
	Album                string            `json:"Album"`
	AlbumID              string            `json:"AlbumId"`
	AlbumPrimaryImageTag string            `json:"AlbumPrimaryImageTag"`
	Artists              []string          `json:"Artists"`
	ArtistItems          []pair            `json:"ArtistItems"`
	AlbumArtist          string            `json:"AlbumArtist"`
	AlbumArtists         []pair            `json:"AlbumArtists"`
	RunTimeTicks         int64             `json:"RunTimeTicks"`
	IndexNumber          int               `json:"IndexNumber"`
	ParentIndexNumber    int               `json:"ParentIndexNumber"`
	ProductionYear       int               `json:"ProductionYear"`
	ChildCount           int               `json:"ChildCount"`
	SongCount            int               `json:"SongCount"`
	Container            string            `json:"Container"`
	ImageTags            map[string]string `json:"ImageTags"`
	UserData             *struct {
		IsFavorite bool  `json:"IsFavorite"`
		PlayCount  int64 `json:"PlayCount"`
	} `json:"UserData"`
	MediaSources []struct {
		Container    string   `json:"Container"`
		Bitrate      int      `json:"Bitrate"`
		MediaStreams []stream `json:"MediaStreams"`
	} `json:"MediaSources"`
	MediaStreams []stream `json:"MediaStreams"`
}

// pair is a NameGuidPair: an artist as an item names them.
type pair struct {
	ID   string `json:"Id"`
	Name string `json:"Name"`
}

// stream is a MediaStream of an item's file.
type stream struct {
	Type       string `json:"Type"`
	Codec      string `json:"Codec"`
	BitRate    int    `json:"BitRate"`
	SampleRate int    `json:"SampleRate"`
	BitDepth   int    `json:"BitDepth"`
}

// items is a BaseItemDtoQueryResult: a page of a list, and how long the
// list is.
type items struct {
	Items            []item `json:"Items"`
	TotalRecordCount int    `json:"TotalRecordCount"`
}

// itemsPath is the path of the user's items: Emby's is of the user, which
// Jellyfin also keeps.
func (c *Client) itemsPath() string {
	if c.creds.Emby {
		return "/Users/" + url.PathEscape(c.creds.UserID) + "/Items"
	}
	return "/Items"
}

// query is the query of a list of the user's items, of kinds, with more.
func (c *Client) query(kinds string, more url.Values) url.Values {
	q := url.Values{"userId": {c.creds.UserID}, "recursive": {"true"}, "enableUserData": {"true"}}
	if kinds != "" {
		q.Set("includeItemTypes", kinds)
	}
	for k, v := range more {
		q[k] = v
	}
	return q
}

// list reads a page of a list of the user's items.
func (c *Client) list(ctx context.Context, path string, q url.Values) (items, error) {
	var out items
	err := c.call(ctx, http.MethodGet, path, q, nil, &out)
	return out, err
}

// Search finds the server's songs, albums and artists.
func (c *Client) Search(ctx context.Context, query string) (media.SearchResults, error) {
	res := media.SearchResults{Tracks: []media.Track{}, Videos: []media.Track{}, Albums: []media.Album{}, Artists: []media.Artist{}, Playlists: []media.Playlist{}}
	songs, err := c.list(ctx, c.itemsPath(), c.query("Audio", url.Values{"searchTerm": {query}, "limit": {strconv.Itoa(searchSongs)}, "fields": {"MediaSources"}}))
	if err != nil {
		return res, err
	}
	res.Tracks = c.tracks(songs.Items)
	albums, err := c.list(ctx, c.itemsPath(), c.query("MusicAlbum", url.Values{"searchTerm": {query}, "limit": {strconv.Itoa(searchAlbums)}}))
	if err != nil {
		return res, err
	}
	for _, a := range albums.Items {
		res.Albums = append(res.Albums, c.album(a))
	}
	artists, err := c.list(ctx, "/Artists", url.Values{"userId": {c.creds.UserID}, "searchTerm": {query}, "limit": {strconv.Itoa(searchArtists)}})
	if err != nil {
		return res, err
	}
	for _, a := range artists.Items {
		res.Artists = append(res.Artists, c.artist(a))
	}
	return res, nil
}

// item reads one item of the user's library.
func (c *Client) item(ctx context.Context, id string, fields string) (item, error) {
	var it item
	q := url.Values{"userId": {c.creds.UserID}}
	if fields != "" {
		q.Set("fields", fields)
	}
	path := "/Items/" + url.PathEscape(id)
	if c.creds.Emby {
		// Emby documents no item at /Items/{id}: the user's.
		path, q = c.itemsPath()+"/"+url.PathEscape(id), url.Values{}
		if fields != "" {
			q.Set("fields", fields)
		}
	}
	err := c.call(ctx, http.MethodGet, path, q, nil, &it)
	return it, err
}

// Album returns an album with its songs, in the order of its discs and
// tracks.
func (c *Client) Album(ctx context.Context, albumID string) (media.Album, error) {
	it, err := c.item(ctx, albumID, "")
	if err != nil {
		return media.Album{}, err
	}
	songs, err := c.list(ctx, c.itemsPath(), c.query("Audio", url.Values{"parentId": {albumID},
		"sortBy": {"ParentIndexNumber,IndexNumber,SortName"}, "fields": {"MediaSources"}}))
	if err != nil {
		return media.Album{}, err
	}
	a := c.album(it)
	a.Tracks = c.tracks(songs.Items)
	if a.TrackCount == 0 {
		a.TrackCount = len(a.Tracks)
	}
	return a, nil
}

// Artist returns an artist with their albums, the latest first.
func (c *Client) Artist(ctx context.Context, artistID string) (media.Artist, error) {
	it, err := c.item(ctx, artistID, "")
	if err != nil {
		return media.Artist{}, err
	}
	by := url.Values{"albumArtistIds": {artistID}}
	if c.creds.Emby {
		// Emby's documented filter of an artist's albums, of those the
		// artist made, not of every one with a track of theirs.
		by = url.Values{"ArtistIds": {artistID}, "ArtistType": {"AlbumArtist"}}
	}
	by.Set("sortBy", "ProductionYear,SortName")
	by.Set("sortOrder", "Descending")
	albums, err := c.list(ctx, c.itemsPath(), c.query("MusicAlbum", by))
	if err != nil {
		return media.Artist{}, err
	}
	a := c.artist(it)
	for _, al := range albums.Items {
		a.Albums = append(a.Albums, c.album(al))
	}
	return a, nil
}

// Playlist returns a playlist with its songs, a page at a time, up to
// media.MaxTracks.
func (c *Client) Playlist(ctx context.Context, playlistID string) (media.Playlist, error) {
	it, err := c.item(ctx, playlistID, "")
	if err != nil {
		return media.Playlist{}, err
	}
	p := c.playlist(it)
	for start := 0; ; start += listPage {
		page, err := c.list(ctx, "/Playlists/"+url.PathEscape(playlistID)+"/Items", url.Values{"userId": {c.creds.UserID},
			"startIndex": {strconv.Itoa(start)}, "limit": {strconv.Itoa(listPage)}, "fields": {"MediaSources"}})
		if err != nil {
			return media.Playlist{}, err
		}
		p.Tracks = append(p.Tracks, c.tracks(page.Items)...)
		if len(p.Tracks) >= media.MaxTracks {
			p.Tracks, p.Cut = p.Tracks[:media.MaxTracks], true
			break
		}
		if len(page.Items) < listPage || start+len(page.Items) >= page.TotalRecordCount {
			break
		}
	}
	if p.TrackCount == 0 {
		p.TrackCount = len(p.Tracks)
	}
	return p, nil
}

// Playlists returns the user's playlists.
func (c *Client) Playlists(ctx context.Context) ([]media.Playlist, error) {
	page, err := c.list(ctx, c.itemsPath(), c.query("Playlist", url.Values{"sortBy": {"SortName"}}))
	if err != nil {
		return nil, err
	}
	ps := make([]media.Playlist, 0, len(page.Items))
	for _, it := range page.Items {
		ps = append(ps, c.playlist(it))
	}
	return ps, nil
}

// whole reads every page of a list, up to maxListed: a page past the
// first that still fails after a few tries returns what came, with a
// media.ShortList.
func (c *Client) whole(ctx context.Context, path string, q url.Values) ([]item, error) {
	var all []item
	for start := 0; ; start += listPage {
		if start >= maxListed {
			return all, &media.ShortList{Got: len(all), Cut: true, Err: errLongList}
		}
		page := url.Values{"startIndex": {strconv.Itoa(start)}, "limit": {strconv.Itoa(listPage)}}
		for k, v := range q {
			page[k] = v
		}
		var got items
		read := func(ctx context.Context) (err error) {
			got, err = c.list(ctx, path, page)
			return err
		}
		var err error
		if start == 0 {
			err = read(ctx)
		} else {
			err = media.TryPage(ctx, read)
		}
		switch {
		case err != nil && start == 0:
			return nil, err
		case err != nil:
			return all, &media.ShortList{Got: len(all), Total: got.TotalRecordCount, Err: err}
		}
		all = append(all, got.Items...)
		if len(got.Items) < listPage || len(all) >= got.TotalRecordCount {
			return all, nil
		}
	}
}

// Albums returns every album of the user's library, by name.
func (c *Client) Albums(ctx context.Context) ([]media.Album, error) {
	all, err := c.whole(ctx, c.itemsPath(), c.query("MusicAlbum", url.Values{"sortBy": {"SortName"}}))
	albums := make([]media.Album, 0, len(all))
	for _, it := range all {
		albums = append(albums, c.album(it))
	}
	return albums, err
}

// Artists returns every artist of an album of the user's library, by
// name.
func (c *Client) Artists(ctx context.Context) ([]media.Artist, error) {
	all, err := c.whole(ctx, "/Artists/AlbumArtists", url.Values{"userId": {c.creds.UserID}, "sortBy": {"SortName"}})
	artists := make([]media.Artist, 0, len(all))
	for _, it := range all {
		artists = append(artists, c.artist(it))
	}
	return artists, err
}

// Liked returns the songs the user marked as favourites.
func (c *Client) Liked(ctx context.Context) ([]media.Track, error) {
	page, err := c.list(ctx, c.itemsPath(), c.query("Audio", url.Values{"filters": {"IsFavorite"}, "sortBy": {"SortName"}, "fields": {"MediaSources"}}))
	if err != nil {
		return nil, err
	}
	return c.tracks(page.Items), nil
}

// SetLiked marks a song as a favourite, or no longer.
func (c *Client) SetLiked(ctx context.Context, songID string, liked bool) error {
	method := http.MethodDelete
	if liked {
		method = http.MethodPost
	}
	if c.creds.Emby {
		return c.call(ctx, method, "/Users/"+url.PathEscape(c.creds.UserID)+"/FavoriteItems/"+url.PathEscape(songID), nil, nil, nil)
	}
	return c.call(ctx, method, "/UserFavoriteItems/"+url.PathEscape(songID), url.Values{"userId": {c.creds.UserID}}, nil, nil)
}

// Shelves returns the albums added last, and a few at random.
func (c *Client) Shelves(ctx context.Context) ([]media.Shelf, error) {
	var shelves []media.Shelf
	for _, kind := range []struct {
		key  string
		sort url.Values
	}{
		{sources.ShelfNewest, url.Values{"sortBy": {"DateCreated"}, "sortOrder": {"Descending"}}},
		{sources.ShelfRandom, url.Values{"sortBy": {"Random"}}},
	} {
		q := c.query("MusicAlbum", kind.sort)
		q.Set("limit", strconv.Itoa(shelfSize))
		page, err := c.list(ctx, c.itemsPath(), q)
		if err != nil {
			return shelves, err
		}
		if len(page.Items) == 0 {
			continue
		}
		s := media.Shelf{Key: kind.key, Source: media.SourceServer, Items: make([]media.Item, len(page.Items))}
		for i, it := range page.Items {
			a := c.album(it)
			s.Items[i] = media.Item{Kind: media.ItemAlbum, Album: &a}
		}
		shelves = append(shelves, s)
	}
	return shelves, nil
}

// Shuffle returns n songs of the user's library, picked at random.
func (c *Client) Shuffle(ctx context.Context, n int) ([]media.Track, error) {
	page, err := c.list(ctx, c.itemsPath(), c.query("Audio", url.Values{"sortBy": {"Random"}, "limit": {strconv.Itoa(n)}, "fields": {"MediaSources"}}))
	if err != nil {
		return nil, err
	}
	return c.tracks(page.Items), nil
}

// NowPlaying tells the server that a song started playing.
func (c *Client) NowPlaying(ctx context.Context, songID string) error {
	body := map[string]any{"ItemId": songID, "CanSeek": true, "PlayMethod": "DirectStream", "PositionTicks": 0}
	return c.call(ctx, http.MethodPost, "/Sessions/Playing", nil, body, nil)
}

// Played tells the server of plays that counted, each marking its song
// played at the time it started, which counts a play of it.
func (c *Client) Played(ctx context.Context, plays []sources.Play) error {
	for _, p := range plays {
		path, q := "/UserPlayedItems/"+url.PathEscape(p.ID), url.Values{"userId": {c.creds.UserID}, "datePlayed": {p.Start.UTC().Format(time.RFC3339)}}
		if c.creds.Emby {
			// Emby's, with the date as its clients send it, in UTC.
			path, q = "/Users/"+url.PathEscape(c.creds.UserID)+"/PlayedItems/"+url.PathEscape(p.ID), url.Values{"DatePlayed": {p.Start.UTC().Format("20060102150405")}}
		}
		if err := c.call(ctx, http.MethodPost, path, q, nil, nil); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	return nil
}

// Stream finds the audio of a song at q: its file as the server keeps it
// (static), when the engine plays its kind and q asks for no less, else a
// transcode, to MP3 at 320 kbit/s and to Opus in Ogg below.
func (c *Client) Stream(ctx context.Context, songID string, q sources.Quality) (sources.Stream, error) {
	it, err := c.item(ctx, songID, "MediaSources")
	if err != nil {
		return sources.Stream{}, err
	}
	container, codec, bitrate, rate, bits := fileOf(it)
	playable := sources.Playable(container) && codec != "alac"
	if playable && (q == sources.Original || bitrate > 0 && bitrate <= int(q)) {
		return sources.Stream{URL: c.address(audioOf(songID), url.Values{"static": {"true"}}), Authorize: func(req *http.Request) { c.Authorize(req) },
			Original: true, Format: container, Bitrate: bitrate, SampleRate: rate, BitDepth: bits}, nil
	}
	if q == sources.Original || q >= sources.High {
		return c.MP3(songID, q), nil
	}
	return c.transcode(songID, "ogg", "opus", q), nil
}

// MP3 is a transcode of a song to MP3 at q, at 320 kbit/s for Original.
func (c *Client) MP3(songID string, q sources.Quality) sources.Stream {
	if q == sources.Original {
		q = sources.High
	}
	return c.transcode(songID, "mp3", "mp3", q)
}

// transcode is a song's audio as the server makes it of codec, in
// container, at q.
func (c *Client) transcode(songID, container, codec string, q sources.Quality) sources.Stream {
	v := url.Values{"container": {container}, "audioCodec": {codec}, "audioBitRate": {strconv.Itoa(int(q) * 1000)},
		"maxAudioChannels": {"2"}, "deviceId": {c.creds.DeviceID}}
	return sources.Stream{URL: c.address(audioOf(songID), v), Authorize: func(req *http.Request) { c.Authorize(req) },
		Format: codec, Bitrate: int(q)}
}

// audioOf is the path of a song's audio.
func audioOf(songID string) string { return "/Audio/" + url.PathEscape(songID) + "/stream" }

// fileOf tells of an item's file: its kind, its codec, its bitrate in
// kbit/s, its sample rate and its bit depth, as its media source and audio
// stream tell.
func fileOf(it item) (container, codec string, kbps, rate, bits int) {
	container = strings.ToLower(it.Container)
	streams := it.MediaStreams
	if len(it.MediaSources) > 0 {
		ms := it.MediaSources[0]
		if ms.Container != "" {
			container = strings.ToLower(ms.Container)
		}
		kbps = ms.Bitrate / 1000
		streams = append(streams, ms.MediaStreams...)
	}
	for _, s := range streams {
		if s.Type == "Audio" {
			codec, rate, bits = strings.ToLower(s.Codec), s.SampleRate, s.BitDepth
			if kbps == 0 {
				kbps = s.BitRate / 1000
			}
			break
		}
	}
	// A file of MP4 Jellyfin names by the containers it may be.
	if strings.Contains(container, "mp4") || strings.Contains(container, "m4a") {
		container = "m4a"
	}
	return container, codec, kbps, rate, bits
}

// tracks are the songs of items.
func (c *Client) tracks(its []item) []media.Track {
	out := make([]media.Track, 0, len(its))
	for _, it := range its {
		if it.ID != "" && (it.Type == "" || it.Type == "Audio") {
			out = append(out, c.track(it))
		}
	}
	return out
}

// track is a song as MixMusic shows it.
func (c *Client) track(it item) media.Track {
	t := media.Track{ID: itemID(it.ID), Source: media.SourceServer, Title: it.Name, Artists: refs(it.ArtistItems, it.Artists),
		DurationMs: int(it.RunTimeTicks / ticksPerMs), TrackNumber: it.IndexNumber, DiscNumber: it.ParentIndexNumber}
	switch {
	case it.ImageTags["Primary"] != "":
		t.Artwork = c.covers(it.ID, it.ImageTags["Primary"])
	case it.AlbumID != "" && it.AlbumPrimaryImageTag != "":
		t.Artwork = c.covers(it.AlbumID, it.AlbumPrimaryImageTag)
	default:
		t.Artwork = []media.Image{}
	}
	if it.Album != "" {
		t.Album = &media.Ref{ID: itemID(it.AlbumID), Name: it.Album}
	}
	if it.UserData != nil {
		t.Plays = it.UserData.PlayCount
	}
	return t
}

// album is an album as MixMusic shows it, without its songs.
func (c *Client) album(it item) media.Album {
	artists := refs(it.AlbumArtists, nil)
	if len(artists) == 0 && it.AlbumArtist != "" {
		artists = []media.Ref{{Name: it.AlbumArtist}}
	}
	a := media.Album{ID: itemID(it.ID), Source: media.SourceServer, Title: it.Name, Artists: artists, Kind: media.AlbumKindAlbum,
		Artwork: c.covers(it.ID, it.ImageTags["Primary"]), TrackCount: max(it.ChildCount, it.SongCount), Tracks: []media.Track{}}
	if it.ProductionYear > 0 {
		a.Year = strconv.Itoa(it.ProductionYear)
	}
	if it.UserData != nil {
		a.Saved = it.UserData.IsFavorite
	}
	return a
}

// artist is an artist as MixMusic shows them, without their albums.
func (c *Client) artist(it item) media.Artist {
	a := media.Artist{ID: itemID(it.ID), Source: media.SourceServer, Name: it.Name, Artwork: c.covers(it.ID, it.ImageTags["Primary"]),
		TopTracks: []media.Track{}, Albums: []media.Album{}, Singles: []media.Album{}, Related: []media.Ref{}}
	if it.UserData != nil {
		a.Following = it.UserData.IsFavorite
	}
	return a
}

// playlist is a playlist as MixMusic shows it, without its songs.
func (c *Client) playlist(it item) media.Playlist {
	return media.Playlist{ID: itemID(it.ID), Source: media.SourceServer, Title: it.Name, Artwork: c.covers(it.ID, it.ImageTags["Primary"]),
		TrackCount: it.ChildCount, Tracks: []media.Track{}, Mine: true}
}

// covers are the addresses of the primary image of the item id, by its
// tag, at the sizes lists and pages show; none without one.
func (c *Client) covers(id, tag string) []media.Image {
	if id == "" || tag == "" {
		return []media.Image{}
	}
	width, height := "fillWidth", "fillHeight"
	if c.creds.Emby {
		// Emby documents no fill: its bounds, which Jellyfin also takes.
		width, height = "maxWidth", "maxHeight"
	}
	cover := func(px int) media.Image {
		u := c.address("/Items/"+url.PathEscape(id)+"/Images/Primary", url.Values{width: {strconv.Itoa(px)},
			height: {strconv.Itoa(px)}, "quality": {"90"}, "tag": {tag}})
		return media.Image{URL: u, Width: px, Height: px}
	}
	return []media.Image{cover(smallCover), cover(largeCover)}
}

// refs are the artists of items: its pairs, else its names.
func refs(pairs []pair, names []string) []media.Ref {
	out := []media.Ref{}
	for _, p := range pairs {
		if p.Name != "" {
			out = append(out, media.Ref{ID: itemID(p.ID), Name: p.Name})
		}
	}
	if len(out) == 0 {
		for _, n := range names {
			out = append(out, media.Ref{Name: n})
		}
	}
	return out
}

// itemID is the media ID of the server's item id, "" for none.
func itemID(id string) string {
	if id == "" {
		return ""
	}
	return media.ID(media.SourceServer, id)
}
