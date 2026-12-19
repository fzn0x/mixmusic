package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/sources"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// shelfTimeout bounds how long the home page waits for each service.
const shelfTimeout = 15 * time.Second

// Catalog searches and browses every service.
type Catalog struct{ a *App }

// SearchResponse holds what each service found.
type SearchResponse struct {
	YouTube media.SearchResults `json:"youtube"`
	Spotify media.SearchResults `json:"spotify"`
	// SpotifySignedIn tells whether Spotify was searched.
	SpotifySignedIn bool `json:"spotifySignedIn"`
	// Errors are the services' errors, for those that failed.
	Errors []string `json:"errors"`
}

func emptyResults() media.SearchResults {
	return media.SearchResults{Tracks: []media.Track{}, Videos: []media.Track{}, Albums: []media.Album{}, Artists: []media.Artist{}, Playlists: []media.Playlist{}}
}

// Search searches YouTube Music, unless it's off, and Spotify when the
// user signed in, and keeps the query among the recent searches, unless
// it is a link (#614), or a private session keeps the searches (#662).
func (c *Catalog) Search(ctx context.Context, query string) (SearchResponse, error) {
	res, err := c.search(ctx, query)
	if query = strings.TrimSpace(query); err == nil && query != "" && !media.IsLink(query) && !c.a.searchesPrivate() {
		c.a.library.AddSearch(query)
	}
	return res, err
}

// search searches YouTube Music, unless it's off, and Spotify when the
// user signed in: an AI assistant's searches aren't the user's own.
func (c *Catalog) search(ctx context.Context, query string) (SearchResponse, error) {
	query = strings.TrimSpace(query)
	res := SearchResponse{YouTube: emptyResults(), Spotify: emptyResults(), SpotifySignedIn: c.a.spotify.SignedIn(), Errors: []string{}}
	if query == "" {
		return res, nil
	}
	var (
		wg           sync.WaitGroup
		ytErr, spErr error
	)
	if c.a.youtubeMusicOn() {
		wg.Go(func() { res.YouTube, ytErr = c.a.youtube.SearchAll(ctx, query) })
	}
	if res.SpotifySignedIn {
		wg.Go(func() { res.Spotify, spErr = c.a.spotify.Search(ctx, query, c.a.spotifyUserID(ctx)) })
	}
	wg.Wait()
	if ytErr != nil {
		res.YouTube = emptyResults()
		res.Errors = append(res.Errors, ytErr.Error())
	}
	if spErr != nil {
		res.Spotify = emptyResults()
		res.Errors = append(res.Errors, spErr.Error())
	}
	if ytErr != nil && (spErr != nil || !res.SpotifySignedIn) {
		return res, ytErr
	}
	return res, nil
}

// SearchYouTube searches YouTube itself, not its music catalog: the videos
// of the website, as tutorials, vlogs and live streams, which YouTube Music
// doesn't list. It is asked apart from Search, so that a slow or blocked
// youtube.com never holds up a search of the music catalog. While YouTube
// Music is off, it finds nothing.
func (c *Catalog) SearchYouTube(ctx context.Context, query string) (media.SearchResults, error) {
	query = strings.TrimSpace(query)
	if query == "" || !c.a.youtubeMusicOn() {
		return emptyResults(), nil
	}
	return c.a.youtube.SearchWeb(ctx, query)
}

// Suggestions returns what to suggest for what the user typed: YouTube
// Music's searches, songs, albums, artists and playlists, none while it's
// off, or the recent searches while nothing is typed, which a private
// session hides.
func (c *Catalog) Suggestions(ctx context.Context, input string) (media.Suggestions, error) {
	if strings.TrimSpace(input) == "" {
		return media.Suggestions{Searches: (&Collection{c.a}).Searches()}, nil
	}
	if !c.a.youtubeMusicOn() {
		return media.Suggestions{}, nil
	}
	return c.a.youtube.Suggestions(ctx, input)
}

