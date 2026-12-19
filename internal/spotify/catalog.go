package spotify

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

const (
	// searchLimit is the most results of each kind one search returns.
	searchLimit = 10
	// pageLimit is the most items of a page of most lists.
	pageLimit = 50
	// albumPageLimit is the most items of a page of an artist's albums: 10
	// in Spotify's reference since 2026, against 50 for most lists.
	albumPageLimit = 10
	// albumPages is how many pages of an artist's albums Artist reads.
	albumPages = 5
)

// ErrPlaylistUnavailable is returned for playlists whose tracks Spotify
// does not show to apps: those the user neither owns nor collaborates on.
var ErrPlaylistUnavailable = errors.New("spotify only lets apps read the tracks of playlists you own or collaborate on")

// ErrPlaylistNotShown is returned for playlists Spotify answers apps
// nothing of, not even their name: its own, as Today's Top Hits (HTTP 404,
// checked 2026-11-13), and one that doesn't exist.
var ErrPlaylistNotShown = errors.New("spotify shows apps neither its own playlists nor those deleted or made private")

// Profile is the signed-in user.
type Profile struct {
	ID    string        `json:"id"`
	Name  string        `json:"name"`
	Image []media.Image `json:"image"`
}

// Me returns the signed-in user.
func (c *Client) Me(ctx context.Context) (Profile, error) {
	if c.IsWebSession() {
		if p, err := c.gqlMe(ctx); err == nil || errors.Is(err, ErrSignInExpired) || errors.Is(err, ErrInvalidSPDC) {
			return p, err
		}
	}
	var me struct {
		ID          string  `json:"id"`
		DisplayName string  `json:"display_name"`
		Images      []image `json:"images"`
	}
	if err := c.get(ctx, "/me", nil, &me); err != nil {
		return Profile{}, err
	}
	name := me.DisplayName
	if name == "" {
		name = me.ID
	}
	return Profile{ID: me.ID, Name: name, Image: images(me.Images)}, nil
}

// Search returns the tracks, albums, artists and playlists Spotify finds for
// query. Of its playlists, only those Playlist can open for userID, the
// signed-in user: those they own or collaborate on, not the others, of
// which Spotify shows apps no track (ErrPlaylistUnavailable).
func (c *Client) Search(ctx context.Context, query, userID string) (media.SearchResults, error) {
	if c.IsWebSession() {
		return c.gqlSearch(ctx, query, userID)
	}
	var res struct {
		Tracks    paging[*track]    `json:"tracks"`
		Albums    paging[*album]    `json:"albums"`
		Artists   paging[*artist]   `json:"artists"`
		Playlists paging[*playlist] `json:"playlists"`
	}
	q := url.Values{"q": {query}, "type": {"track,album,artist,playlist"}, "limit": {strconv.Itoa(searchLimit)}}
	if err := c.get(ctx, "/search", q, &res); err != nil {
		return media.SearchResults{}, err
	}
	out := media.SearchResults{
		Tracks:    toTracks(res.Tracks.Items, nil),
		Videos:    []media.Track{},
		Albums:    []media.Album{},
		Artists:   []media.Artist{},
		Playlists: []media.Playlist{},
	}
	for _, a := range res.Albums.Items {
		if a != nil {
			out.Albums = append(out.Albums, toAlbum(a))
		}
	}
	for _, a := range res.Artists.Items {
		if a != nil {
			out.Artists = append(out.Artists, toArtist(a))
		}
	}
	for _, p := range res.Playlists.Items {
		if p == nil {
			continue
		}
		if converted := toPlaylist(p, userID); converted.Editable {
			out.Playlists = append(out.Playlists, converted)
		}
	}
	return out, nil
}

// Album returns an album with its tracks, up to media.MaxTracks. A page of
// them that fails is asked for again a few times, and then fails the
// album.
func (c *Client) Album(ctx context.Context, id string) (media.Album, error) {
	if c.IsWebSession() {
		return c.gqlAlbum(ctx, id)
	}
	var a album
	if err := c.get(ctx, "/albums/"+url.PathEscape(id), nil, &a); err != nil {
		return media.Album{}, err
	}
	out := toAlbum(&a)
	if a.Tracks == nil {
		return out, nil
	}
	read := func(ctx context.Context, next string) ([]media.Track, string, error) {
		var page paging[*track]
		if err := c.get(ctx, next, nil, &page); err != nil {
			return nil, "", err
		}
		return toTracks(page.Items, &a), page.Next, nil
	}
	for next := a.Tracks.Next; next != "" && len(out.Tracks) < media.MaxTracks; {
		tracks, after, err := media.ReadPage(ctx, read, next)
		if err != nil {
			return media.Album{}, err
		}
		out.Tracks, next = append(out.Tracks, tracks...), after
	}
	if len(out.Tracks) > media.MaxTracks {
		out.Tracks = out.Tracks[:media.MaxTracks]
	}
	// Spotify marks tracks explicit, not albums.
	out.Explicit = slices.ContainsFunc(out.Tracks, func(t media.Track) bool { return t.Explicit })
	return out, nil
}

