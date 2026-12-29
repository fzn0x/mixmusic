package subsonic

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/sources"
)

const (
	// searchSongs, searchAlbums and searchArtists are how many of each a
	// search finds.
	searchSongs, searchAlbums, searchArtists = 50, 20, 20
	// listPage is the most albums getAlbumList2 gives at a time, and
	// shelfSize how many a shelf holds.
	listPage  = 500
	shelfSize = 30
	// maxAlbums bounds the albums of the library MixMusic reads.
	maxAlbums = 20000
	// coverSizes are the sizes the covers are asked at, in pixels.
	smallCover, largeCover = 600, 1200
)

var _ sources.Source = (*Client)(nil)

// errLongList is why a list of the library stops at its bound.
var errLongList = errors.New("the list is longer than MixMusic reads")

// Search finds the server's songs, albums and artists, with search3.
func (c *Client) Search(ctx context.Context, query string) (media.SearchResults, error) {
	var out struct {
		Result found `json:"searchResult3"`
	}
	params := url.Values{"query": {query}, "songCount": {strconv.Itoa(searchSongs)},
		"albumCount": {strconv.Itoa(searchAlbums)}, "artistCount": {strconv.Itoa(searchArtists)}}
	if _, err := c.call(ctx, "search3", params, &out); err != nil {
		return media.SearchResults{}, err
	}
	res := media.SearchResults{Tracks: c.tracks(out.Result.Song), Videos: []media.Track{}, Albums: []media.Album{}, Artists: []media.Artist{}, Playlists: []media.Playlist{}}
	for _, a := range out.Result.Album {
		res.Albums = append(res.Albums, c.album(a))
	}
	for _, a := range out.Result.Artist {
		res.Artists = append(res.Artists, c.artist(a))
	}
	return res, nil
}

// Album returns an album with its songs.
func (c *Client) Album(ctx context.Context, albumID string) (media.Album, error) {
	var out struct {
		Album album `json:"album"`
	}
	if _, err := c.call(ctx, "getAlbum", url.Values{"id": {albumID}}, &out); err != nil {
		return media.Album{}, err
	}
	return c.album(out.Album), nil
}

// Artist returns an artist with their albums, the singles apart.
func (c *Client) Artist(ctx context.Context, artistID string) (media.Artist, error) {
	var out struct {
		Artist artist `json:"artist"`
	}
	if _, err := c.call(ctx, "getArtist", url.Values{"id": {artistID}}, &out); err != nil {
		return media.Artist{}, err
	}
	a := c.artist(out.Artist)
	for _, al := range out.Artist.Album {
		if m := c.album(al); m.Kind == media.AlbumKindSingle {
			a.Singles = append(a.Singles, m)
		} else {
			a.Albums = append(a.Albums, m)
		}
	}
	return a, nil
}

// Playlist returns a playlist with its songs, up to media.MaxTracks.
func (c *Client) Playlist(ctx context.Context, playlistID string) (media.Playlist, error) {
	var out struct {
		Playlist playlist `json:"playlist"`
	}
	if _, err := c.call(ctx, "getPlaylist", url.Values{"id": {playlistID}}, &out); err != nil {
		return media.Playlist{}, err
	}
	p := c.playlist(out.Playlist)
	p.Tracks = c.tracks(out.Playlist.Entry)
	if len(p.Tracks) > media.MaxTracks {
		p.Tracks, p.Cut = p.Tracks[:media.MaxTracks], true
	}
	return p, nil
}

// Playlists returns the playlists the user may play: their own, and those
// others made public.
func (c *Client) Playlists(ctx context.Context) ([]media.Playlist, error) {
	var out struct {
		Playlists struct {
			Playlist list[playlist] `json:"playlist"`
		} `json:"playlists"`
	}
	if _, err := c.call(ctx, "getPlaylists", nil, &out); err != nil {
		return nil, err
	}
	ps := make([]media.Playlist, 0, len(out.Playlists.Playlist))
	for _, p := range out.Playlists.Playlist {
		ps = append(ps, c.playlist(p))
	}
	return ps, nil
}