// SpotifyHome returns Spotify's shelves of the home page, made of the
// user's library there, or none while they aren't signed in. The home
// page shows the user's own first, from LocalShelves, then these, then
// YouTube Music's.
func (c *Catalog) SpotifyHome(ctx context.Context) ([]media.Shelf, error) {
	if !c.a.spotify.SignedIn() {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, shelfTimeout)
	defer cancel()
	me, err := c.a.spotifyProfile(ctx)
	if err != nil {
		return nil, err
	}
	return c.a.spotify.Home(ctx, me.ID)
}

// YouTubeHome returns YouTube Music's shelves of the home page: the
// user's own there once they signed in, or none while it's off.
func (c *Catalog) YouTubeHome(ctx context.Context) ([]media.Shelf, error) {
	if !c.a.youtubeMusicOn() {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, shelfTimeout)
	defer cancel()
	return c.a.youtube.Home(ctx)
}

// LocalShelves returns the shelves of what the user played and made, as
// the library has them now, titled in the language the app shows: the
// home page shows them first. Their keys are "recent" and "mixes"; a
// private session that keeps the plays hides the recent ones (#662).
func (c *Catalog) LocalShelves() []media.Shelf {
	var shelves []media.Shelf
	if recent := c.a.library.RecentTracks(16); len(recent) > 0 && !c.a.PlaysPrivate() {
		items := make([]media.Item, len(recent))
		for i := range recent {
			items[i] = media.Item{Kind: media.ItemTrack, Track: &recent[i]}
		}
		shelves = append(shelves, media.Shelf{Title: locales.HomeShelfRecent(), Source: media.SourceLocal, Items: items, Key: "recent"})
	}
	if playlists := c.a.sortedMixes(); len(playlists) > 0 {
		items := make([]media.Item, len(playlists))
		for i := range playlists {
			items[i] = media.Item{Kind: media.ItemPlaylist, Playlist: &playlists[i]}
		}
		shelves = append(shelves, media.Shelf{Title: locales.HomeShelfYourMixes(), Source: media.SourceLocal, Items: items, Key: "mixes"})
	}
	return shelves
}

// Album returns an album with its tracks.
func (c *Catalog) Album(ctx context.Context, id string) (media.Album, error) {
	source, native, err := media.ParseID(id)
	if err != nil {
		return media.Album{}, err
	}
	switch source {
	case media.SourceYouTube:
		return c.a.youtube.Album(ctx, native)
	case media.SourceSpotify:
		a, err := c.a.spotify.Album(ctx, native)
		if err == nil {
			a.Saved = c.a.spotifyHas(ctx, spotify.URI("album", native))
		}
		return a, err
	case media.SourceFile:
		if a, ok := c.a.localFiles.Album(id); ok {
			return a, nil
		}
		return media.Album{}, errors.New(localAlbumGone())
	}
	if apiSource(source) {
		return fromSource(c.a, source, func(s sources.Source) (media.Album, error) { return s.Album(ctx, native) })
	}
	return media.Album{}, fmt.Errorf("no album %s", id)
}

// Artist returns an artist's page.
func (c *Catalog) Artist(ctx context.Context, id string) (media.Artist, error) {
	source, native, err := media.ParseID(id)
	if err != nil {
		return media.Artist{}, err
	}
	switch source {
	case media.SourceYouTube:
		return c.a.youtube.Artist(ctx, native)
	case media.SourceSpotify:
		a, err := c.a.spotify.Artist(ctx, native)
		if err == nil {
			a.Following = c.a.spotifyHas(ctx, spotify.URI("artist", native))
		}
		return a, err
	case media.SourceFile:
		if a, ok := c.a.localFiles.Artist(id); ok {
			return a, nil
		}
		return media.Artist{}, errors.New(localArtistGone())
	}
	if apiSource(source) {
		return fromSource(c.a, source, func(s sources.Source) (media.Artist, error) { return s.Artist(ctx, native) })
	}
	return media.Artist{}, fmt.Errorf("no artist %s", id)
}

// Playlist returns a playlist with its tracks, of any service or made in
// MixMusic: all of them, up to media.MaxTracks, past which it's Cut. A page
// of them that still fails after a few tries fails it.
func (c *Catalog) Playlist(ctx context.Context, id string) (media.Playlist, error) {
	return c.a.wholePlaylist(ctx, id)
}

