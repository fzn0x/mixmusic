package app

// Saving tracks of every service to a playlist on YouTube Music or Spotify
// (#640), as Up next's Save does with the queue: a new playlist, private,
// or one the user may change, which leaves out the tracks it holds
// already, unless they're added anyway. YouTube Music takes a Spotify
// track as its recording there, found first; Spotify takes its own tracks
// alone; neither takes a file on this computer. Saved tells how many went
// in, and why the others didn't.

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// Saved tells what a save of tracks to a playlist came to.
type Saved struct {
	// Playlist is the new playlist, once made; for a playlist that was
	// there, its ID alone.
	Playlist media.Playlist
	// Asked is how many tracks were to go in, and Added how many did.
	Asked, Added int
	// Held are the tracks the playlist held already, which stayed out:
	// SaveOptions.Anyway adds them.
	Held []media.Track
	// NotFound counts the tracks without a recording on YouTube Music,
	// Files the files on this computer, and Others the tracks of other
	// services, which a Spotify playlist can't hold.
	NotFound, Files, Others int
}

// SaveOptions say how a save goes. Its zero value makes a private
// playlist, leaves out the tracks a playlist holds already, and tells
// nothing as it goes.
type SaveOptions struct {
	// Privacy is who may open a new playlist on YouTube Music: Unlisted,
	// anyone with its link, to share it; Private when empty.
	Privacy media.Privacy
	// Anyway adds the tracks the playlist holds already too, a second
	// time.
	Anyway bool
	// Finding, if set, is told how many of the tracks to look for on
	// YouTube Music were looked for, of how many, as they are: from
	// goroutines of their own, one at a time.
	Finding func(done, of int)
	// Sure has a track that couldn't be looked for on YouTube Music, as
	// when the network fails, fail the look, rather than count as not
	// found: a send of a mix kept in step (mixsync.go) would take it out.
	Sure bool
}

// findWorkers is how many tracks are looked for on YouTube Music at once.
const findWorkers = 4

// SaveToNewYouTubePlaylist makes a playlist on YouTube Music named title,
// private unless o says otherwise, of the tracks it can hold, in their
// order. When a write after the first fails, the playlist is made with
// what went in, which Saved tells, and the error says why the rest
// didn't; Saved.Playlist has no ID when it wasn't made.
func (c *Collection) SaveToNewYouTubePlaylist(ctx context.Context, title string, tracks []media.Track, o SaveOptions) (Saved, error) {
	if !c.a.youtube.SignedIn() {
		return Saved{}, errNotSignedIn
	}
	saved, videos, err := c.a.youtubeVideos(ctx, tracks, o.Finding)
	if err != nil {
		return saved, err
	}
	if len(tracks) > 0 && len(videos.ids) == 0 {
		return saved, wordedLater("none of these tracks is on YouTube Music", locales.ExploreNoneOnYouTube, nil)
	}
	privacy := o.Privacy
	if privacy == "" {
		privacy = media.Private
	}
	id, added, err := c.a.youtube.CreatePlaylistOf(ctx, title, videos.ids, privacy)
	if id == "" {
		return saved, err
	}
	saved.Added = added.Added
	saved.Playlist = media.Playlist{
		ID:         media.ID(media.SourceYouTube, id),
		Source:     media.SourceYouTube,
		Title:      strings.TrimSpace(title),
		TrackCount: added.Added,
		Tracks:     []media.Track{},
		Artwork:    []media.Image{},
		Editable:   true,
		Deletable:  true,
		Mine:       true,
		Privacy:    privacy,
		URL:        "https://music.youtube.com/playlist?list=" + id,
	}
	return saved, err
}