// Albums returns every album of the server, by name, a page at a time, up
// to maxAlbums: a page past the first that still fails after a few tries
// returns what came, with a media.ShortList.
func (c *Client) Albums(ctx context.Context) ([]media.Album, error) {
	albums := []media.Album{}
	for offset := 0; ; offset += listPage {
		if offset >= maxAlbums {
			return albums, &media.ShortList{Got: len(albums), Cut: true, Err: errLongList}
		}
		var page []album
		read := func(ctx context.Context) (err error) {
			page, err = c.albumList(ctx, "alphabeticalByName", listPage, offset)
			return err
		}
		var err error
		if offset == 0 {
			err = read(ctx)
		} else {
			err = media.TryPage(ctx, read)
		}
		switch {
		case err != nil && offset == 0:
			return nil, err
		case err != nil:
			return albums, &media.ShortList{Got: len(albums), Err: err}
		}
		for _, a := range page {
			albums = append(albums, c.album(a))
		}
		if len(page) < listPage {
			return albums, nil
		}
	}
}

// albumList reads a page of getAlbumList2 of kind.
func (c *Client) albumList(ctx context.Context, kind string, size, offset int) ([]album, error) {
	var out struct {
		List struct {
			Album list[album] `json:"album"`
		} `json:"albumList2"`
	}
	params := url.Values{"type": {kind}, "size": {strconv.Itoa(size)}, "offset": {strconv.Itoa(offset)}}
	if _, err := c.call(ctx, "getAlbumList2", params, &out); err != nil {
		return nil, err
	}
	return out.List.Album, nil
}

// Artists returns every artist of the server, by name, as its index
// lists them.
func (c *Client) Artists(ctx context.Context) ([]media.Artist, error) {
	var out struct {
		Artists struct {
			Index list[struct {
				Artist list[artist] `json:"artist"`
			}] `json:"index"`
		} `json:"artists"`
	}
	if _, err := c.call(ctx, "getArtists", nil, &out); err != nil {
		return nil, err
	}
	artists := []media.Artist{}
	for _, ix := range out.Artists.Index {
		for _, a := range ix.Artist {
			artists = append(artists, c.artist(a))
		}
	}
	return artists, nil
}

// Liked returns the songs the user starred.
func (c *Client) Liked(ctx context.Context) ([]media.Track, error) {
	var out struct {
		Starred found `json:"starred2"`
	}
	if _, err := c.call(ctx, "getStarred2", nil, &out); err != nil {
		return nil, err
	}
	return c.tracks(out.Starred.Song), nil
}

// SetLiked stars a song, or takes its star back.
func (c *Client) SetLiked(ctx context.Context, songID string, liked bool) error {
	method := "unstar"
	if liked {
		method = "star"
	}
	_, err := c.call(ctx, method, url.Values{"id": {songID}}, nil)
	return err
}

// Shelves returns the albums added last, played last, played most, and a
// few at random, as getAlbumList2 lists them, each by its key: those the
// server gives none of are left out.
func (c *Client) Shelves(ctx context.Context) ([]media.Shelf, error) {
	var shelves []media.Shelf
	for _, kind := range []struct{ key, list string }{
		{sources.ShelfNewest, "newest"}, {sources.ShelfRecent, "recent"},
		{sources.ShelfFrequent, "frequent"}, {sources.ShelfRandom, "random"},
	} {
		page, err := c.albumList(ctx, kind.list, shelfSize, 0)
		if err != nil {
			return shelves, err
		}
		if len(page) == 0 {
			continue
		}
		s := media.Shelf{Key: kind.key, Source: media.SourceServer, Items: make([]media.Item, len(page))}
		for i, a := range page {
			m := c.album(a)
			s.Items[i] = media.Item{Kind: media.ItemAlbum, Album: &m}
		}
		shelves = append(shelves, s)
	}
	return shelves, nil
}