// playlist returns a playlist with its first page of tracks, which readOn
// reads on from.
func (a *App) playlist(ctx context.Context, id string) (media.Playlist, error) {
	source, native, err := media.ParseID(id)
	if err != nil {
		return media.Playlist{}, err
	}
	switch source {
	case media.SourceYouTube:
		p, err := a.youtube.Playlist(ctx, native)
		// YouTube Music shows a collaborator the page of a playlist they
		// collaborate on without its tools, as to anyone: it offers it to
		// add to, which tells.
		if err == nil && p.Collaborative && !p.Mine && !p.Editable {
			if targets, terr := a.youtube.PlaylistsToAddTo(ctx); terr == nil && targets[native] {
				p.Editable = true
			}
		}
		return p, err
	case media.SourceSpotify:
		p, err := a.spotify.Playlist(ctx, native, a.spotifyUserID(ctx))
		// One of others, whose tracks Spotify doesn't show apps, or one of
		// Spotify's own, which it shows nothing of, keeps the rest of its
		// page, Save among it. Web sessions already include `following` on
		// readable playlists.
		if (errors.Is(err, spotify.ErrPlaylistUnavailable) || errors.Is(err, spotify.ErrPlaylistNotShown) || (err == nil && !a.spotify.IsWebSession())) && !p.Editable {
			p.Saved = a.spotifyHas(ctx, spotify.URI("playlist", native))
		}
		return p, err
	case media.SourceLocal:
		return a.library.Playlist(native)
	}
	if apiSource(source) {
		return fromSource(a, source, func(s sources.Source) (media.Playlist, error) { return s.Playlist(ctx, native) })
	}
	return media.Playlist{}, fmt.Errorf("no playlist %s", id)
}

// songWait is how long a radio waits for YouTube Music to find the song of
// a music video, before it goes on without it.
var songWait = 5 * time.Second

// relayTries is how many of the videos in the radio of an upload without
// a song are looked up for a song to carry on from.
const relayTries = 3

// Radio returns tracks like the one given, to play after it. Spotify
// tracks start the radio of their YouTube Music recording.
//
// YouTube Music makes the radio of a music video out of videos, so a video
// starts the radio of its song. An upload without a song, such as a
// cover, starts the radio of the first song its own radio suggests, or
// when it suggests none, of the song of one of its first videos. When
// there is no such song, or YouTube Music doesn't answer, the video's own
// radio stands. The song of the video that plays is left out, so that it
// isn't heard twice.
//
// While the settings skip the songs the user disliked, the radio leaves
// them out. The songs found through ListenBrainz (#669) never join it:
// autoplay and the Picked for you shelf add them, not a radio the user
// starts.
func (c *Catalog) Radio(ctx context.Context, track media.Track) ([]media.Track, error) {
	tracks, err := c.radioOf(ctx, track)
	if err != nil {
		return tracks, err
	}
	return c.keptOfRadio(tracks), nil
}

// keptOfRadio is tracks, a radio's, without what the settings leave out
// of radios: what they hide (Hidden), as explicit songs and videos (#427),
// music videos (#650) and the songs of artists the user blocked (#649),
// and while they skip the songs the user disliked, those. Autoplay's radios, and plugins', are made of these.
func (c *Catalog) keptOfRadio(tracks []media.Track) []media.Track {
	set := c.a.settings.Get()
	tracks = c.a.hidden().Tracks(tracks)
	if set.SkipDisliked {
		tracks = withoutDisliked(tracks, c.a.library.Disliked())
	}
	return tracks
}

// withoutDisliked leaves out of tracks the songs of disliked: the same
// uploads, and the other uploads of the same songs, which radios take for
// one song.
func withoutDisliked(tracks, disliked []media.Track) []media.Track {
	if len(disliked) == 0 {
		return tracks
	}
	ids := make(map[string]bool, len(disliked))
	songs := make(map[string]bool, len(disliked))
	for _, t := range disliked {
		ids[t.ID] = true
		songs[player.SongKey(t)] = true
	}
	out := make([]media.Track, 0, len(tracks))
	for _, t := range tracks {
		if !ids[t.ID] && !songs[player.SongKey(t)] {
			out = append(out, t)
		}
	}
	return out
}

