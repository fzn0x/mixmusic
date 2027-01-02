package app

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/fzn0x/mixmusic/internal/affinity"
	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/spotify"
)

var errCantBlock = errors.New("an artist that stands for many, or none, can't be blocked")

var errSpotifyOnly = errors.New("only Spotify tracks can be added to a Spotify playlist")

// Collection is the user's library: liked and disliked tracks and
// playlists mixing every service, the history, and their Spotify library.
type Collection struct{ a *App }

// Liked returns the liked tracks, the last liked first.
func (c *Collection) Liked() []media.Track { return c.a.library.Liked() }

// Version counts the changes of the library, as a play or a new mix: what
// a window made of it holds until the version changes.
func (c *Collection) Version() uint64 { return c.a.library.Version() }

// Watch has fn told, from any goroutine, as the library changes, until
// cancel.
func (c *Collection) Watch(fn func()) (cancel func()) { return c.a.library.Watch(fn) }

// LikedIDs returns the IDs of the liked tracks, for lists to show hearts.
func (c *Collection) LikedIDs() []string {
	liked := c.a.library.Liked()
	ids := make([]string, len(liked))
	for i, t := range liked {
		ids[i] = t.ID
	}
	return ids
}

// SetLiked likes or unlikes a track. Spotify tracks are also saved to, or
// removed from, the user's Spotify library when they signed in, and YouTube
// Music tracks liked or unliked on YouTube Music; the scrobbling services
// hear of it as loves, where the settings say to. A song liked joins the
// download of the liked songs at once, when they are downloaded, and
// downloads on its own where the settings say to (#676). Liking a
// disliked track takes the dislike back; the player hears of that from
// the caller.
func (c *Collection) SetLiked(ctx context.Context, track media.Track, liked bool) error {
	if track.Source == media.SourceRadio {
		return nil // a station is no song to like (#924)
	}
	track = c.a.asSong(track)
	return c.afterLike(ctx, track, liked, c.a.library.SetLiked(track, liked))
}

// LikedTime is when the liked song of the track ID id was liked, in Unix
// milliseconds, 0 where it isn't known: for a copy of a song, the song's.
func (c *Collection) LikedTime(id string) int64 { return c.a.library.LikedTime(c.a.songID(id)) }

// RestoreLiked likes a track again as an undo does, keeping the time of
// its like (media.Track.Added) when track has one (#1249).
func (c *Collection) RestoreLiked(ctx context.Context, track media.Track) error {
	added := track.Added
	track = c.a.asSong(track)
	track.Added = added
	return c.afterLike(ctx, track, true, c.a.library.LikeAgain(track))
}

// afterLike tells what hears of a like, once the library kept it, as err
// says.
func (c *Collection) afterLike(ctx context.Context, track media.Track, liked bool, err error) error {
	if err != nil {
		return err
	}
	c.a.teach(func(p *affinity.Profile) { p.Liked(track, liked) })
	c.a.syncYouTubeLike(ctx, track, liked)
	c.a.syncSpotifyLike(ctx, track, liked)
	c.a.syncSourceLike(ctx, track, liked)
	c.a.sendLoves(ctx, track, liked)
	if liked {
		c.a.downloadLike(track)
	}
	return nil
}

// syncSpotifyLike saves a Spotify track to the user's Spotify library, or
// removes it, when they signed in.
func (a *App) syncSpotifyLike(ctx context.Context, track media.Track, liked bool) {
	if track.Source != media.SourceSpotify || !a.spotify.SignedIn() {
		return
	}
	uri := spotify.TrackURI(track)
	var err error
	if liked {
		err = a.spotify.Save(ctx, uri)
	} else {
		err = a.spotify.Remove(ctx, uri)
	}
	if err != nil {
		log.Printf("mixmusic: syncing a like with Spotify: %v", err)
	}
}

// Disliked returns the disliked tracks, the last disliked first.
func (c *Collection) Disliked() []media.Track { return c.a.library.Disliked() }

// SetDisliked dislikes a track, or takes the dislike back, in MixMusic's
// library, and on YouTube Music for its tracks when the user signed in.
// Spotify takes no dislikes: a Spotify track the dislike unliked leaves
// the user's Spotify library, as an unlike does. The player hears of the
// dislike from the caller, which tells it as the user asks.
func (c *Collection) SetDisliked(ctx context.Context, track media.Track, disliked bool) error {
	if track.Source == media.SourceRadio {
		return nil
	}
	track = c.a.asSong(track)
	unliked, err := c.a.library.SetDisliked(track, disliked)
	if err != nil {
		return err
	}
	c.a.syncYouTubeDislike(ctx, track, disliked)
	if unliked {
		c.a.syncSpotifyLike(ctx, track, false)
		c.a.syncSourceLike(ctx, track, false)
		c.a.sendLoves(ctx, track, false)
	}
	return nil
}

