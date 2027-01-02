package plex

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
	// searchLimit is how many of each kind a search finds.
	searchLimit = 50
	// listPage is how many items a page of a long list asks for, and
	// shelfSize how many a shelf holds.
	listPage  = 500
	shelfSize = 30
	// maxListed bounds the albums and artists of the library read.
	maxListed = 20000
	// coverSizes are the sizes the covers are asked at, in pixels.
	smallCover, largeCover = 600, 1200
	// liked is the rating a like gives, 5 stars of Plex's 0 to 10, and
	// likedFrom the rating above which a song counts as liked: 4 stars
	// or more, as Plex has no like of its own.
	liked, likedFrom = 10, 7
	// library is the identifier of Plex's library, which ratings and
	// plays name.
	library = "com.plexapp.plugins.library"
)

// Plex's numbers of the kinds of its library's items.
const (
	typeArtist = "8"
	typeAlbum  = "9"
	typeTrack  = "10"
)

var _ sources.Source = (*Client)(nil)

// errLongList is why a list of the library stops at its bound.
var errLongList = errors.New("the list is longer than MixMusic reads")

// metadata is an item of the library, with the fields MixMusic reads.
type metadata struct {
	RatingKey            str       `json:"ratingKey"`
	Type                 string    `json:"type"`
	Title                str       `json:"title"`
	ParentTitle          str       `json:"parentTitle"`
	GrandparentTitle     str       `json:"grandparentTitle"`
	OriginalTitle        str       `json:"originalTitle"`
	ParentRatingKey      str       `json:"parentRatingKey"`
	GrandparentRatingKey str       `json:"grandparentRatingKey"`
	Index                num       `json:"index"`
	ParentIndex          num       `json:"parentIndex"`
	Duration             num       `json:"duration"`
	Year                 num       `json:"year"`
	ParentYear           num       `json:"parentYear"`
	Thumb                string    `json:"thumb"`
	ParentThumb          string    `json:"parentThumb"`
	GrandparentThumb     string    `json:"grandparentThumb"`
	Composite            string    `json:"composite"`
	UserRating           num       `json:"userRating"`
	ViewCount            num       `json:"viewCount"`
	LeafCount            num       `json:"leafCount"`
	AddedAt              num       `json:"addedAt"`
	Smart                flag      `json:"smart"`
	PlaylistType         string    `json:"playlistType"`
	Media                []mediaOf `json:"Media"`
}

// mediaOf is a file of an item, with its parts.
type mediaOf struct {
	Bitrate    num    `json:"bitrate"`
	AudioCodec string `json:"audioCodec"`
	Container  string `json:"container"`
	Part       []struct {
		Key       string `json:"key"`
		Container string `json:"container"`
		Stream    []struct {
			StreamType   num    `json:"streamType"`
			Codec        string `json:"codec"`
			Bitrate      num    `json:"bitrate"`
			SamplingRate num    `json:"samplingRate"`
			BitDepth     num    `json:"bitDepth"`
		} `json:"Stream"`
	} `json:"Part"`
}

// container is a MediaContainer: a page of a list, or the hubs of a
// search, and how long the list is.
type container struct {
	MediaContainer struct {
		Size      num        `json:"size"`
		TotalSize num        `json:"totalSize"`
		Metadata  []metadata `json:"Metadata"`
		Directory []metadata `json:"Directory"`
		Hub       []struct {
			Type      string     `json:"type"`
			Metadata  []metadata `json:"Metadata"`
			Directory []metadata `json:"Directory"`
		} `json:"Hub"`
		GeneralDecisionCode num    `json:"generalDecisionCode"`
		GeneralDecisionText string `json:"generalDecisionText"`
	} `json:"MediaContainer"`
}

// items are the items of the container, of either key.
func (c container) items() []metadata {
	return append(c.MediaContainer.Metadata, c.MediaContainer.Directory...)
}