// radioOf returns YouTube Music's radio of track, or of its recording
// there.
func (c *Catalog) radioOf(ctx context.Context, track media.Track) ([]media.Track, error) {
	seed, err := c.a.matcher.Match(ctx, track)
	if err != nil {
		return nil, err
	}
	skip := []string{track.ID, seed.ID}
	if seed.Video {
		song, err := c.songOf(ctx, seed)
		switch {
		case err == nil:
			tracks, err := c.radio(ctx, song, append(skip, song.ID))
			if err != nil || len(tracks) > 0 {
				return tracks, err
			}
		case errors.Is(err, match.ErrNoMatch):
			tracks, err := c.radio(ctx, seed, skip)
			if err != nil {
				return nil, err
			}
			return c.relay(ctx, tracks, skip), nil
		}
		// The song's radio is empty, or YouTube Music didn't find the
		// song in time: the video's own radio, as before.
	}
	return c.radio(ctx, seed, skip)
}

// radio returns YouTube Music's radio of seed, without the tracks whose
// IDs are in skip.
func (c *Catalog) radio(ctx context.Context, seed media.Track, skip []string) ([]media.Track, error) {
	_, videoID, err := media.ParseID(seed.ID)
	if err != nil {
		return nil, err
	}
	tracks, err := c.a.youtube.Radio(ctx, videoID)
	if err != nil {
		return nil, err
	}
	out := make([]media.Track, 0, len(tracks))
	for _, t := range tracks {
		if !slices.Contains(skip, t.ID) {
			out = append(out, t)
		}
	}
	return out, nil
}

// relay carries on from tracks, the radio of an upload without a song,
// with a radio of songs: the radio of the first song in it, or when it
// has none, of the song of one of its first videos. It returns tracks
// when there is no such song, or that radio is empty, or YouTube Music
// doesn't answer.
func (c *Catalog) relay(ctx context.Context, tracks []media.Track, skip []string) []media.Track {
	if i := slices.IndexFunc(tracks, isSong); i >= 0 {
		if found, err := c.radio(ctx, tracks[i], skip); err == nil && len(found) > 0 {
			return found
		}
		return tracks
	}
	for _, v := range tracks[:min(len(tracks), relayTries)] {
		song, err := c.songOf(ctx, v)
		if errors.Is(err, match.ErrNoMatch) {
			continue
		}
		if err != nil {
			break // no more waits on a YouTube Music that doesn't answer
		}
		found, err := c.radio(ctx, song, skip)
		if err != nil {
			break
		}
		if len(found) > 0 {
			return found
		}
	}
	return tracks
}

// songOf returns the song of a music video, as Matcher.Song finds it,
// waiting at most songWait.
func (c *Catalog) songOf(ctx context.Context, video media.Track) (media.Track, error) {
	ctx, cancel := context.WithTimeout(ctx, songWait)
	defer cancel()
	song, err := c.a.matcher.Song(ctx, video)
	if err != nil && !errors.Is(err, match.ErrNoMatch) && !errors.Is(err, context.Canceled) {
		log.Printf("mixmusic: the song of %s: %v", video.ID, err)
	}
	return song, err
}

func isSong(t media.Track) bool { return !t.Video }

// videoNote is the note of the lyrics of a music video its song's
// synchronized lyrics don't keep time with, whichever lyrics show.
func videoNote() string { return locales.LyricsVideoNotSynced() }

// timeSlack is how much longer or shorter than its song a music video may
// be for the song's synchronized lyrics to keep time with it: YouTube
// Music tells lengths in whole seconds.
const timeSlack = 3 * time.Second

// videoSong returns the song of a music video, for its lyrics, if YouTube
// Music has one.
func (c *Catalog) videoSong(ctx context.Context, video media.Track) (media.Track, bool) {
	if c.a.matcher == nil {
		return media.Track{}, false
	}
	song, err := c.songOf(ctx, video)
	return song, err == nil
}