// BlockedArtists returns the artists the user blocked, the last blocked
// first (#649).
func (c *Collection) BlockedArtists() []media.BlockedArtist { return c.a.library.BlockedArtists() }

// Blocklist returns the blocklist of the artists the user blocked: the
// same one until a block or an unblock makes another, which windows ask of
// each row they draw, and which is never nil.
func (c *Collection) Blocklist() *media.Blocklist { return c.a.library.Blocklist() }

// IsBlocked reports whether the user blocked the artist a.
func (c *Collection) IsBlocked(a media.Artist) bool { return c.a.library.IsBlocked(a) }

// SetArtistBlocked blocks an artist, or takes the block back, in MixMusic's
// library alone: no service is told. Blocking an artist the user follows in
// MixMusic stops following them there, which unfollowed tells; a
// subscription on YouTube Music or a follow on Spotify stays. The player
// hears of it from the caller. A placeholder such as "Various artists"
// can't be blocked.
func (c *Collection) SetArtistBlocked(a media.Artist, on bool) (unfollowed bool, err error) {
	if on && !media.Blockable(a.Name) {
		return false, errCantBlock
	}
	if err := c.a.library.SetArtistBlocked(media.BlockedArtist{ID: a.ID, Source: a.Source, Name: a.Name}, on); err != nil {
		return false, err
	}
	if on && a.ID != "" && c.FollowsArtist(a.ID) {
		return true, c.SetArtistFollowed(a, false)
	}
	return false, nil
}

// Playlists returns the playlists made in MixMusic, without their tracks,
// as the user sorted them in the Library, the pinned ones first.
func (c *Collection) Playlists() []media.Playlist { return c.a.sortedMixes() }

// Mixes returns the playlists made in MixMusic with their tracks, in no
// set order: what the library search indexes (#922). Don't change them.
func (c *Collection) Mixes() []media.Playlist { return c.a.library.Mixes() }

// localID returns the library's ID of a playlist made in MixMusic.
func localID(id string) (string, error) {
	source, native, err := media.ParseID(id)
	if err != nil || source != media.SourceLocal {
		return "", library.ErrNoPlaylist
	}
	return native, nil
}

// CreatePlaylist makes a playlist, holding tracks.
func (c *Collection) CreatePlaylist(title, description string, tracks []media.Track) (media.Playlist, error) {
	return c.a.library.CreatePlaylist(title, description, c.a.asSongs(tracks))
}

// UpdatePlaylist changes the title and the description of a playlist.
func (c *Collection) UpdatePlaylist(id, title, description string) error {
	native, err := localID(id)
	if err != nil {
		return err
	}
	return c.a.library.UpdatePlaylist(native, title, description)
}

// DeletePlaylist deletes a playlist, and the file of the cover chosen for
// it, if any.
func (c *Collection) DeletePlaylist(id string) error {
	native, err := localID(id)
	if err != nil {
		return err
	}
	cover, _ := c.a.library.PlaylistCover(native)
	if err := c.a.library.DeletePlaylist(native); err != nil {
		return err
	}
	c.a.removeMixCover(cover)
	return nil
}

// AddToPlaylist appends tracks to a playlist made in MixMusic, or to a
// Spotify playlist the user may edit. The tracks added to a mix join its
// download at once, when it is downloaded.
func (c *Collection) AddToPlaylist(ctx context.Context, id string, tracks []media.Track) error {
	source, native, err := media.ParseID(id)
	if err != nil {
		return err
	}
	if source == media.SourceSpotify {
		var uris []string
		for _, t := range tracks {
			if t.Source == media.SourceSpotify {
				_, tid, _ := media.ParseID(t.ID)
				uris = append(uris, spotify.URI("track", tid))
			}
		}
		if len(uris) == 0 {
			return errSpotifyOnly
		}
		return c.a.spotify.AddToPlaylist(ctx, native, uris...)
	}
	native, err = localID(id)
	if err != nil {
		return err
	}
	if err := c.a.library.AddToPlaylist(native, c.a.asSongs(tracks)); err != nil {
		return err
	}
	c.a.downloadMix(id)
	return nil
}

// RemoveFromPlaylist removes the track at index from a playlist.
func (c *Collection) RemoveFromPlaylist(id string, index int) error {
	native, err := localID(id)
	if err != nil {
		return err
	}
	return c.a.library.RemoveFromPlaylist(native, index)
}

// MoveInPlaylist moves the track at from to the position to.
func (c *Collection) MoveInPlaylist(id string, from, to int) error {
	native, err := localID(id)
	if err != nil {
		return err
	}
	return c.a.library.MoveInPlaylist(native, from, to)
}

// ImportPlaylist copies a playlist of a service into a playlist of
// MixMusic, where tracks of other services can join it.
func (c *Collection) ImportPlaylist(ctx context.Context, id string) (media.Playlist, error) {
	p, err := c.a.wholePlaylist(ctx, id)
	if err != nil {
		return media.Playlist{}, err
	}
	return c.a.library.CreatePlaylist(p.Title, p.Description, p.Tracks)
}

