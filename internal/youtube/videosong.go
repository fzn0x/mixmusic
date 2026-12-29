package youtube

import (
	"context"
	"slices"

	"github.com/fzn0x/mixmusic/internal/media"
)

// SongOf finds the song of an official music video, which plays in its place
// (#1836): the one its row's credits name (Track.SongID), as its own radio,
// which starts with it, tells of it, else the one MatchSong takes of a search
// of songs for the video's title and first artist. It returns ErrNotFound when
// the video has none.
func (c *Client) SongOf(ctx context.Context, video media.Track) (media.Track, error) {
	if source, id, err := media.ParseID(video.SongID); err == nil && source == media.SourceYouTube {
		tracks, err := c.Radio(ctx, id)
		if err != nil {
			return media.Track{}, err
		}
		if len(tracks) > 0 && tracks[0].ID == video.SongID && !tracks[0].Video {
			return tracks[0], nil
		}
	}
	if len(video.Artists) == 0 {
		return media.Track{}, ErrNotFound
	}
	title := cleanTitle(video.Title)
	items, err := Here{c}.Search(ctx, title+" "+video.Artists[0].Name, FilterSongs)
	if err != nil {
		return media.Track{}, err
	}
	var found []media.Track
	for _, it := range items {
		if it.Track != nil {
			found = append(found, *it.Track)
		}
	}
	if song, ok := MatchSong(video, found); ok {
		return song, nil
	}
	return media.Track{}, ErrNotFound
}

// lyricNoise are the words that a video of the song's own recording adds to its
// title besides videoNoise.
var lyricNoise = map[string]bool{
	"lyric": true, "lyrics": true, "visualizer": true, "visualiser": true, "audio": true, "clip": true, "videoclip": true,
	"officiel": true, "oficial": true, "offizielles": true, "ufficiale": true, "musikvideo": true,
}

// MatchSong picks the song of video, an official music video, among tracks, the
// answer of a search of songs: one of an artist of the video's, whose title is
// the video's once the artists' names, the year of a remaster and what names
// the kind of video are set aside. A live take, a remix, a version or a cover
// has other words in its title, and isn't the song, unless the video is of it.
// Of several, as the explicit song and the clean one, or a single and a longer
// album's, it takes the one marked as the video is, then the closest in length.
func MatchSong(video media.Track, tracks []media.Track) (media.Track, bool) {
	want := titleWords(video.Title, video.Artists)
	if plain := slices.DeleteFunc(slices.Clone(want), func(w string) bool { return lyricNoise[w] }); len(plain) > 0 {
		want = plain
	}
	if len(want) == 0 || len(video.Artists) == 0 {
		return media.Track{}, false
	}
	apart := func(t media.Track) int {
		if t.DurationMs <= 0 || video.DurationMs <= 0 {
			return 0
		}
		return max(t.DurationMs-video.DurationMs, video.DurationMs-t.DurationMs)
	}
	best, ok := media.Track{}, false
	for _, t := range tracks {
		if t.Video || t.IsEpisode() || t.ID == video.ID || !sharesArtist(video.Artists, t.Artists) ||
			!slices.Equal(titleWords(t.Title, video.Artists), want) {
			continue
		}
		marked, had := t.Explicit == video.Explicit, best.Explicit == video.Explicit
		if !ok || marked && !had || marked == had && apart(t) < apart(best) {
			best, ok = t, true
		}
	}
	return best, ok
}
