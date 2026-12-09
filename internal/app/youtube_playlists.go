package app

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// youtubeVideoID returns the video of a track on YouTube Music: its own, or
// that of its recording there for a Spotify track.
func (a *App) youtubeVideoID(ctx context.Context, t media.Track) (string, error) {
	if t.Source != media.SourceYouTube {
		rec, err := a.matcher.Match(ctx, t)
		if err != nil {
			return "", err
		}
		t = rec
	}
	_, id, err := media.ParseID(t.ID)
	return id, err
}

// youtubePlaylistID returns the playlist ID of a playlist of YouTube Music,
// by its MixMusic ID.
func youtubePlaylistID(id string) (string, error) {
	source, native, err := media.ParseID(id)
	if err != nil {
		return "", err
	}
	if source != media.SourceYouTube {
		return "", errors.New("that is not a playlist of YouTube Music")
	}
	return native, nil
}

// CreateYouTubePlaylist makes a playlist on YouTube Music, private to the
// account, of tracks of any service: Spotify tracks go in as their
// recordings on YouTube Music, and those without one stay out. The
// playlist is the user's, to add to and to delete. SaveToNewYouTubePlaylist
// tells how many went in.
func (c *Collection) CreateYouTubePlaylist(ctx context.Context, title string, tracks []media.Track) (media.Playlist, error) {
	return c.createOnYouTube(ctx, title, tracks, media.Private)
}

// createOnYouTube is CreateYouTubePlaylist of a playlist that privacy says
// who may open. A playlist made, of which a write after the first failed,
// comes with the error.
func (c *Collection) createOnYouTube(ctx context.Context, title string, tracks []media.Track, privacy media.Privacy) (media.Playlist, error) {
	saved, err := c.SaveToNewYouTubePlaylist(ctx, title, tracks, SaveOptions{Privacy: privacy})
	return saved.Playlist, err
}

// AddToYouTubePlaylist adds a track of any service to a playlist of the
// user on YouTube Music. One the playlist holds already YouTube refuses,
// which is ErrAlreadyInPlaylist: AddToYouTubePlaylistAnyway adds it again.
func (c *Collection) AddToYouTubePlaylist(ctx context.Context, playlistID string, track media.Track) error {
	return c.addToYouTube(ctx, playlistID, track, c.a.youtube.AddToPlaylist)
}

// addToYouTube adds a track of any service to a playlist of the user on
// YouTube Music with add, by its video there.
func (c *Collection) addToYouTube(ctx context.Context, playlistID string, track media.Track, add func(ctx context.Context, list, video string) error) error {
	if !c.a.youtube.SignedIn() {
		return errNotSignedIn
	}
	list, err := youtubePlaylistID(playlistID)
	if err != nil {
		return err
	}
	video, err := c.a.youtubeVideoID(ctx, track)
	if err != nil {
		return err
	}
	if err = add(ctx, list, video); errors.Is(err, youtube.ErrAlreadyInPlaylist) {
		return ErrAlreadyInPlaylist
	}
	return err
}

// RemoveFromYouTubePlaylist takes a track, as read from the playlist, out
// of a playlist of the user on YouTube Music.
func (c *Collection) RemoveFromYouTubePlaylist(ctx context.Context, playlistID string, track media.Track) error {
	if !c.a.youtube.SignedIn() {
		return errNotSignedIn
	}
	list, err := youtubePlaylistID(playlistID)
	if err != nil {
		return err
	}
	_, video, err := media.ParseID(track.ID)
	if err != nil {
		return err
	}
	return c.a.youtube.RemoveFromPlaylist(ctx, list, track.EntryID, video)
}

// DeleteYouTubePlaylist deletes a playlist the user made on YouTube Music,
// by its MixMusic ID: it goes from YouTube too. Mixes copied from it keep
// their tracks, and the queue its.
func (c *Collection) DeleteYouTubePlaylist(ctx context.Context, playlistID string) error {
	if !c.a.youtube.SignedIn() {
		return errNotSignedIn
	}
	list, err := youtubePlaylistID(playlistID)
	if err != nil {
		return err
	}
	return c.a.youtube.DeletePlaylist(ctx, list)
}

// reportYouTubePlay adds a play of a YouTube Music track to the user's
// history there, when they signed in and keep it on. A private session
// that started while it waits to go keeps it (#662): the app and the
// client check again just before it goes.
func (a *App) reportYouTubePlay(t media.Track) {
	if t.Source != media.SourceYouTube || !a.settings.Get().YouTubeHistory || !a.youtube.SignedIn() || a.PlaysPrivate() {
		return
	}
	_, id, err := media.ParseID(t.ID)
	if err != nil {
		return
	}
	// An episode's play goes with the reports of how much of it is heard.
	if t.IsEpisode() {
		a.countWatchtime(t)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if a.PlaysPrivate() {
			return
		}
		if err := a.youtube.ReportPlay(ctx, id); err != nil && !errors.Is(err, youtube.ErrSessionRejected) {
			log.Printf("mixmusic: adding a play to the YouTube Music history: %v", err)
		}
	}()
}