// musicSections returns the keys of the server's music libraries: none is
// ErrNoMusic.
func (c *Client) musicSections(ctx context.Context) ([]string, error) {
	c.mu.Lock()
	found := c.sections
	c.mu.Unlock()
	if found != nil {
		return found, nil
	}
	var out struct {
		MediaContainer struct {
			Directory []struct {
				Key  str    `json:"key"`
				Type string `json:"type"`
			} `json:"Directory"`
		} `json:"MediaContainer"`
	}
	if _, err := c.get(ctx, "/library/sections", nil, &out); err != nil {
		return nil, err
	}
	keys := []string{}
	for _, d := range out.MediaContainer.Directory {
		if d.Type == "artist" && d.Key != "" {
			keys = append(keys, string(d.Key))
		}
	}
	if len(keys) == 0 {
		return nil, ErrNoMusic
	}
	c.mu.Lock()
	c.sections = keys
	c.mu.Unlock()
	return keys, nil
}

// list reads a list of the library. A library gone, as one its owner made
// anew, has the libraries found again.
func (c *Client) list(ctx context.Context, path string, q url.Values) (container, error) {
	var out container
	_, err := c.get(ctx, path, q, &out)
	if errors.Is(err, ErrNotFound) && strings.HasPrefix(path, "/library/sections/") {
		c.mu.Lock()
		c.sections = nil
		c.mu.Unlock()
	}
	return out, err
}

// whole reads every page of a list, up to maxListed: a page past the
// first that still fails after a few tries returns what came, with a
// media.ShortList.
func (c *Client) whole(ctx context.Context, path string, q url.Values) ([]metadata, error) {
	var all []metadata
	for start := 0; ; {
		if start >= maxListed {
			return all, &media.ShortList{Got: len(all), Cut: true, Err: errLongList}
		}
		page := url.Values{"X-Plex-Container-Start": {strconv.Itoa(start)}, "X-Plex-Container-Size": {strconv.Itoa(listPage)}}
		for k, v := range q {
			page[k] = v
		}
		var got container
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
		total := int(got.MediaContainer.TotalSize)
		switch {
		case err != nil && start == 0:
			return nil, err
		case err != nil:
			return all, &media.ShortList{Got: len(all), Total: total, Err: err}
		}
		items := got.items()
		all = append(all, items...)
		// A server may send fewer than asked: the list ends as its total
		// says, else with a page short of the one asked.
		if len(items) == 0 || total > 0 && len(all) >= total || total == 0 && len(items) < listPage {
			return all, nil
		}
		start += len(items)
	}
}

// everywhere reads the list of kind in each music library, with q, and
// joins them.
func (c *Client) everywhere(ctx context.Context, kind string, q url.Values) ([]metadata, error) {
	keys, err := c.musicSections(ctx)
	if err != nil {
		return nil, err
	}
	var all []metadata
	for _, k := range keys {
		lq := url.Values{"type": {kind}}
		for key, v := range q {
			lq[key] = v
		}
		got, err := c.whole(ctx, "/library/sections/"+url.PathEscape(k)+"/all", lq)
		all = append(all, got...)
		if err != nil {
			return all, err
		}
	}
	return all, nil
}

// some reads up to n of the list of kind of the first music library, with
// q: a shelf, a sample.
func (c *Client) some(ctx context.Context, kind string, n int, q url.Values) ([]metadata, error) {
	keys, err := c.musicSections(ctx)
	if err != nil {
		return nil, err
	}
	var all []metadata
	for _, k := range keys {
		lq := url.Values{"type": {kind}, "limit": {strconv.Itoa(n - len(all))}}
		for key, v := range q {
			lq[key] = v
		}
		got, err := c.list(ctx, "/library/sections/"+url.PathEscape(k)+"/all", lq)
		if err != nil {
			return all, err
		}
		all = append(all, got.items()...)
		if len(all) >= n {
			return all[:n], nil
		}
	}
	return all, nil
}

