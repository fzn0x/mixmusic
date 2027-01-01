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

// otherLook is where the switch was put for the entry uid, until that plays: on
// the video, or on the song. videos is whether the setting shows the videos, as
// far as followVideos knows.
type otherLook struct {
	uid           string
	video, videos bool
}

// stands reports whether look is of what plays.
func (s *shell) stands(look otherLook) bool {
	cur, ok := s.st.Current()
	return ok && look.uid == cur.UID
}

// followVideos calls off what the switch looks for once the user chooses against
// it by the setting, here, in another window or in settings.json. Once the videos
// show again, the command has none to bring back.
func (s *shell) followVideos() {
	ui.Watch(func() bool { return s.prefs.Get().MusicVideos }, func(on, _ bool) {
		if on {
			s.hidVideo = ""
		}
		look := s.otherLook.Peek()
		switch {
		case look.uid == "", on == look.videos:
			// Told late, it is as it was when the switch was put there.
		case on == look.video:
			look.videos = on
			s.otherLook.Set(look)
		default:
			s.otherAsks++
			s.otherLook.Set(otherLook{})
		}
	})
}

// onVideo reports whether the switch is on Video, which look had it put on.
func (s *shell) onVideo(look otherLook) bool {
	if s.stands(look) {
		return look.video
	}
	return s.asVideo()
}

// songOrVideo is the switch, while what plays has both. Wherever it shows, it
// stays where it was put while it looks for the other recording.
func (s *shell) songOrVideo(key string) {
	if !s.hasOther() {
		return
	}
	at := func(look otherLook) int {
		if s.onVideo(look) {
			return 1
		}
		return 0
	}
	chosen := ui.NewSignal(at(s.otherLook.Peek()))
	ui.Watch(s.otherLook.Get, func(look, _ otherLook) { chosen.Set(at(look)) })
	// As it shows, the switch looks up whether the song has a video, again
	// for each song that plays, and once the network comes back; not while
	// the router keeps the page it's in hidden. The full-screen player and a
	// phone's sheet are made only while they show.
	pg := s.cur
	ui.Watch(func() lookedFor {
		s.play.Get()
		again := s.videoAgain.Get()
		if pg != nil && !s.showsPage(pg) {
			return lookedFor{}
		}
		cur, _ := s.st.Current()
		return lookedFor{uid: cur.UID, again: again}
	}, func(a, _ lookedFor) {
		if a.uid != "" {
			s.lookForVideo()
		}
	})
	// What the app keeps greys Video once a lookup has read it, from the file
	// and without the network; the answer of one tells it by noVideo too.
	none := func(i int) bool {
		s.play.Get()
		cur, ok := s.st.Current()
		return i == 1 && ok && !cur.Track.OfficialVideo() && cur.Other == nil && (s.noVideo.Get() == cur.UID || s.svc.Player.NoOther(cur.Track))
	}
	s.segmentedOff(key, locales.NowSongOrVideo(), chosen, func() {
		s.playVideo(chosen.Peek() == 1, func() {})
	}, none, locales.NowNoVideo(), locales.TopbarKindSong(), locales.TopbarKindVideo())
}

// lookForVideo looks up whether the song that plays has an official video, as
// the switch shows for it, once for each entry: Video is greyed for a song
// known to have none (#1861). What the app keeps answers at once; an answer
// for an entry that no longer plays, or a lookup that failed, greys nothing.
func (s *shell) lookForVideo() {
	cur, ok := s.st.Current()
	if !ok || cur.Track.OfficialVideo() || cur.Other != nil || !s.hasOther() {
		return
	}
	uid, track := cur.UID, cur.Track
	if s.videoAsked == uid || s.svc.Player.NoOther(track) {
		return
	}
	s.videoAsked = uid
	startLoad(func() {
		ctx, cancel := context.WithTimeout(context.Background(), otherWait)
		defer cancel()
		err := s.svc.Player.LookUpOther(ctx, track)
		s.update(func() {
			defer videoLooked()
			switch cur, ok := s.st.Current(); {
			case errors.Is(err, player.ErrOffline):
				// Asked again once the network comes back (videoAgain).
				if s.videoAsked == uid {
					s.videoAsked = ""
				}
			case err == nil && ok && cur.UID == uid && s.svc.Player.NoOther(track):
				s.noVideo.Set(uid)
			}
		})
	})
}

// lookedFor is what the switch looks up for: the entry that plays, while the
// switch shows, and the times the network came back.
type lookedFor struct {
	uid   string
	again int
}

// videoLooked runs once a lookup of lookForVideo has answered: tests wait
// for it.
var videoLooked = func() {}

// playVideo has what plays go on as its official music video, with its
// picture, or as its song. Where YouTube Music has no such video, the song
// plays on; where it has no such song, the video plays on with its cover.
// Where it doesn't answer, what plays does, and unanswered runs.
func (s *shell) playVideo(video bool, unanswered func()) {
	// The last press is the one that counts, while the first looks for the
	// other recording.
	s.otherAsks++
	ask := s.otherAsks
	cur, ok := s.st.Current()
	if !ok {
		s.otherLook.Set(otherLook{})
		return
	}
	done := func() {
		if ask == s.otherAsks {
			s.otherLook.Set(otherLook{})
		}
	}
	picture := func() {
		if s.set.MusicVideos != video {
			s.toggleVideos()
		}
	}
	if cur.Track.OfficialVideo() == video {
		done()
		picture()
		if !video {
			// Song again, before the song's video was found.
			s.chooseSongCover(cur.Track, nil)
		}
		return
	}
	look := otherLook{uid: cur.UID, video: video, videos: s.set.MusicVideos}
	s.otherLook.Set(look)
	swap := func(other media.Track) {
		// The player refuses one that the settings hide, and tells why.
		if !s.neverPlays(other) {
			picture()
			if !video {
				s.chooseSongCover(other, &cur.Track)
			}
		}
		s.p.PlayAs(cur.UID, other)
		// Once it plays, or was refused.
		go func() {
			s.p.Await()
			s.update(done)
		}()
	}
	if cur.Other != nil {
		swap(*cur.Other)
		return
	}
	startLoad(func() {
		ctx, cancel := context.WithTimeout(context.Background(), otherWait)
		defer cancel()
		other, err := s.svc.Player.OtherOf(ctx, cur.Track)
		s.update(func() {
			if ask != s.otherAsks {
				return
			}
			// A guest of a room joined meanwhile hears what its host does.
			wanted := s.stands(look) && s.svc.Player.HasOther(cur.Track)
			if wanted && err == nil {
				swap(other)
				return
			}
			done()
			switch {
			case !wanted:
			case !errors.Is(err, app.ErrNoOther):
				unanswered()
				s.tell(player.Notice{Message: locales.IdentifyErrorOffline(sourceName(media.SourceYouTube)), Error: true})
			case video:
				s.noVideo.Set(look.uid)
				s.tell(notice(locales.NowNoVideo()))
			default:
				picture()
				s.tell(notice(locales.NowNoSong()))
			}
		})
	})
}
