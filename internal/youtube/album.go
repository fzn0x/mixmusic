package youtube

import (
	"context"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Album returns an album with its tracks, by its browse ID (MPREb_…).
func (c *Client) Album(ctx context.Context, browseID string) (media.Album, error) {
	n, err := c.browse(ctx, browseID)
	if err != nil {
		return media.Album{}, err
	}
	return parseAlbum(n, browseID)
}

func parseAlbum(n node, browseID string) (media.Album, error) {
	h := responsiveHeader(n)
	if !h.exists() {
		return media.Album{}, ErrNotFound
	}
	sub := parseByline(h.get("subtitle").runs())
	artists := parseByline(h.get("straplineTextOne").runs()).fallbackArtists()
	album := media.Album{
		ID:         media.ID(media.SourceYouTube, browseID),
		Source:     media.SourceYouTube,
		Title:      h.get("title").text(),
		Artists:    artists,
		Kind:       albumKind(sub.label),
		Year:       sub.year,
		Artwork:    artwork(thumbnailList(h)),
		TrackCount: trackCount(h.get("secondSubtitle").text()),
		URL:        "https://music.youtube.com/browse/" + browseID,
	}
	_, shelf := secondaryShelf(n)
	// Each row's place is its number, from 1, the rows MixMusic leaves out
	// counted.
	album.Tracks = []media.Track{}
	var songs []string // of each of Tracks (songOfRow)
	for i, row := range shelf.get("contents").list() {
		for _, t := range tracksOf(parseItems([]node{row})) {
			t.TrackNumber = i + 1
			songs = append(songs, songOfRow(row.get("musicResponsiveListItemRenderer")))
			album.Tracks = append(album.Tracks, t)
		}
	}
	for _, item := range shelf.get("contents").list() {
		watch := flexRuns(item.get("musicResponsiveListItemRenderer"), 0)
		if len(watch) > 0 {
			if id := watch[0].get("navigationEndpoint", "watchEndpoint", "playlistId").str(); id != "" {
				album.PlaylistID = id
				break
			}
		}
	}
	album.Saved = savedInLibrary(h)
	ref := &media.Ref{ID: album.ID, Name: album.Title}
	for i := range album.Tracks {
		t := &album.Tracks[i]
		if len(t.Artists) == 0 {
			t.Artists = artists
		}
		t.Album = ref
		t.Year = album.Year
		if len(t.Artwork) == 0 {
			t.Artwork = album.Artwork
		}
		album.Explicit = album.Explicit || t.Explicit
		// A row gives its song's length, and may play the song's music video,
		// which has a length and a sound of its own: the album has the song.
		if id := media.ID(media.SourceYouTube, songs[i]); t.Video && songs[i] != "" && id != t.ID {
			if album.Videos == nil {
				album.Videos = map[string]media.Track{}
			}
			album.Videos[id] = *t
			t.ID, t.SongID, t.URL = id, "", "https://music.youtube.com/watch?v="+songs[i]
			t.Video, t.VideoType = false, ""
		}
	}
	if album.TrackCount == 0 {
		album.TrackCount = len(album.Tracks)
	}
	return album, nil
}

// nameSong keeps, on an official music video, the song that the credits of its
// row name, when they name another recording than its own.
func nameSong(t *media.Track, row node) {
	if id := media.ID(media.SourceYouTube, songOfRow(row)); t.OfficialVideo() && id != media.ID(media.SourceYouTube, "") && id != t.ID {
		t.SongID = id
	}
}

// songOfRow returns the video ID of the song of a row, as an album's, which the
// song credits in its menu name whatever the row plays, or "" for a row
// without them.
func songOfRow(row node) string {
	for _, item := range row.get("menu", "menuRenderer", "items").list() {
		id := item.get("menuNavigationItemRenderer", "navigationEndpoint", "browseEndpoint", "browseId").str()
		if song, ok := strings.CutPrefix(id, "MPTC"); ok {
			return song
		}
	}
	return ""
}