// Search finds the server's songs, albums and artists.
func (c *Client) Search(ctx context.Context, query string) (media.SearchResults, error) {
	res := media.SearchResults{Tracks: []media.Track{}, Videos: []media.Track{}, Albums: []media.Album{}, Artists: []media.Artist{}, Playlists: []media.Playlist{}}
	keys, err := c.musicSections(ctx)
	if err != nil {
		return res, err
	}
	// A search of each library may find another's items too: each shows
	// once.
	seen := map[str]bool{}
	fresh := func(items []metadata) []metadata {
		var out []metadata
		for _, it := range items {
			if it.RatingKey != "" && !seen[it.RatingKey] {
				seen[it.RatingKey] = true
				out = append(out, it)
			}
		}
		return out
	}
	for _, k := range keys {
		out, err := c.list(ctx, "/hubs/search", url.Values{"query": {query}, "sectionId": {k}, "limit": {strconv.Itoa(searchLimit)}})
		if err != nil {
			return res, err
		}
		for _, h := range out.MediaContainer.Hub {
			items := fresh(append(h.Metadata, h.Directory...))
			switch h.Type {
			case "track":
				res.Tracks = append(res.Tracks, c.tracks(items)...)
			case "album":
				for _, it := range items {
					res.Albums = append(res.Albums, c.album(it))
				}
			case "artist":
				for _, it := range items {
					res.Artists = append(res.Artists, c.artist(it))
				}
			}
		}
	}
	return res, nil
}

// item reads one item of the library.
func (c *Client) item(ctx context.Context, id string) (metadata, error) {
	out, err := c.list(ctx, "/library/metadata/"+url.PathEscape(id), nil)
	if err != nil {
		return metadata{}, err
	}
	items := out.items()
	if len(items) == 0 {
		return metadata{}, ErrNotFound
	}
	return items[0], nil
}

// Album returns an album with its songs, in the order of its discs and
// tracks.
func (c *Client) Album(ctx context.Context, albumID string) (media.Album, error) {
	it, err := c.item(ctx, albumID)
	if err != nil {
		return media.Album{}, err
	}
	songs, err := c.whole(ctx, "/library/metadata/"+url.PathEscape(albumID)+"/children", nil)
	if err != nil {
		return media.Album{}, err
	}
	a := c.album(it)
	a.Tracks = c.tracks(songs)
	if a.TrackCount == 0 {
		a.TrackCount = len(a.Tracks)
	}
	return a, nil
}

// Artist returns an artist with their albums, as the server orders them.
func (c *Client) Artist(ctx context.Context, artistID string) (media.Artist, error) {
	it, err := c.item(ctx, artistID)
	if err != nil {
		return media.Artist{}, err
	}
	albums, err := c.whole(ctx, "/library/metadata/"+url.PathEscape(artistID)+"/children", nil)
	if err != nil {
		return media.Artist{}, err
	}
	a := c.artist(it)
	for _, al := range albums {
		if al.Type == "" || al.Type == "album" {
			a.Albums = append(a.Albums, c.album(al))
		}
	}
	return a, nil
}

// Playlist returns a playlist with its songs, a page at a time, up to
// media.MaxTracks.
func (c *Client) Playlist(ctx context.Context, playlistID string) (media.Playlist, error) {
	out, err := c.list(ctx, "/playlists/"+url.PathEscape(playlistID), nil)
	if err != nil {
		return media.Playlist{}, err
	}
	items := out.items()
	if len(items) == 0 {
		return media.Playlist{}, ErrNotFound
	}
	p := c.playlist(items[0])
	songs, err := c.whole(ctx, "/playlists/"+url.PathEscape(playlistID)+"/items", nil)
	if err != nil {
		return media.Playlist{}, err
	}
	p.Tracks = c.tracks(songs)
	if len(p.Tracks) > media.MaxTracks {
		p.Tracks, p.Cut = p.Tracks[:media.MaxTracks], true
	}
	if p.TrackCount == 0 {
		p.TrackCount = len(p.Tracks)
	}
	return p, nil
}

// Playlists returns the user's playlists of music.
func (c *Client) Playlists(ctx context.Context) ([]media.Playlist, error) {
	out, err := c.list(ctx, "/playlists", url.Values{"playlistType": {"audio"}})
	if err != nil {
		return nil, err
	}
	items := out.items()
	ps := make([]media.Playlist, 0, len(items))
	for _, it := range items {
		ps = append(ps, c.playlist(it))
	}
	return ps, nil
}

