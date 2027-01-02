package app

// Podcasts: shows and their episodes, on YouTube Music and Spotify, the
// shows the user follows, and where they left the episodes.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/spotify"
)

// errSpotifyEpisode is why a Spotify episode doesn't play from YouTube
// Music: no recording of it is there.
var errSpotifyEpisode = errors.New("Spotify's podcasts play only from Spotify: choose “In MixMusic, from Spotify” or “On Spotify Connect” in Settings › Playback")

// errSpotifyEpisodeWebSession is why a Spotify episode doesn't play while
// signed in with a web session that can't stream: no choice in Settings ›
// Playback plays it, a sign-in with a Client ID does.
var errSpotifyEpisodeWebSession = errors.New("Spotify's podcasts play only from Spotify, which a Spotify web session (sp_dc) can't do: sign in with a Client ID in Settings › Accounts")

// errSpotifyShows is why Spotify's podcasts don't show signed out.
var errSpotifyShows = errors.New("sign in to Spotify in Settings › Accounts to open its podcasts")

// PodcastSearch holds the podcasts and episodes each service found.
type PodcastSearch struct {
	YouTube media.PodcastResults `json:"youtube"`
	Spotify media.PodcastResults `json:"spotify"`
	// SpotifySignedIn tells whether Spotify was searched.
	SpotifySignedIn bool `json:"spotifySignedIn"`
	// Errors are the services' errors, for those that failed.
	Errors []string `json:"errors"`
}

// SearchPodcasts searches YouTube Music's podcasts and episodes, unless
// YouTube Music is off, and Spotify's when the user signed in.
func (c *Catalog) SearchPodcasts(ctx context.Context, query string) (PodcastSearch, error) {
	query = strings.TrimSpace(query)
	res := PodcastSearch{YouTube: media.EmptyPodcastResults(), Spotify: media.EmptyPodcastResults(),
		SpotifySignedIn: c.a.spotify.SignedIn(), Errors: []string{}}
	if query == "" {
		return res, nil
	}
	var (
		wg           sync.WaitGroup
		ytErr, spErr error
	)
	if c.a.youtubeMusicOn() {
		wg.Go(func() { res.YouTube, ytErr = c.a.youtube.SearchPodcasts(ctx, query) })
	}
	if res.SpotifySignedIn {
		wg.Go(func() { res.Spotify, spErr = c.a.spotify.SearchPodcasts(ctx, query) })
	}
	wg.Wait()
	if ytErr != nil {
		res.YouTube = media.EmptyPodcastResults()
		res.Errors = append(res.Errors, ytErr.Error())
	}
	if spErr != nil {
		res.Spotify = media.EmptyPodcastResults()
		res.Errors = append(res.Errors, spErr.Error())
	}
	if ytErr != nil && (spErr != nil || !res.SpotifySignedIn) {
		return res, ytErr
	}
	return res, nil
}

// Podcast returns a podcast with its newest episodes, and whether the
// user saved it on its service.
func (c *Catalog) Podcast(ctx context.Context, id string) (media.Podcast, error) {
	source, native, err := media.ParseID(id)
	if err != nil {
		return media.Podcast{}, err
	}
	switch source {
	case media.SourceYouTube:
		return c.a.youtube.Podcast(ctx, native)
	case media.SourceSpotify:
		if !c.a.spotify.SignedIn() {
			return media.Podcast{}, errSpotifyShows
		}
		p, err := c.a.spotify.Show(ctx, native)
		if err == nil {
			p.Saved = c.a.spotifyHas(ctx, spotify.URI("show", native))
		}
		return p, err
	}
	return media.Podcast{}, fmt.Errorf("no podcast %s", id)
}

// MoreEpisodes returns the page of a podcast's episodes that more, the
// podcast's More, reads. show is the podcast, which the episodes name.
func (c *Catalog) MoreEpisodes(ctx context.Context, show media.Ref, more string) (media.EpisodePage, error) {
	source, _, err := media.ParseID(show.ID)
	if err != nil {
		return media.EpisodePage{}, err
	}
	switch source {
	case media.SourceYouTube:
		return c.a.youtube.PodcastEpisodes(ctx, show, more)
	case media.SourceSpotify:
		return c.a.spotify.ShowEpisodes(ctx, show, more)
	}
	return media.EpisodePage{}, fmt.Errorf("no podcast %s", show.ID)
}

// SpotifyEpisodesPlay reports whether Spotify's episodes play, as the
// settings play Spotify: from Spotify, not from YouTube Music, which a
// Spotify that's off plays from too. A web session that can't stream
// plays them neither way: Spotify Connect's Web API refuses its token as
// well (#1514). Spotify Soloist, signed in on its own, plays them whatever
// the session.
func (c *Catalog) SpotifyEpisodesPlay() bool {
	mode := c.a.spotifyPlays(c.a.settings.Get())
	return mode == settings.SpotifyPlaybackSoloist || !c.a.webSessionCantStream() && mode != settings.SpotifyPlaybackMatch
}

// Podcasts returns the podcasts the user follows in MixMusic, the last
// followed first.
func (c *Collection) Podcasts() []media.Podcast { return c.a.library.Podcasts() }

// Follows reports whether the user follows the podcast id in MixMusic.
func (c *Collection) Follows(id string) bool { return c.a.library.Follows(id) }