// Shuffle returns n songs of the server picked at random, 500 at most.
func (c *Client) Shuffle(ctx context.Context, n int) ([]media.Track, error) {
	var out struct {
		Random struct {
			Song list[child] `json:"song"`
		} `json:"randomSongs"`
	}
	if _, err := c.call(ctx, "getRandomSongs", url.Values{"size": {strconv.Itoa(min(n, 500))}}, &out); err != nil {
		return nil, err
	}
	return c.tracks(out.Random.Song), nil
}

// NowPlaying tells the server that a song started playing.
func (c *Client) NowPlaying(ctx context.Context, songID string) error {
	_, err := c.call(ctx, "scrobble", url.Values{"id": {songID}, "submission": {"false"}}, nil)
	return err
}

// Played tells the server of plays that counted, each with the time it
// started, in one call.
func (c *Client) Played(ctx context.Context, plays []sources.Play) error {
	if len(plays) == 0 {
		return nil
	}
	params := url.Values{"submission": {"true"}}
	for _, p := range plays {
		params.Add("id", p.ID)
		params.Add("time", strconv.FormatInt(p.Start.UnixMilli(), 10))
	}
	_, err := c.call(ctx, "scrobble", params, nil)
	return err
}

// Stream finds the audio of a song at q: its file as the server keeps it,
// when the engine plays its kind and q asks for no less, else a transcode,
// to MP3 at 320 kbit/s and to Opus below, which the server may make of
// another kind it knows better.
func (c *Client) Stream(ctx context.Context, songID string, q sources.Quality) (sources.Stream, error) {
	var out struct {
		Song child `json:"song"`
	}
	if _, err := c.call(ctx, "getSong", url.Values{"id": {songID}}, &out); err != nil {
		return sources.Stream{}, err
	}
	song := out.Song
	suffix := strings.ToLower(song.Suffix)
	original := playable(song) && (q == sources.Original || song.BitRate > 0 && int(song.BitRate) <= int(q))
	if original {
		return sources.Stream{URL: c.address("stream", url.Values{"id": {songID}, "format": {"raw"}}),
			Authorize: func(req *http.Request) { c.Authorize(req) },
			Original:  true, Format: suffix, Bitrate: int(song.BitRate), SampleRate: int(song.SamplingRate), BitDepth: int(song.BitDepth)}, nil
	}
	if q == sources.Original || q >= sources.High {
		return c.MP3(songID, q), nil
	}
	return c.transcode(songID, "opus", q), nil
}

// MP3 is a transcode of a song to MP3 at q, at 320 kbit/s for Original,
// which the server may make of another kind it knows better.
func (c *Client) MP3(songID string, q sources.Quality) sources.Stream {
	if q == sources.Original {
		q = sources.High
	}
	return c.transcode(songID, "mp3", q)
}

// transcode is a song's audio as the server makes it of format, at q.
func (c *Client) transcode(songID, format string, q sources.Quality) sources.Stream {
	return sources.Stream{URL: c.address("stream", url.Values{"id": {songID}, "format": {format}, "maxBitRate": {strconv.Itoa(int(q))}}),
		Authorize: func(req *http.Request) { c.Authorize(req) }, Format: format, Bitrate: int(q)}
}

// playable reports whether the engine plays song's file: of a kind it
// plays, and, in MP4, not of Apple Lossless, which the bit depth a server
// tells of a lossless file tells.
func playable(song child) bool {
	suffix := strings.ToLower(song.Suffix)
	if (suffix == "m4a" || suffix == "mp4") && song.BitDepth > 0 {
		return false
	}
	return sources.Playable(suffix)
}

// tracks are the songs of children, without folders and videos.
func (c *Client) tracks(children []child) []media.Track {
	out := make([]media.Track, 0, len(children))
	for _, ch := range children {
		if !ch.IsDir && !ch.IsVideo && ch.ID != "" {
			out = append(out, c.track(ch))
		}
	}
	return out
}