// Albums returns every album of the music libraries, by name.
func (c *Client) Albums(ctx context.Context) ([]media.Album, error) {
	all, err := c.everywhere(ctx, typeAlbum, url.Values{"sort": {"titleSort"}})
	albums := make([]media.Album, 0, len(all))
	for _, it := range all {
		albums = append(albums, c.album(it))
	}
	return albums, err
}

// Artists returns every artist of the music libraries, by name.
func (c *Client) Artists(ctx context.Context) ([]media.Artist, error) {
	all, err := c.everywhere(ctx, typeArtist, url.Values{"sort": {"titleSort"}})
	artists := make([]media.Artist, 0, len(all))
	for _, it := range all {
		artists = append(artists, c.artist(it))
	}
	return artists, err
}

// Liked returns the songs the user rated 4 stars or more.
func (c *Client) Liked(ctx context.Context) ([]media.Track, error) {
	all, err := c.everywhere(ctx, typeTrack, url.Values{"userRating>>": {strconv.Itoa(likedFrom)}, "sort": {"titleSort"}})
	// The songs of the rating alone, were a server to ignore the filter.
	rated := all[:0]
	for _, it := range all {
		if it.UserRating > likedFrom {
			rated = append(rated, it)
		}
	}
	return c.tracks(rated), err
}

// SetLiked rates a song 5 stars, or takes its rating away.
func (c *Client) SetLiked(ctx context.Context, songID string, like bool) error {
	rating := "-1"
	if like {
		rating = strconv.Itoa(liked)
	}
	return c.put(ctx, "/:/rate", url.Values{"identifier": {library}, "key": {songID}, "rating": {rating}})
}

// Shelves returns the albums added last, and a few at random, where the
// server sorts them so.
func (c *Client) Shelves(ctx context.Context) ([]media.Shelf, error) {
	var shelves []media.Shelf
	for _, kind := range []struct{ key, sort string }{
		{sources.ShelfNewest, "addedAt:desc"},
		{sources.ShelfRandom, "random"},
	} {
		got, err := c.some(ctx, typeAlbum, shelfSize, url.Values{"sort": {kind.sort}})
		if err != nil {
			if kind.key == sources.ShelfNewest {
				return shelves, err
			}
			continue // a sort the server lacks leaves its shelf out
		}
		if len(got) == 0 {
			continue
		}
		s := media.Shelf{Key: kind.key, Source: media.SourceServer, Items: make([]media.Item, len(got))}
		for i, it := range got {
			a := c.album(it)
			s.Items[i] = media.Item{Kind: media.ItemAlbum, Album: &a}
		}
		shelves = append(shelves, s)
	}
	return shelves, nil
}

// Shuffle returns n songs of the music libraries, picked at random.
func (c *Client) Shuffle(ctx context.Context, n int) ([]media.Track, error) {
	got, err := c.some(ctx, typeTrack, n, url.Values{"sort": {"random"}})
	return c.tracks(got), err
}

// NowPlaying tells the server that a song started playing, as its
// dashboard shows it.
func (c *Client) NowPlaying(ctx context.Context, songID string) error {
	it, err := c.item(ctx, songID)
	if err != nil {
		return err
	}
	q := url.Values{"ratingKey": {songID}, "key": {"/library/metadata/" + songID}, "identifier": {library}, "state": {"playing"},
		"time": {"0"}, "duration": {strconv.Itoa(int(it.Duration))}}
	_, err = c.do(ctx, http.MethodPost, "/:/timeline", q, nil)
	return err
}

