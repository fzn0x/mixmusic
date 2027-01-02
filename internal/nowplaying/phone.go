package nowplaying

import (
	"io"
	"log"
	"time"

	"github.com/fzn0x/mixmusic/internal/phoneaudio"
)

// The media controls of phones and tablets (nowplaying_phone.go), apart
// from the phone's session itself, so that tests run them on any system
// with a fake.

// Words are what the phone's controls say besides what plays, in the app's
// language.
type Words = phoneaudio.Words

// PhoneSession is the media session of a phone or a tablet, as
// internal/phoneaudio's Session is on iOS and Android.
type PhoneSession interface {
	Listen(ask func(command phoneaudio.Command, position time.Duration)) io.Closer
	SetWords(words Words)
	Show(info phoneaudio.NowPlaying) error
	Clear()
	Close() error
}

// phoneControls shows what plays in a phone's session, as the lock screen,
// Control Center and the notification show it, and passes on what they and
// the audio session ask: a phone call pauses, and plays again after it.
type phoneControls struct {
	s    PhoneSession
	sub  io.Closer
	prev *Info
}

// OpenPhone reaches the controls of s as Open does those of the phone's own
// session: for tests, with a fake, on any system.
func OpenPhone(s PhoneSession, handle func(Request)) *Controls {
	c := newControls()
	c.start(openPhone(s, c.ask), handle)
	return c
}

func openPhone(s PhoneSession, ask func(Request)) *phoneControls {
	c := &phoneControls{s: s}
	c.sub = s.Listen(func(command phoneaudio.Command, position time.Duration) {
		if r, ok := phoneRequest(command, position); ok {
			ask(r)
		}
	})
	return c
}

// phoneRequest is the Request of what the phone's controls ask.
func phoneRequest(command phoneaudio.Command, position time.Duration) (Request, bool) {
	switch command {
	case phoneaudio.CommandPlay:
		return Request{Command: Play}, true
	case phoneaudio.CommandPause:
		return Request{Command: Pause}, true
	case phoneaudio.CommandToggle:
		return Request{Command: Toggle}, true
	case phoneaudio.CommandNext:
		return Request{Command: Next}, true
	case phoneaudio.CommandPrevious:
		return Request{Command: Previous}, true
	case phoneaudio.CommandSeek:
		return Request{Command: Seek, Position: max(position, 0)}, true
	case phoneaudio.CommandLike:
		return Request{Command: Like}, true
	}
	return Request{}, false
}

// show shows info, when what the phone shows of it changed: the track, its
// cover, the line sung in place of the artist or the title (#557), or beside
// them (#1814), playing or paused, the rate, a like, or a seek. The phone
// moves the position on by itself, so a second's progress shows nothing new,
// and Android rebuilds the notification once a change.
func (c *phoneControls) show(info *Info) {
	if info == nil {
		c.prev = nil
		c.s.Clear()
		return
	}
	if d := diff(c.prev, info); c.prev != nil && !d.track && !d.playing && !d.seeked && !d.rate && !d.line && !d.like {
		return
	}
	c.prev = info
	now := time.Now()
	err := c.s.Show(phoneaudio.NowPlaying{
		Title:    info.shownTitle(),
		Artists:  info.shownArtists(),
		Album:    info.Album,
		Line:     info.apartLine(),
		Cover:    info.Cover,
		Duration: info.Duration,
		Position: info.position(now),
		Rate:     info.rate(),
		Playing:  info.Playing,
		Waiting:  info.Waiting,
		Likeable: info.Likeable,
		Liked:    info.Liked,
	})
	if err != nil {
		log.Printf("mixmusic: the phone's media controls: %v", err)
	}
}

func (c *phoneControls) setWords(w Words) { c.s.SetWords(w) }

func (c *phoneControls) close() {
	c.sub.Close()
	c.s.Clear()
	if err := c.s.Close(); err != nil {
		log.Printf("mixmusic: closing the phone's media controls: %v", err)
	}
}