// SetPodcastFollowed follows a podcast in MixMusic, or stops, and saves it
// to the user's library of its service, or takes it out, when they signed
// in there: that it can't is logged, as for likes, unless the user stops
// following one they followed only there, which then fails.
func (c *Collection) SetPodcastFollowed(ctx context.Context, p media.Podcast, on bool) error {
	here := c.a.library.Follows(p.ID)
	if err := c.a.library.SetFollowed(p, on); err != nil {
		return err
	}
	if !on {
		// Its new episodes go with it (newepisodes.go).
		c.a.newEpisodes.forget(c.a, p.ID)
	}
	_, native, _ := media.ParseID(p.ID)
	var err error
	switch {
	case p.Source == media.SourceYouTube && c.a.youtube.SignedIn() && p.PlaylistID != "":
		err = c.a.youtube.SetSaved(ctx, p.PlaylistID, on)
	case p.Source == media.SourceSpotify && c.a.spotify.SignedIn():
		err = c.a.spotifySave(ctx, spotify.URI("show", native), on)
	}
	switch {
	case err != nil && !on && !here:
		return err
	case err != nil:
		log.Printf("mixmusic: saving a podcast on its service: %v", err)
	}
	return nil
}

// YouTubePodcasts returns the podcasts the user saved on YouTube Music.
func (c *Collection) YouTubePodcasts(ctx context.Context) ([]media.Podcast, error) {
	return c.a.youtube.LibraryPodcasts(ctx)
}

// SpotifyPodcasts returns the shows the user saved on Spotify.
func (c *Collection) SpotifyPodcasts(ctx context.Context) ([]media.Podcast, error) {
	return c.a.spotify.SavedShows(ctx)
}

// Position returns where the user left an episode.
func (c *Collection) Position(id string) (library.Position, bool) { return c.a.positions.Get(id) }

// InProgress returns the episodes the user left partway, the latest
// first, at most limit.
func (c *Collection) InProgress(limit int) []library.Position {
	return c.a.positions.InProgress(limit)
}

// PositionsVersion counts the changes of where episodes were left.
func (c *Collection) PositionsVersion() uint64 { return c.a.positions.Version() }

// SetListeningHidden takes an episode out of Keep listening, keeping
// where it was left, until it plays again, or brings it back.
func (c *Collection) SetListeningHidden(id string, hidden bool) { c.a.positions.SetHidden(id, hidden) }

// SetPlayed marks an episode played, or not played, which forgets where
// it was left.
func (c *Collection) SetPlayed(t media.Track, played bool) {
	c.a.positions.SetPlayed(t, played)
	if played {
		c.a.heardDownloaded(t.ID)
	} else {
		c.a.unheardDownloaded(t.ID)
	}
}

// keepPosition keeps where the episode that plays is, as the player
// reports it each second: not while it loads, at where it starts.
func (a *App) keepPosition(np NowPlaying) { a.keepPlace(np) }

// ResumeAt is where an episode plays from as it becomes current, which
// brings it back to Keep listening, if the user took it out (#647).
func (s playerServices) ResumeAt(t media.Track) time.Duration {
	s.a.positions.SetHidden(t.ID, false)
	return s.a.positions.ResumeAt(t)
}

// episodePages is how many pages of a show NextEpisode reads at most to
// find the episode after one, as #589 asks.
const episodePages = 20

// NextEpisode returns the episode of track's show that came out next after
// it, and that the user hasn't heard, reading up to episodePages of the
// show to find it (#589). ok is false when the show has no such episode,
// as when the one that played is the newest.
func (c *Catalog) NextEpisode(ctx context.Context, track media.Track) (media.Track, bool, error) {
	if track.Episode == nil || track.Episode.Show.ID == "" {
		return media.Track{}, false, nil
	}
	show := track.Episode.Show
	p, err := c.Podcast(ctx, show.ID)
	if err != nil {
		return media.Track{}, false, err
	}
	episodes, more := p.Episodes, p.More
	for page := 1; page < episodePages; page++ {
		if indexOfEpisode(episodes, track.ID) >= 0 || more == "" {
			break
		}
		next, err := c.MoreEpisodes(ctx, show, more)
		if err != nil {
			return media.Track{}, false, err
		}
		episodes = append(episodes, next.Episodes...)
		more = next.More
	}
	after, ok := nextNewer(episodes, track.ID, c.heard)
	return after, ok, nil
}

// heard reports whether the user heard an episode to its end: as the
// service told, or as MixMusic noted where they left it.
func (c *Catalog) heard(t media.Track) bool {
	if pos, ok := c.a.positions.Get(t.ID); ok && pos.Played {
		return true
	}
	return t.Episode != nil && t.Episode.Played
}

// indexOfEpisode is where the episode id is in episodes, or -1.
func indexOfEpisode(episodes []media.Track, id string) int {
	for i, t := range episodes {
		if t.ID == id {
			return i
		}
	}
	return -1
}

// nextNewer returns the episode that came out next after the one at id in
// episodes, which a show's page lists newest first, and that heard doesn't
// report: the nearest one newer that the user hasn't heard. ok is false
// when there is none, or when the page's lists don't hold the episode.
func nextNewer(episodes []media.Track, id string, heard func(media.Track) bool) (media.Track, bool) {
	at := indexOfEpisode(episodes, id)
	if at <= 0 {
		return media.Track{}, false
	}
	for i := at - 1; i >= 0; i-- {
		if !heard(episodes[i]) {
			return episodes[i], true
		}
	}
	return media.Track{}, false
}