// Played tells the server of plays that counted, each marking its song
// played, which counts a play of it.
func (c *Client) Played(ctx context.Context, plays []sources.Play) error {
	for _, p := range plays {
		if err := c.put(ctx, "/:/scrobble", url.Values{"identifier": {library}, "key": {p.ID}}); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	return nil
}

// RefusedError is the server refusing to stream a song: its decision's
// code and words, as a server that has no bandwidth left for it.
type RefusedError struct {
	Code int
	Text string
}

func (e *RefusedError) Error() string { return "plex: the server refused the stream: " + e.Text }

// Stream finds the audio of a song at q: its file as the server keeps it,
// when the engine plays its kind and q asks for no less, else a transcode
// to MP3, once the server decided it can make one.
func (c *Client) Stream(ctx context.Context, songID string, q sources.Quality) (sources.Stream, error) {
	it, err := c.item(ctx, songID)
	if err != nil {
		return sources.Stream{}, err
	}
	key, kind, codec, kbps, rate, bits := fileOf(it)
	if key == "" {
		return sources.Stream{}, ErrNotFound
	}
	playable := sources.Playable(kind) && codec != "alac"
	if playable && (q == sources.Original || kbps > 0 && kbps <= int(q)) {
		return sources.Stream{URL: c.Server() + key, Authorize: func(req *http.Request) { c.Authorize(req) },
			Original: true, Format: kind, Bitrate: kbps, SampleRate: rate, BitDepth: bits}, nil
	}
	if q == sources.Original {
		q = sources.High
	}
	v := transcodeQuery(songID, q)
	var out container
	if _, err := c.get(ctx, "/music/:/transcode/universal/decision", v, &out); err != nil {
		return sources.Stream{}, err
	}
	if code := int(out.MediaContainer.GeneralDecisionCode); code >= 2000 {
		return sources.Stream{}, &RefusedError{Code: code, Text: out.MediaContainer.GeneralDecisionText}
	}
	return c.mp3(v, q), nil
}

// MP3 is a transcode of a song to MP3 at q, at 320 kbit/s for Original.
func (c *Client) MP3(songID string, q sources.Quality) sources.Stream {
	if q == sources.Original {
		q = sources.High
	}
	return c.mp3(transcodeQuery(songID, q), q)
}

// mp3 is the stream of the transcode of the query v, at q.
func (c *Client) mp3(v url.Values, q sources.Quality) sources.Stream {
	return sources.Stream{URL: c.address("/music/:/transcode/universal/start.mp3", v), Authorize: func(req *http.Request) { c.Authorize(req) },
		Format: "mp3", Bitrate: int(q)}
}

// transcodeQuery is the query of a song's audio as the server makes an MP3
// of it at q, of its decision and its stream, which share its session: as
// Plex's Generic platform, with a profile of MP3 to make, which the server
// asks of it.
func transcodeQuery(songID string, q sources.Quality) url.Values {
	session := NewClientID()
	return url.Values{
		"hasMDE": {"1"}, "path": {"/library/metadata/" + songID}, "mediaIndex": {"0"}, "partIndex": {"0"},
		"protocol": {"http"}, "directPlay": {"0"}, "directStream": {"0"}, "musicBitrate": {strconv.Itoa(int(q))},
		"session": {session}, "X-Plex-Session-Identifier": {session}, "X-Plex-Platform": {"Generic"},
		"X-Plex-Client-Profile-Extra": {"add-transcode-target(type=musicProfile&context=streaming&protocol=http&container=mp3&audioCodec=mp3)"},
	}
}

// fileOf tells of an item's file: the path of its part, its kind, its
// codec, its bitrate in kbit/s, its sample rate and its bit depth.
func fileOf(it metadata) (key, container, codec string, kbps, rate, bits int) {
	if len(it.Media) == 0 {
		return "", "", "", 0, 0, 0
	}
	m := it.Media[0]
	container, codec, kbps = strings.ToLower(m.Container), strings.ToLower(m.AudioCodec), int(m.Bitrate)
	if len(m.Part) > 0 {
		p := m.Part[0]
		key = p.Key
		if p.Container != "" {
			container = strings.ToLower(p.Container)
		}
		for _, s := range p.Stream {
			if s.StreamType == 2 {
				if codec == "" {
					codec = strings.ToLower(s.Codec)
				}
				rate, bits = int(s.SamplingRate), int(s.BitDepth)
				if kbps == 0 {
					kbps = int(s.Bitrate)
				}
				break
			}
		}
	}
	if container == "mp4" {
		container = "m4a"
	}
	return key, container, codec, kbps, rate, bits
}

// tracks are the songs of items.
func (c *Client) tracks(its []metadata) []media.Track {
	out := make([]media.Track, 0, len(its))
	for _, it := range its {
		if it.RatingKey != "" && (it.Type == "" || it.Type == "track") {
			out = append(out, c.track(it))
		}
	}
	return out
}

// track is a song as MixMusic shows it: by the song's own artist, else
// the album's.
func (c *Client) track(it metadata) media.Track {
	artist := string(it.OriginalTitle)
	if artist == "" {
		artist = string(it.GrandparentTitle)
	}
	t := media.Track{ID: itemID(string(it.RatingKey)), Source: media.SourceServer, Title: string(it.Title), Artists: []media.Ref{},
		DurationMs: int(it.Duration), TrackNumber: int(it.Index), DiscNumber: int(it.ParentIndex), Plays: int64(it.ViewCount)}
	if artist != "" {
		ref := media.Ref{Name: artist}
		if artist == string(it.GrandparentTitle) {
			ref.ID = itemID(string(it.GrandparentRatingKey))
		}
		t.Artists = append(t.Artists, ref)
	}
	thumb := it.Thumb
	if thumb == "" {
		thumb = it.ParentThumb
	}
	t.Artwork = c.covers(thumb)
	if it.ParentTitle != "" {
		t.Album = &media.Ref{ID: itemID(string(it.ParentRatingKey)), Name: string(it.ParentTitle)}
	}
	if y := int(it.ParentYear); y > 0 {
		t.Year = strconv.Itoa(y)
	}
	return t
}

// album is an album as MixMusic shows it, without its songs.
func (c *Client) album(it metadata) media.Album {
	a := media.Album{ID: itemID(string(it.RatingKey)), Source: media.SourceServer, Title: string(it.Title), Artists: []media.Ref{}, Kind: media.AlbumKindAlbum,
		Artwork: c.covers(it.Thumb), TrackCount: int(it.LeafCount), Tracks: []media.Track{}}
	if it.ParentTitle != "" {
		a.Artists = append(a.Artists, media.Ref{ID: itemID(string(it.ParentRatingKey)), Name: string(it.ParentTitle)})
	}
	if y := int(it.Year); y > 0 {
		a.Year = strconv.Itoa(y)
	}
	return a
}

// artist is an artist as MixMusic shows them, without their albums.
func (c *Client) artist(it metadata) media.Artist {
	return media.Artist{ID: itemID(string(it.RatingKey)), Source: media.SourceServer, Name: string(it.Title), Artwork: c.covers(it.Thumb),
		TopTracks: []media.Track{}, Albums: []media.Album{}, Singles: []media.Album{}, Related: []media.Ref{}}
}

// playlist is a playlist as MixMusic shows it, without its songs.
func (c *Client) playlist(it metadata) media.Playlist {
	thumb := it.Thumb
	if thumb == "" {
		thumb = it.Composite
	}
	return media.Playlist{ID: itemID(string(it.RatingKey)), Source: media.SourceServer, Title: string(it.Title), Artwork: c.covers(thumb),
		TrackCount: int(it.LeafCount), Tracks: []media.Track{}, Mine: !bool(it.Smart)}
}

// covers are the addresses of an image of the server, by its path, at the
// sizes lists and pages show, through its photo transcoder; none without
// one.
func (c *Client) covers(thumb string) []media.Image {
	if thumb == "" {
		return []media.Image{}
	}
	cover := func(px int) media.Image {
		u := c.address("/photo/:/transcode", url.Values{"url": {thumb}, "width": {strconv.Itoa(px)}, "height": {strconv.Itoa(px)},
			"minSize": {"1"}, "upscale": {"1"}})
		return media.Image{URL: u, Width: px, Height: px}
	}
	return []media.Image{cover(smallCover), cover(largeCover)}
}

// itemID is the media ID of the server's item id, "" for none.
func itemID(id string) string {
	if id == "" {
		return ""
	}
	return media.ID(media.SourceServer, id)
}