// RecordPlay adds a track to the history, once it played long enough to
// count, unless a private session keeps the plays then (#662).
func (c *Collection) RecordPlay(track media.Track) error { return c.RecordPlayHeard(track, 0) }

// RecordPlayHeard is RecordPlay of a play that sounded for heard so far,
// 0 when unknown (#544).
func (c *Collection) RecordPlayHeard(track media.Track, heard time.Duration) error {
	// A station plays on for hours, and what it plays is its own: no
	// history, no Stats (#924).
	if track.Source == media.SourceRadio || !c.a.countsPlay(track) {
		return nil
	}
	err := c.a.library.RecordPlayHeard(c.a.asSong(track), heard)
	c.a.teach(func(p *affinity.Profile) { p.Counted(c.a.asSong(track)) })
	c.a.reportYouTubePlay(track)
	return err
}

// History returns the last plays, the latest first.
func (c *Collection) History(limit int) []library.Play { return c.a.library.History(limit) }

// RemovePlay takes one play, as History returned it, out of the history
// and out of the stats (#662). What YouTube Music and the scrobbling
// services got of it stays there.
func (c *Collection) RemovePlay(p library.Play) error {
	err := c.a.library.RemovePlay(p)
	// The car's screen lists the tracks played last (carscreen.go).
	c.a.carChanged()
	return err
}

// ClearHistory forgets what the user played.
func (c *Collection) ClearHistory() error {
	err := c.a.library.ClearHistory()
	c.a.carChanged()
	// What the profile learned goes with it (#593).
	if c.a.taste != nil {
		c.a.taste.Clear()
	}
	return err
}

// Stats sums up the plays of the last days, or of all time when days is 0.
func (c *Collection) Stats(days int) library.Stats { return c.a.library.Stats(days) }

// StatsOf sums up the plays of a span of the calendar, as a week, a month
// or a year (#544).
func (c *Collection) StatsOf(sp library.Span) library.Stats { return c.a.library.StatsOf(sp) }

// FirstPlayed is when the first play the stats count counted, false
// before any did.
func (c *Collection) FirstPlayed() (time.Time, bool) { return c.a.library.FirstPlayed() }

// RemoveFromStats takes every play of the track of id out of the stats,
// Your year and the Plays sort, and returns how many it took out.
func (c *Collection) RemoveFromStats(id string) (int, error) { return c.a.library.RemoveFromStats(id) }

// RecapYears lists the years the play log has plays in, the latest first.
func (c *Collection) RecapYears() []int { return c.a.library.RecapYears() }

// Recap sums up what the user played in a calendar year.
func (c *Collection) Recap(year int) library.Recap { return c.a.library.Recap(year) }

// Searches returns the recent searches: none while a private session
// keeps the searches, which hides them (#662).
func (c *Collection) Searches() []string {
	if c.a.searchesPrivate() {
		return []string{}
	}
	return c.a.library.Searches()
}

// ClearSearches forgets the recent searches.
func (c *Collection) ClearSearches() error { return c.a.library.ClearSearches() }

// TrackPage is a page of a long list of tracks.
type TrackPage struct {
	Tracks []media.Track `json:"tracks"`
	Total  int           `json:"total"`
}

// SpotifyLikedTracks returns a page of the user's liked songs on Spotify.
func (c *Collection) SpotifyLikedTracks(ctx context.Context, offset int) (TrackPage, error) {
	tracks, total, err := c.a.spotify.SavedTracks(ctx, offset)
	return TrackPage{Tracks: tracks, Total: total}, err
}

// SpotifyPlaylists returns the playlists the user made or follows on
// Spotify.
func (c *Collection) SpotifyPlaylists(ctx context.Context) ([]media.Playlist, error) {
	account := c.a.listAccount(ctx, media.SourceSpotify)
	ps, err := c.a.spotify.MyPlaylists(ctx, c.a.spotifyUserID(ctx))
	keepListed(c.a, ctx, media.SourceSpotify, library.MarkPlaylist, account, ps, err, playlistMark)
	return ps, err
}

// SpotifyAlbums returns the albums the user saved on Spotify.
func (c *Collection) SpotifyAlbums(ctx context.Context) ([]media.Album, error) {
	account := c.a.listAccount(ctx, media.SourceSpotify)
	albums, err := c.a.spotify.SavedAlbums(ctx)
	keepListed(c.a, ctx, media.SourceSpotify, library.MarkAlbum, account, albums, err, albumMark)
	return albums, err
}

// SpotifyArtists returns the artists the user follows on Spotify.
func (c *Collection) SpotifyArtists(ctx context.Context) ([]media.Artist, error) {
	account := c.a.listAccount(ctx, media.SourceSpotify)
	artists, err := c.a.spotify.FollowedArtists(ctx)
	keepListed(c.a, ctx, media.SourceSpotify, library.MarkArtist, account, artists, err, artistMark)
	return artists, err
}