// Artist returns an artist with their albums and singles, and their most
// popular tracks as search finds them.
func (c *Client) Artist(ctx context.Context, id string) (media.Artist, error) {
	if c.IsWebSession() {
		return c.gqlArtist(ctx, id)
	}
	var a artist
	if err := c.get(ctx, "/artists/"+url.PathEscape(id), nil, &a); err != nil {
		return media.Artist{}, err
	}
	out := toArtist(&a)
	var wg sync.WaitGroup
	wg.Go(func() {
		// The first page says how many there are; the others are read at
		// once, and kept in their order.
		pages := make([][]*album, albumPages)
		first, total, err := c.artistAlbums(ctx, id, 0)
		if err != nil {
			return
		}
		pages[0] = first
		var more sync.WaitGroup
		for i := 1; i < albumPages && i*albumPageLimit < total; i++ {
			more.Go(func() { pages[i], _, _ = c.artistAlbums(ctx, id, i*albumPageLimit) })
		}
		more.Wait()
		for _, page := range pages {
			for _, al := range page {
				if al == nil {
					continue
				}
				if converted := toAlbum(al); converted.Kind == media.AlbumKindAlbum {
					out.Albums = append(out.Albums, converted)
				} else {
					out.Singles = append(out.Singles, converted)
				}
			}
		}
	})
	wg.Go(func() {
		var res struct {
			Tracks paging[*track] `json:"tracks"`
		}
		q := url.Values{"q": {`artist:"` + a.Name + `"`}, "type": {"track"}, "limit": {strconv.Itoa(searchLimit)}}
		if c.get(ctx, "/search", q, &res) != nil {
			return
		}
		for _, t := range toTracks(res.Tracks.Items, nil) {
			for _, r := range t.Artists {
				if r.ID == out.ID {
					out.TopTracks = append(out.TopTracks, t)
					break
				}
			}
		}
	})
	wg.Wait()
	return out, nil
}

// artistAlbums returns the page of an artist's albums and singles from
// offset, and how many they have.
func (c *Client) artistAlbums(ctx context.Context, id string, offset int) ([]*album, int, error) {
	var res paging[*album]
	q := url.Values{"include_groups": {"album,single"}, "limit": {strconv.Itoa(albumPageLimit)}, "offset": {strconv.Itoa(offset)}}
	if err := c.get(ctx, "/artists/"+url.PathEscape(id)+"/albums", q, &res); err != nil {
		return nil, 0, err
	}
	return res.Items, res.Total, nil
}

// Playlist returns a playlist with its first page of tracks. Spotify only
// shows the tracks of playlists the user owns or collaborates on. While it
// has more, More is the address of their next page, which PlaylistPage
// reads.
func (c *Client) Playlist(ctx context.Context, id, userID string) (media.Playlist, error) {
	if c.IsWebSession() {
		return c.gqlPlaylist(ctx, id, userID)
	}
	var p playlist
	if err := c.get(ctx, "/playlists/"+url.PathEscape(id), nil, &p); err != nil {
		var api *APIError
		if errors.As(err, &api) && api.Status == http.StatusNotFound {
			// Its address on Spotify, all there is to tell of it.
			return media.Playlist{ID: media.ID(media.SourceSpotify, id), Source: media.SourceSpotify,
				URL: "https://open.spotify.com/playlist/" + url.PathEscape(id)}, ErrPlaylistNotShown
		}
		return media.Playlist{}, err
	}
	out := toPlaylist(&p, userID)
	if entries := p.entries(); entries != nil {
		out.More = entries.Next
		return out, nil
	}
	if !out.Editable {
		return out, ErrPlaylistUnavailable
	}
	// Spotify gave the playlist without its tracks: their first page is
	// asked for apart.
	var page paging[playlistItem]
	if err := c.get(ctx, "/playlists/"+url.PathEscape(id)+"/items?limit="+strconv.Itoa(pageLimit), nil, &page); err != nil {
		return media.Playlist{}, err
	}
	out.Tracks, out.Unplayable = playlistTracks(page.Items)
	out.More, out.TrackCount = page.Next, max(out.TrackCount, page.Total)
	return out, nil
}

