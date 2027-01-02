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
	ShowBrowse(b phoneaudio.Browse) error
	ListenItems(play func(id string)) io.Closer
	Close() error
}

// phoneControls shows what plays in a phone's session, as the lock screen,
// Control Center and the notification show it, and passes on what they and
// the audio session ask: a phone call pauses, and plays again after it.
type phoneControls struct {
	s     PhoneSession
	sub   io.Closer
	items io.Closer
	prev  *Info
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
	// What a car's screen chose of the lists it shows (showBrowse).
	c.items = s.ListenItems(func(id string) {
		ask(Request{Command: PlayItem, Item: id})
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
	}
	return Request{}, false
}

// show shows info, when what the phone shows of it changed: the track, its
// cover, the line sung in place of the artist or the title (#557), or beside
// them (#1814), playing or paused, the rate, or a seek. The phone moves the
// position on by itself, so a second's progress shows nothing new, and
// Android rebuilds the notification once a change.
func (c *phoneControls) show(info *Info) {
	if info == nil {
		c.prev = nil
		c.s.Clear()
		return
	}
	if d := diff(c.prev, info); c.prev != nil && !d.track && !d.playing && !d.seeked && !d.rate && !d.line {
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
	})
	if err != nil {
		log.Printf("mixmusic: the phone's media controls: %v", err)
	}
}

func (c *phoneControls) setWords(w Words) { c.s.SetWords(w) }

// showBrowse shows b on a car's screen: Android Auto's (#1919).
func (c *phoneControls) showBrowse(b Browse) {
	items := func(in []BrowseItem) []phoneaudio.BrowseItem {
		out := make([]phoneaudio.BrowseItem, len(in))
		for i, it := range in {
			out[i] = phoneaudio.BrowseItem{ID: it.ID, Title: it.Title, Artists: it.Artists, Album: it.Album}
		}
		return out
	}
	shown := phoneaudio.Browse{
		UpNextName: b.UpNextName,
		UpNext:     items(b.UpNext),
		RecentName: b.RecentName,
		Recent:     items(b.Recent),
	}
	if b.Current != nil {
		shown.Current = items([]BrowseItem{*b.Current})
	}
	err := c.s.ShowBrowse(shown)
	if err != nil {
		log.Printf("mixmusic: the car's screen: %v", err)
	}
}

func (c *phoneControls) close() {
	c.sub.Close()
	c.items.Close()
	c.s.Clear()
	if err := c.s.Close(); err != nil {
		log.Printf("mixmusic: closing the phone's media controls: %v", err)
	}
}