// track is a song as MixMusic shows it.
func (c *Client) track(ch child) media.Track {
	t := media.Track{
		ID: itemID(ch.ID), Source: media.SourceServer, Title: ch.Title,
		Artists: refs(ch.Artists, ch.Artist, ch.ArtistID), DurationMs: int(ch.Duration) * 1000,
		Artwork: c.covers(ch.CoverArt), Explicit: ch.ExplicitStatus == "explicit", Plays: int64(ch.PlayCount),
		TrackNumber: int(ch.Track), DiscNumber: int(ch.DiscNumber),
	}
	if ch.Album != "" {
		t.Album = &media.Ref{ID: itemID(ch.AlbumID), Name: ch.Album}
	}
	if len(ch.ISRC) > 0 {
		t.ISRC = ch.ISRC[0]
	}
	return t
}

// album is an album as MixMusic shows it, with its songs, if the answer
// gave them.
func (c *Client) album(a album) media.Album {
	title := a.Name
	if title == "" {
		title = a.Title
	}
	m := media.Album{ID: itemID(a.ID), Source: media.SourceServer, Title: title, Artists: refs(a.Artists, a.Artist, a.ArtistID),
		Kind: media.AlbumKindAlbum, Artwork: c.covers(a.CoverArt), TrackCount: int(a.SongCount), Tracks: c.tracks(a.Song),
		Explicit: a.ExplicitStatus == "explicit", Saved: a.Starred != ""}
	if a.Year > 0 {
		m.Year = strconv.Itoa(int(a.Year))
	}
	for _, kind := range a.ReleaseTypes {
		switch strings.ToLower(kind) {
		case "single":
			m.Kind = media.AlbumKindSingle
		case "ep":
			m.Kind = media.AlbumKindEP
		}
	}
	return m
}

// artist is an artist as MixMusic shows them, without their albums.
func (c *Client) artist(a artist) media.Artist {
	return media.Artist{ID: itemID(a.ID), Source: media.SourceServer, Name: a.Name, Artwork: c.covers(a.CoverArt),
		TopTracks: []media.Track{}, Albums: []media.Album{}, Singles: []media.Album{}, Related: []media.Ref{}, Following: a.Starred != ""}
}

// playlist is a playlist as MixMusic shows it, without its songs.
func (c *Client) playlist(p playlist) media.Playlist {
	return media.Playlist{ID: itemID(p.ID), Source: media.SourceServer, Title: p.Name, Description: p.Comment, Owner: p.Owner,
		Artwork: c.covers(p.CoverArt), TrackCount: int(p.SongCount), Tracks: []media.Track{},
		Mine: p.Owner != "" && strings.EqualFold(p.Owner, c.creds.User)}
}

// covers are the addresses of the cover of coverArt, at the sizes lists
// and pages show; none without one. They carry no sign-in, which
// Authorize adds as they load.
func (c *Client) covers(coverArt id) []media.Image {
	if coverArt == "" {
		return []media.Image{}
	}
	cover := func(px int) media.Image {
		u := c.address("getCoverArt", url.Values{"id": {string(coverArt)}, "size": {strconv.Itoa(px)}})
		return media.Image{URL: u, Width: px, Height: px}
	}
	return []media.Image{cover(smallCover), cover(largeCover)}
}

// refs are the artists of a song or an album: OpenSubsonic's list of them,
// else the one the API names.
func refs(artists []artistRef, name string, artistID id) []media.Ref {
	out := []media.Ref{}
	for _, a := range artists {
		if a.Name != "" {
			out = append(out, media.Ref{ID: itemID(a.ID), Name: a.Name})
		}
	}
	if len(out) == 0 && name != "" {
		out = append(out, media.Ref{ID: itemID(artistID), Name: name})
	}
	return out
}

// itemID is the media ID of the server's item i, "" for none.
func itemID(i id) string {
	if i == "" {
		return ""
	}
	return media.ID(media.SourceServer, string(i))
}