// keepsTime reports whether lyrics timed for a song keep time with its
// music video: whether the video is as long as the song, give or take
// timeSlack. A longer video, as one that opens with a scene before the
// song, plays every line late. A length nobody tells is taken to fit.
func (c *Catalog) keepsTime(ctx context.Context, video, song media.Track) bool {
	length := time.Duration(video.DurationMs) * time.Millisecond
	if length <= 0 {
		length = c.videoLength(ctx, video)
	}
	if length <= 0 || song.DurationMs <= 0 {
		return true
	}
	off := length - time.Duration(song.DurationMs)*time.Millisecond
	return off.Abs() <= timeSlack
}

// videoLength returns the length of a YouTube video, as YouTube Music's
// radio of it, which starts with it, tells it; 0 when it doesn't, waiting
// at most songWait.
func (c *Catalog) videoLength(ctx context.Context, video media.Track) time.Duration {
	_, id, err := media.ParseID(video.ID)
	if err != nil {
		return 0
	}
	ctx, cancel := context.WithTimeout(ctx, songWait)
	defer cancel()
	tracks, err := c.a.youtube.Radio(ctx, id)
	if err != nil || len(tracks) == 0 || tracks[0].ID != video.ID {
		return 0
	}
	return time.Duration(tracks[0].DurationMs) * time.Millisecond
}

// onlineLyrics returns the lyrics of a track from the sources of lyrics
// that are on, in the user's order (askLyrics), as Lyrics asks them,
// keeping their answers in asked.
func (c *Catalog) onlineLyrics(ctx context.Context, track media.Track, asked *lyricsAsked) (lyrics.Lyrics, error) {
	set := c.a.settings.Get().Lyrics
	kept := lyricsID(track) + " " + c.a.lyricsSetup(set)
	if l, ok := c.a.lyricsMemo.get(kept); ok {
		return l, nil
	}
	// A file of no artist, as a voice memo, is looked for nowhere.
	if localfiles.NoArtist(track) {
		return lyrics.Lyrics{}, lyricsError{locales.LyricsNotFound(), lyrics.ErrNotFound}
	}
	q := lyricsQuery(track)
	q.VideoID = c.videoID(track)
	seen := c.a.lyricsTiming.version.Load()
	l, err := c.askLyrics(ctx, track, q, set, asked, seen)
	if err != nil {
		// A track LRCLIB was too busy to look everywhere for, or that a
		// source out of reach may have, reads the same, but the lyrics
		// panel offers to try again.
		if errors.Is(err, lyrics.ErrNotFound) || errors.Is(err, lyrics.ErrNotFoundYet) {
			return lyrics.Lyrics{}, lyricsError{locales.LyricsNotFound(), err}
		}
		log.Printf("mixmusic: the lyrics of %s: %v", track.ID, err)
		return lyrics.Lyrics{}, lyricsError{locales.LyricsCantLoad(), err}
	}
	ensureLyricsLanguage(&l)
	// A music video's lyrics change once timed to it (lyricsvideo.go).
	if c.a.lyricsStay(track.ID, seen) {
		c.a.lyricsMemo.put(kept, l)
	}
	return l, nil
}

// lrclibLyrics returns LRCLIB's lyrics of a track. Unison looks a music
// video up by its own ID, but LRCLIB has the lyrics of its song, timed for
// the song (#290), which show timed to the video (videoLyrics).
func (c *Catalog) lrclibLyrics(ctx context.Context, track media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
	song, ofSong := media.Track{}, false
	if track.Video && q.VideoID != "" {
		if song, ofSong = c.videoSong(ctx, track); ofSong {
			q = lyricsQuery(song)
		}
	}
	l, err := c.a.lyrics.Get(ctx, q)
	if err == nil && l.Synced && ofSong {
		l = c.videoLyrics(ctx, track, song, l)
	}
	return l, err
}