// SaveToYouTubePlaylist adds tracks to a playlist on YouTube Music the
// user may change, by its MixMusic ID, those it can hold, in their order:
// those it holds already stay out, unless o says to add them anyway.
func (c *Collection) SaveToYouTubePlaylist(ctx context.Context, playlistID string, tracks []media.Track, o SaveOptions) (Saved, error) {
	if !c.a.youtube.SignedIn() {
		return Saved{}, errNotSignedIn
	}
	list, err := youtubePlaylistID(playlistID)
	if err != nil {
		return Saved{}, err
	}
	saved, videos, err := c.a.youtubeVideos(ctx, tracks, o.Finding)
	saved.Playlist = media.Playlist{ID: playlistID, Source: media.SourceYouTube}
	if err != nil {
		return saved, err
	}
	ids := videos.ids
	if !o.Anyway {
		// What it holds is read first, so that a write of 50 isn't refused
		// for one of them; one it can't read, YouTube refuses them itself.
		if p, err := c.a.wholePlaylist(ctx, playlistID); err == nil {
			in := map[string]bool{}
			for _, t := range p.Tracks {
				if _, id, err := media.ParseID(t.ID); err == nil {
					in[id] = true
				}
			}
			ids = nil
			for _, id := range videos.ids {
				if in[id] {
					saved.Held = append(saved.Held, videos.track[id])
				} else {
					ids = append(ids, id)
				}
			}
		}
	}
	added, err := c.a.youtube.AddVideos(ctx, list, ids, youtube.AddOptions{Anyway: o.Anyway})
	saved.Added = added.Added
	for _, id := range added.Held {
		saved.Held = append(saved.Held, videos.track[id])
	}
	if errors.Is(err, youtube.ErrAlreadyInPlaylist) {
		err = nil
	}
	return saved, err
}

// SaveToNewSpotifyPlaylist makes a playlist on Spotify named title,
// private, of the Spotify tracks of tracks, in their order: Spotify's
// playlists hold its own alone. When an add fails, the playlist is made
// with what went in before, as for SaveToNewYouTubePlaylist.
func (c *Collection) SaveToNewSpotifyPlaylist(ctx context.Context, title string, tracks []media.Track, o SaveOptions) (Saved, error) {
	if !c.a.spotify.SignedIn() {
		return Saved{}, errSignInToCollaborate
	}
	saved, items := spotifyItems(tracks)
	if len(items.uris) == 0 {
		return saved, errSpotifyOnly
	}
	id, link, err := c.a.spotify.CreatePlaylist(ctx, title)
	if err != nil {
		return saved, err
	}
	saved.Playlist = media.Playlist{
		ID:       media.ID(media.SourceSpotify, id),
		Source:   media.SourceSpotify,
		Title:    strings.TrimSpace(title),
		Tracks:   []media.Track{},
		Artwork:  []media.Image{},
		Editable: true,
		Mine:     true,
		Privacy:  media.Private,
		URL:      link,
	}
	saved.Added, err = c.a.spotify.AddItems(ctx, id, items.uris)
	saved.Playlist.TrackCount = saved.Added
	return saved, err
}

// SaveToSpotifyPlaylist adds the Spotify tracks of tracks to a playlist of
// Spotify the user may change, by its MixMusic ID, in their order: those
// it holds already stay out, unless o says to add them anyway.
func (c *Collection) SaveToSpotifyPlaylist(ctx context.Context, playlistID string, tracks []media.Track, o SaveOptions) (Saved, error) {
	native, err := c.spotifyPlaylistID(playlistID)
	if err != nil {
		return Saved{}, err
	}
	saved, items := spotifyItems(tracks)
	saved.Playlist = media.Playlist{ID: playlistID, Source: media.SourceSpotify}
	uris := items.uris
	if !o.Anyway && len(uris) > 0 {
		p, err := c.a.wholePlaylist(ctx, playlistID)
		if err != nil {
			return saved, err
		}
		in := map[string]bool{}
		for _, t := range p.Tracks {
			in[spotify.TrackURI(t)] = true
		}
		uris = nil
		for _, uri := range items.uris {
			if in[uri] {
				saved.Held = append(saved.Held, items.track[uri])
			} else {
				uris = append(uris, uri)
			}
		}
	}
	saved.Added, err = c.a.spotify.AddItems(ctx, native, uris)
	return saved, err
}