// PlaylistPage returns the tracks of a page of a playlist past its first,
// by the address of More, and the address of the page after it, "" after
// the last. It asks only the API for them.
func (c *Client) PlaylistPage(ctx context.Context, next string) ([]media.Track, string, error) {
	tracks, after, _, err := c.PlaylistPageCounting(ctx, next)
	return tracks, after, err
}

// PlaylistPageCounting is PlaylistPage that also counts the items of the
// page it leaves out, by kind.
func (c *Client) PlaylistPageCounting(ctx context.Context, next string) ([]media.Track, string, media.Unplayable, error) {
	if id, offset, ok := parseGQLPlaylistCursor(next); ok {
		return c.gqlPlaylistPage(ctx, id, offset)
	}
	if !strings.HasPrefix(next, strings.TrimRight(c.BaseURL, "/")+"/") {
		return nil, "", media.Unplayable{}, errors.New("spotify: the next page of the playlist is not the API's")
	}
	var page paging[playlistItem]
	if err := c.get(ctx, next, nil, &page); err != nil {
		return nil, "", media.Unplayable{}, err
	}
	tracks, left := playlistTracks(page.Items)
	return tracks, page.Next, left, nil
}

// MyPlaylists returns the playlists the user made or follows, all of
// them: those of a list that stopped short come with a media.ShortList.
func (c *Client) MyPlaylists(ctx context.Context, userID string) ([]media.Playlist, error) {
	if c.IsWebSession() {
		return c.gqlMyPlaylists(ctx, userID)
	}
	items, err := readList(ctx, c, "/me/playlists", func(p *playlist) string {
		if p == nil {
			return ""
		}
		return p.ID
	})
	if !came(err) {
		return nil, err
	}
	out := []media.Playlist{}
	for _, p := range items {
		out = append(out, toPlaylist(p, userID))
	}
	return out, err
}

// SavedTracks returns a page of the user's liked songs, from offset, and
// how many they have.
func (c *Client) SavedTracks(ctx context.Context, offset int) ([]media.Track, int, error) {
	if c.IsWebSession() {
		return c.gqlSavedTracks(ctx, offset)
	}
	var res paging[struct {
		AddedAt string `json:"added_at"`
		Track   *track `json:"track"`
	}]
	q := url.Values{"limit": {strconv.Itoa(pageLimit)}, "offset": {strconv.Itoa(offset)}}
	if err := c.get(ctx, "/me/tracks", q, &res); err != nil {
		return nil, 0, err
	}
	out := []media.Track{}
	for _, it := range res.Items {
		mt, ok := toTrack(it.Track, nil)
		if !ok {
			continue
		}
		// The time the user saved it, which Spotify tells (#1249).
		if at, err := time.Parse(time.RFC3339, it.AddedAt); err == nil {
			mt.Added = at.UnixMilli()
		}
		out = append(out, mt)
	}
	return out, res.Total, nil
}

// SavedAlbums returns the albums the user saved, all of them: those of a
// list that stopped short come with a media.ShortList.
func (c *Client) SavedAlbums(ctx context.Context) ([]media.Album, error) {
	if c.IsWebSession() {
		return c.gqlSavedAlbums(ctx)
	}
	items, err := readList(ctx, c, "/me/albums", func(it savedAlbum) string {
		if it.Album == nil {
			return ""
		}
		return it.Album.ID
	})
	if !came(err) {
		return nil, err
	}
	return savedAlbums(items), err
}