// lrclibSearch searches LRCLIB for all lyric candidates of track, shifting
// synced candidates to a music video when matched to its song.
func (c *Catalog) lrclibSearch(ctx context.Context, track media.Track, q lyrics.Query) ([]lyrics.Candidate, error) {
	cands, err := c.a.lyrics.Search(ctx, q)
	if err != nil {
		return nil, err
	}
	if track.Video {
		if song, ok := c.videoSong(ctx, track); ok {
			for i := range cands {
				if cands[i].Lyrics.Synced {
					cands[i].Lyrics = c.videoLyrics(ctx, track, song, cands[i].Lyrics)
				}
			}
		}
	}
	return cands, nil
}

// lrclibByID fetches a specific LRCLIB record by ID, shifting synced
// lyrics to a music video when matched to its song.
func (c *Catalog) lrclibByID(ctx context.Context, track media.Track, id string) (lyrics.Lyrics, error) {
	l, err := c.a.lyrics.GetByID(ctx, id)
	if err == nil && l.Synced && track.Video {
		if song, ok := c.videoSong(ctx, track); ok {
			l = c.videoLyrics(ctx, track, song, l)
		}
	}
	return l, err
}

// spotifyLyrics returns Spotify's own lyrics for a Spotify track when the
// user is signed in via a Spotify web session (sp_dc).
func (c *Catalog) spotifyLyrics(ctx context.Context, _ media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
	if c.a.spotify == nil || !c.a.spotify.IsWebSession() || q.SpotifyID == "" {
		return lyrics.Lyrics{}, errNotAsked
	}
	got, err := c.a.spotify.TrackLyrics(ctx, q.SpotifyID)
	if err != nil {
		switch {
		case errors.Is(err, spotify.ErrNotSignedIn):
			return lyrics.Lyrics{}, errNotAsked
		case errors.Is(err, spotify.ErrLyricsNotFound):
			return lyrics.Lyrics{}, lyrics.ErrNotFound
		case errors.Is(err, spotify.ErrLyricsRateLimited):
			return lyrics.Lyrics{}, fmt.Errorf("%w: HTTP 429, asking too fast", lyrics.ErrUnavailable)
		default:
			return lyrics.Lyrics{}, fmt.Errorf("%w: %v", lyrics.ErrUnavailable, err)
		}
	}
	lines := make([]lyrics.Line, len(got.Lines))
	for i, ln := range got.Lines {
		lines[i] = lyrics.Line{TimeMs: ln.StartMs, Text: ln.Words}
	}
	return lyrics.Lyrics{
		Synced:   got.Synced,
		Lines:    lines,
		Source:   "Spotify",
		Language: got.Language,
	}, nil
}

// videoID returns the ID of a track's recording on YouTube, to look its
// lyrics up by: its own, or that of the YouTube Music recording matched
// to it before; "" when there is none yet.
func (c *Catalog) videoID(t media.Track) string {
	yt, ok := t, t.Source == media.SourceYouTube
	if !ok && c.a.matcher != nil {
		yt, ok = c.a.matcher.Matched(t)
	}
	if !ok {
		return ""
	}
	if source, id, err := media.ParseID(yt.ID); err == nil && source == media.SourceYouTube {
		return id
	}
	return ""
}

// lyricsQuery asks for a track: its title without what YouTube adds, as
// "(Official Video)", but with the words that name a version of the song,
// as "(Acoustic Version)", since its lyrics are timed for that version,
// and its first artist.
func lyricsQuery(t media.Track) lyrics.Query {
	q := lyrics.Query{
		Title:    match.VersionTitle(t.Title),
		Duration: time.Duration(t.DurationMs) * time.Millisecond,
		ISRC:     t.ISRC,
	}
	if len(t.Artists) > 0 {
		q.Artist = t.Artists[0].Name
	}
	// A station's album is the station: no album's name.
	if t.Album != nil && t.Source != media.SourceRadio {
		q.Album = t.Album.Name
	}
	if t.Source == media.SourceSpotify {
		if _, native, err := media.ParseID(t.ID); err == nil {
			q.SpotifyID = native
		}
	}
	return q
}

// lyricsError is why a track's lyrics don't show, in the words the lyrics
// panel shows; what it wraps tells a track without lyrics from a failure
// worth trying again.
type lyricsError struct {
	text string
	err  error
}

func (e lyricsError) Error() string { return e.text }
func (e lyricsError) Unwrap() error { return e.err }

