package main

import (
	"context"
	"errors"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// Song or video (#1836): the switch of the now playing page, the full-screen
// player and a phone's now playing sheet between a song and its official music
// video, which YouTube Music has as two recordings. Song plays the song's own
// audio with its cover, Video the video's with its picture. It is Show the
// video of music videos of the settings too: official videos play as the
// switch was left, from then on. Show the music video of songs would show the
// picture over the song all the same: Song chooses the song's cover, as the
// picture's own button does (#1856).

// otherWait is how long the switch looks for the other recording.
const otherWait = 15 * time.Second

// hasOther reports whether the switch shows for what plays: a song or an
// official video of YouTube Music, but no live stream.
func (s *shell) hasOther() bool {
	s.followPicture()
	cur, ok := s.st.Current()
	return ok && !s.st.Live && s.svc.Player.HasOther(cur.Track)
}

// asVideo reports whether what plays is an official video that plays as one: a
// video without a song plays with its cover while the settings show no
// pictures, as a song does.
func (s *shell) asVideo() bool {
	cur, ok := s.st.Current()
	return ok && cur.Track.OfficialVideo() && s.set.MusicVideos
}

// songOrVideo is the switch, while what plays has both.
func (s *shell) songOrVideo(key string) {
	if !s.hasOther() {
		return
	}
	shown := 0
	if s.asVideo() {
		shown = 1
	}
	chosen := ui.NewSignal(shown)
	s.segmented(key, locales.NowSongOrVideo(), chosen, func() {
		s.playVideo(chosen.Peek() == 1, func() { chosen.Set(shown) })
	}, locales.TopbarKindSong(), locales.TopbarKindVideo())
}

// playVideo has what plays go on as its official music video, with its
// picture, or as its song. Where YouTube Music has no such video, the song
// plays on and undo runs; where it has no such song, the video plays on with
// its cover.
func (s *shell) playVideo(video bool, undo func()) {
	// The last press is the one that counts, while the first looks for the
	// other recording.
	s.otherAsks++
	ask := s.otherAsks
	cur, ok := s.st.Current()
	if !ok {
		return
	}
	picture := func() {
		if s.set.MusicVideos != video {
			s.toggleVideos()
		}
	}
	swap := func(other media.Track) {
		picture()
		if !video {
			s.chooseSongCover(other, &cur.Track)
		}
		s.p.PlayAs(cur.UID, other)
	}
	switch {
	case cur.Track.OfficialVideo() == video:
		picture()
		if !video {
			// Song again, before the song's video was found.
			s.chooseSongCover(cur.Track, nil)
		}
		return
	case cur.Other != nil:
		swap(*cur.Other)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), otherWait)
		defer cancel()
		other, err := s.svc.Player.OtherOf(ctx, cur.Track)
		s.update(func() {
			if now, ok := s.st.Current(); !ok || now.UID != cur.UID || ask != s.otherAsks {
				return
			}
			switch {
			case err == nil:
				swap(other)
			case !errors.Is(err, app.ErrNoOther):
				undo()
				s.tell(player.Notice{Message: locales.IdentifyErrorOffline(sourceName(media.SourceYouTube)), Error: true})
			case video:
				undo()
				s.tell(notice(locales.NowNoVideo()))
			default:
				picture()
				s.tell(notice(locales.NowNoSong()))
			}
		})
	}()
}