// FollowedArtists returns the artists the user follows, all of them, a
// page at a time by the cursor of the page before, each tried again on
// media.PageWaits past the first: those of a list that stopped short, at
// a page that fails, a page of nothing or of nothing new, or a cursor
// that doesn't move, come with a media.ShortList.
func (c *Client) FollowedArtists(ctx context.Context) ([]media.Artist, error) {
	if c.IsWebSession() {
		return c.gqlFollowedArtists(ctx)
	}
	l := &listReading[*artist]{id: func(a *artist) string {
		if a == nil {
			return ""
		}
		return a.ID
	}, seen: map[string]bool{}}
	total, after := 0, ""
	var end error
	for page := 0; ; page++ {
		var res struct {
			Artists paging[*artist] `json:"artists"`
		}
		q := url.Values{"type": {"artist"}, "limit": {strconv.Itoa(pageLimit)}}
		if after != "" {
			q.Set("after", after)
		}
		read := func(ctx context.Context) error {
			res.Artists = paging[*artist]{}
			return c.get(ctx, "/me/following", q, &res)
		}
		if page == 0 {
			if err := read(ctx); err != nil {
				return nil, err
			}
			total = res.Artists.Total
		} else if end = media.TryPage(ctx, read); end != nil {
			break
		}
		more, stop := l.take(res.Artists)
		if cursor := res.Artists.Cursors.After; more && (cursor == "" || cursor == after) {
			more, stop = false, errListEnded
		} else {
			after = cursor
		}
		if !more {
			end = stop
			break
		}
	}
	out := []media.Artist{}
	for _, a := range l.items {
		out = append(out, toArtist(a))
	}
	return out, shortList(len(out), total, end)
}

// RecentlyPlayed returns the tracks the user played last on Spotify.
func (c *Client) RecentlyPlayed(ctx context.Context) ([]media.Track, error) {
	var res paging[struct {
		Track *track `json:"track"`
	}]
	if err := c.get(ctx, "/me/player/recently-played", url.Values{"limit": {strconv.Itoa(pageLimit)}}, &res); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var tracks []*track
	for _, it := range res.Items {
		if it.Track != nil && !seen[it.Track.ID] {
			seen[it.Track.ID] = true
			tracks = append(tracks, it.Track)
		}
	}
	return toTracks(tracks, nil), nil
}

// TopTracks returns the tracks the user played most lately.
func (c *Client) TopTracks(ctx context.Context) ([]media.Track, error) {
	var res paging[*track]
	q := url.Values{"limit": {"20"}, "time_range": {"short_term"}}
	if err := c.get(ctx, "/me/top/tracks", q, &res); err != nil {
		return nil, err
	}
	return toTracks(res.Items, nil), nil
}

// Home returns shelves made of the user's Spotify library: their
// playlists, recent and top tracks, and saved albums, of the playlists
// and albums the first page alone, so that Home doesn't wait. Shelves
// whose requests fail are left out; once all of them failed, the error
// tells why.
func (c *Client) Home(ctx context.Context, userID string) ([]media.Shelf, error) {
	if c.IsWebSession() {
		return c.gqlHome(ctx, userID)
	}
	var (
		playlists   []media.Playlist
		recent, top []media.Track
		albums      []media.Album
		errs        [4]error
		wg          sync.WaitGroup
	)
	wg.Go(func() { playlists, errs[0] = c.homePlaylists(ctx, userID) })
	wg.Go(func() { recent, errs[1] = c.RecentlyPlayed(ctx) })
	wg.Go(func() { top, errs[2] = c.TopTracks(ctx) })
	wg.Go(func() { albums, errs[3] = c.homeAlbums(ctx) })
	wg.Wait()
	if errs[0] != nil && errs[1] != nil && errs[2] != nil && errs[3] != nil {
		return nil, errs[0]
	}

	shelves := []media.Shelf{}
	// Each shelf's key names its kind, which Home keeps it by.
	add := func(key, title string, items []media.Item) {
		if len(items) > 0 {
			shelves = append(shelves, media.Shelf{Title: title, Source: media.SourceSpotify, Items: items, Key: key})
		}
	}
	add("recent", "Recently played on Spotify", trackItems(recent))
	add("top", "Your top tracks", trackItems(top))
	var items []media.Item
	for i := range playlists {
		items = append(items, media.Item{Kind: media.ItemPlaylist, Playlist: &playlists[i]})
	}
	add("playlists", "Your Spotify playlists", items)
	items = nil
	for i := range albums {
		items = append(items, media.Item{Kind: media.ItemAlbum, Album: &albums[i]})
	}
	add("albums", "Saved albums", items)
	return shelves, nil
}

func trackItems(tracks []media.Track) []media.Item {
	items := make([]media.Item, len(tracks))
	for i := range tracks {
		items[i] = media.Item{Kind: media.ItemTrack, Track: &tracks[i]}
	}
	return items
}

// URI returns the Spotify URI of an item of a kind ("track", "album",
// "artist" or "playlist") from its ID in the API.
func URI(kind, id string) string { return "spotify:" + kind + ":" + id }

// joinURIs joins at most 40 URIs, the most the library endpoints take.
func joinURIs(uris []string) string {
	if len(uris) > 40 {
		uris = uris[:40]
	}
	return strings.Join(uris, ",")
}