// found are the videos of tracks on YouTube Music, in their order, each
// once, and the track of each.
type found struct {
	ids   []string
	track map[string]media.Track
}

// youtubeVideos finds the videos on YouTube Music of tracks, as
// trackVideos does, each once: a video two tracks share goes once, and the
// second is held, as a playlist that holds it already leaves it out. It
// fails only once ctx ended.
func (a *App) youtubeVideos(ctx context.Context, tracks []media.Track, finding func(done, of int)) (Saved, found, error) {
	saved, ids, err := a.trackVideos(ctx, tracks, SaveOptions{Finding: finding})
	if err != nil {
		return saved, found{}, err
	}
	videos := found{track: map[string]media.Track{}}
	for i, id := range ids {
		switch _, twice := videos.track[id]; {
		case id == "":
		case twice:
			saved.Held = append(saved.Held, tracks[i])
		default:
			videos.track[id] = tracks[i]
			videos.ids = append(videos.ids, id)
		}
	}
	return saved, videos, nil
}

// trackVideos finds the video on YouTube Music of each of tracks, in their
// order, that of a Spotify track by its recording there, looking for
// findWorkers at once, as o.Finding tells: "" for one it has none of,
// which saved counts. It fails once ctx ended, and with o.Sure once a
// track couldn't be looked for.
func (a *App) trackVideos(ctx context.Context, tracks []media.Track, o SaveOptions) (Saved, []string, error) {
	saved := Saved{Asked: len(tracks)}
	ids := make([]string, len(tracks))
	var look []int
	for i, t := range tracks {
		switch {
		case t.Source == media.SourceFile:
			saved.Files++
		case t.Source == media.SourceYouTube:
			_, ids[i], _ = media.ParseID(t.ID)
		case t.IsEpisode():
			// A podcast's episode on Spotify has no recording to find.
			saved.NotFound++
		default:
			look = append(look, i)
		}
	}
	if len(look) > 0 {
		var (
			mu     sync.Mutex
			done   int
			wg     sync.WaitGroup
			failed error
		)
		next := make(chan int)
		for range min(findWorkers, len(look)) {
			wg.Go(func() {
				for i := range next {
					id := ""
					var lost error
					if a.matcher != nil {
						rec, err := a.matcher.Match(ctx, tracks[i])
						if err == nil {
							_, id, _ = media.ParseID(rec.ID)
						} else if !errors.Is(err, match.ErrNoMatch) {
							lost = err
						}
					}
					mu.Lock()
					ids[i] = id
					done++
					if failed == nil {
						failed = lost
					}
					if o.Finding != nil {
						o.Finding(done, len(look))
					}
					mu.Unlock()
				}
			})
		}
	feed:
		for _, i := range look {
			select {
			case next <- i:
			case <-ctx.Done():
				break feed
			}
		}
		close(next)
		wg.Wait()
		if err := ctx.Err(); err != nil {
			return saved, nil, err
		}
		if o.Sure && failed != nil {
			return saved, nil, failed
		}
		for _, i := range look {
			if ids[i] == "" {
				saved.NotFound++
			}
		}
	}
	return saved, ids, nil
}

// spotifyOnes are the items of Spotify of tracks, by their URIs, in their
// order, each once, and the track of each.
type spotifyOnes struct {
	uris  []string
	track map[string]media.Track
}

// spotifyItems takes the Spotify tracks of tracks, a track given twice
// once, and counts the others in saved: the files on this computer, and
// those of other services.
func spotifyItems(tracks []media.Track) (Saved, spotifyOnes) {
	saved := Saved{Asked: len(tracks)}
	items := spotifyOnes{track: map[string]media.Track{}}
	for _, t := range tracks {
		switch t.Source {
		case media.SourceFile:
			saved.Files++
		case media.SourceSpotify:
			uri := spotify.TrackURI(t)
			if _, twice := items.track[uri]; twice {
				saved.Held = append(saved.Held, t)
				continue
			}
			items.track[uri] = t
			items.uris = append(items.uris, uri)
		default:
			saved.Others++
		}
	}
	return saved, items
}