// youtubeLyrics returns YouTube Music's lyrics of a track, or of its
// recording there.
func (c *Catalog) youtubeLyrics(ctx context.Context, track media.Track) (lyrics.Lyrics, error) {
	yt, err := c.youtubeRecording(ctx, track)
	if err != nil {
		return lyrics.Lyrics{}, err
	}
	_, videoID, err := media.ParseID(yt.ID)
	if err != nil {
		return lyrics.Lyrics{}, err
	}
	text, source, err := c.a.youtube.Lyrics(ctx, videoID)
	if err != nil {
		return lyrics.Lyrics{}, err
	}
	return lyrics.Plain(text, strings.TrimPrefix(source, "Source: ")), nil
}

// youtubeRecording returns the recording of a track on YouTube: the track
// itself, or the one matched to it there.
func (c *Catalog) youtubeRecording(ctx context.Context, track media.Track) (media.Track, error) {
	if track.Source == media.SourceYouTube {
		return track, nil
	}
	return c.a.matcher.Match(ctx, track)
}

// Explore returns YouTube Music's new albums and singles, trending songs
// and new music videos.
func (c *Catalog) Explore(ctx context.Context) ([]media.Shelf, error) {
	return c.a.youtube.Explore(ctx)
}

// Charts returns YouTube Music's charts: top songs, videos and artists.
func (c *Catalog) Charts(ctx context.Context) ([]media.Shelf, error) {
	return c.a.youtube.Charts(ctx)
}

// Moods returns the moods and the genres to browse YouTube Music by.
func (c *Catalog) Moods(ctx context.Context) ([]youtube.MoodGroup, error) {
	return c.a.youtube.Moods(ctx)
}

// MoodPage is a mood or a genre, with its shelves of playlists.
type MoodPage struct {
	Title   string        `json:"title"`
	Shelves []media.Shelf `json:"shelves"`
}

// Mood returns the page of a mood or a genre, by the params of Moods.
func (c *Catalog) Mood(ctx context.Context, params string) (MoodPage, error) {
	title, shelves, err := c.a.youtube.Mood(ctx, params)
	return MoodPage{Title: title, Shelves: shelves}, err
}

// Related returns what YouTube Music relates to a track: songs, playlists,
// other performances and similar artists. A Spotify track shows what
// relates to its recording on YouTube Music.
func (c *Catalog) Related(ctx context.Context, track media.Track) ([]media.Shelf, error) {
	return c.related(ctx, track, false)
}

// RefreshRelated is Related, asking YouTube Music again past the memo kept
// for the session: a failure leaves the previously memoized shelves alone.
func (c *Catalog) RefreshRelated(ctx context.Context, track media.Track) ([]media.Shelf, error) {
	return c.related(ctx, track, true)
}

func (c *Catalog) related(ctx context.Context, track media.Track, fresh bool) ([]media.Shelf, error) {
	seed, err := c.a.matcher.Match(ctx, track)
	if err != nil {
		return nil, err
	}
	if !fresh {
		if shelves, ok := c.a.related.get(seed.ID); ok {
			return shelves, nil
		}
	}
	_, videoID, err := media.ParseID(seed.ID)
	if err != nil {
		return nil, err
	}
	// A switch of identity while YouTube Music answers clears the memo
	// after it changed who asks: the answer, made for the identity before,
	// isn't kept then (#1369).
	mark := c.a.related.mark()
	shelves, err := c.a.youtube.Related(ctx, videoID)
	if err != nil {
		return nil, err
	}
	c.a.related.putSince(seed.ID, shelves, mark)
	return shelves, nil
}

// localAlbumGone and localArtistGone say why a local album or artist
// doesn't open (and, for the album, why Move to album can't take a song
// into it), naming the phone or tablet, or the computer, its files
// were on.
func localAlbumGone() string {
	if onPhone {
		return locales.LocalAlbumGoneDevice()
	}
	return locales.LocalAlbumGone()
}

func localArtistGone() string {
	if onPhone {
		return locales.LocalArtistGoneDevice()
	}
	return locales.LocalArtistGone()
}
