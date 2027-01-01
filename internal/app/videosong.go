package app

// The song of a music video (#1836). An official music video of YouTube Music
// plays as its song while the settings don't show the pictures of music videos
// (player.Songs): the song is found by the credits of the video's row, or a
// search (youtube.Client.SongOf), and kept in video-songs.json in the cache
// folder, as is that a video has none. A video downloaded plays from its
// download.

import (
	"context"
	"errors"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// videoSongsFile keeps the songs of videos, in the cache folder.
const videoSongsFile = "video-songs.json"

// ErrNoOther is returned for a song without an official music video, or a music
// video without a song.
var ErrNoOther = errors.New("YouTube Music has no other recording of this")

// HasOther reports whether t may have another recording to choose, as its song
// or its official music video: those have, and not what someone uploaded. A
// guest of a room hears what its host does.
func (p *Player) HasOther(t media.Track) bool {
	return p.a.keepsQueue() && (t.OfficialVideo() || songHasVideo(t))
}

// OtherOf returns the official music video of a song, or the song of an
// official music video, for the user to have it play instead: ErrNoOther when
// there is none, another error when YouTube Music doesn't answer.
func (p *Player) OtherOf(ctx context.Context, t media.Track) (media.Track, error) {
	a := p.a
	if a.offline() {
		return media.Track{}, player.ErrOffline
	}
	pairs, find, other := &a.songVideos, a.pairOf, func(k keptPair) *media.Track { return k.Video }
	switch {
	case t.OfficialVideo():
		pairs, find, other = &a.videoSongs, a.songOfVideo, func(k keptPair) *media.Track { return k.Song }
	case !songHasVideo(t):
		return media.Track{}, ErrNoOther
	}
	pairs.again(t.ID)
	k, err := find(ctx, t)
	if err != nil {
		return media.Track{}, err
	}
	if o := other(k); o != nil {
		if o.OfficialVideo() {
			// The video of this song plays as it, once the user goes back.
			a.videoSongs.keep(a.pairsFile(videoSongsFile), o.ID, keptPair{At: time.Now().Unix(), Song: &t, Rule: pairsRule})
		}
		return *o, nil
	}
	return media.Track{}, ErrNoOther
}

// NoOther reports whether the song t is known to have no official music
// video: YouTube Music answered so, lately, by the way it is looked for now.
// A song not looked up yet, or whose lookup failed, isn't known, nor any until
// a lookup read the file of pairs (LookUpOther); an official video always has
// its song (#1861).
func (p *Player) NoOther(t media.Track) bool {
	if t.OfficialVideo() || !songHasVideo(t) {
		return false
	}
	k, ok := p.a.songVideos.fresh(t.ID)
	return ok && k.Video == nil
}

// LookUpOther looks up whether the song t has an official music video, unless
// it is kept, for NoOther to tell: as the switch between the song and its
// video shows (#1861). A lookup that failed a moment ago waits, unlike
// OtherOf's, which the user's choice asks for.
func (p *Player) LookUpOther(ctx context.Context, t media.Track) error {
	if t.OfficialVideo() || !songHasVideo(t) {
		return nil
	}
	if p.a.offline() {
		return player.ErrOffline
	}
	_, err := p.a.pairOf(ctx, t)
	return err
}

// LookAgain has the video of the song t looked up at once, though its lookup
// failed a moment ago: as the network comes back (#1861).
func (p *Player) LookAgain(t media.Track) { p.a.songVideos.again(t.ID) }

// songOfVideo is the pair of video and its song, looked up unless it is kept.
func (a *App) songOfVideo(ctx context.Context, video media.Track) (keptPair, error) {
	return a.videoSongs.of(ctx, a.pairsFile(videoSongsFile), video, a.youtube.SongOf, func(k *keptPair, song *media.Track) { k.Song = song })
}

var _ player.Songs = playerServices{}

var _ player.Points = playerServices{}

// PointIn is the time of to at which its music is where from's is at at, as
// the switch between Song and Video goes on (#1866): from a song to its
// official music video, the point where the song is in it, and back, the
// song's time of the video's, or its start in the video's opening scene. It
// uses where the song was measured to start in its video, as the lyrics of
// music videos do, and starts that measurement where none is kept, for the
// next time, without waiting for it, where measure is set: not offline, nor
// while one runs for them. The measurement is the video's, as its lyrics are
// timed by it: a lookup of them meanwhile knows it under way, and they are
// looked up again as it ends.
func (s playerServices) PointIn(from, to media.Track, at time.Duration, measure bool) (time.Duration, bool) {
	a := s.a
	song, video := from, to
	switch {
	case !from.OfficialVideo() && to.OfficialVideo():
	case from.OfficialVideo() && !to.OfficialVideo():
		song, video = to, from
	default:
		return at, false
	}
	ctx := context.Background()
	if !measure || a.offline() {
		ctx = withoutTiming(ctx)
	}
	k, state := a.timingFor(ctx, video.ID, video, song)
	if state != timingFound {
		return at, false
	}
	if from.ID == song.ID {
		return k.shift() + time.Duration(float64(at)*k.speed()), true
	}
	return max(time.Duration(float64(at-k.shift())/k.speed()), 0), true
}

// KnownSong is the song that plays in place of video, as kept. Following the
// host of a room, a guest plays what the host does; a video that is downloaded,
// or whose song doesn't play without the network while it is gone, plays itself.
func (s playerServices) KnownSong(video media.Track) (*media.Track, bool) {
	a := s.a
	if a.room.following.Load() {
		return nil, true
	}
	if _, ok := a.downloads.Lookup(video.ID); ok {
		return nil, true
	}
	k, known := a.videoSongs.known(a.pairsFile(videoSongsFile), video.ID)
	if a.offline() && (k.Song == nil || !a.playsOffline(*k.Song)) {
		return nil, true
	}
	return k.Song, known
}

// SongOf is KnownSong that looks for the song, waiting at most songWait.
func (s playerServices) SongOf(ctx context.Context, video media.Track) *media.Track {
	if song, known := s.KnownSong(video); known {
		return song
	}
	ctx, cancel := context.WithTimeout(ctx, songWait)
	defer cancel()
	k, err := s.a.songOfVideo(ctx, video)
	if err != nil {
		return nil // the video plays, and the log tells why
	}
	return k.Song
}
