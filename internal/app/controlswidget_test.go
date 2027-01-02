package app

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/nowplaying"
	"github.com/fzn0x/mixmusic/internal/phoneaudio"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// widgetSession is a wordedSession which also keeps what it was shown last.
type widgetSession struct {
	wordedSession
	now phoneaudio.NowPlaying
}

func (p *widgetSession) Show(info phoneaudio.NowPlaying) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.now = info
	return nil
}

// TestControlsNotKept tells a phone's session that a private session keeps
// what plays private, as it starts in the middle of a song, so that Android's
// home screen widget keeps nothing of it (#1924): nor once the session ends
// while the song is loaded. The next song is kept again.
func TestControlsNotKept(t *testing.T) {
	onAPhone(t)
	phone := &widgetSession{}
	a, p, _ := newCastApp(t, nil)
	a.opts.Controls = func(handle func(nowplaying.Request)) (*nowplaying.Controls, error) {
		c := nowplaying.OpenPhone(phone, handle)
		t.Cleanup(c.Close)
		return c, nil
	}
	// No line sung: its lyrics would be looked up.
	if err := a.settings.Update(func(s *settings.Settings) error {
		s.Desktop.NotificationLyrics = false
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	tide, reef := castTrack("aaaaaaaaaaa"), castTrack("bbbbbbbbbbb")
	shows := func(what string, track media.Track, notKept bool) {
		t.Helper()
		until(t, what, func() bool {
			phone.mu.Lock()
			defer phone.mu.Unlock()
			return phone.now.Title == track.Title && phone.now.NotKept == notKept
		})
	}
	a.setNative(true)
	// The app's player holds the song too: a change of settings has it tell
	// what it holds.
	p.PlayTracks([]media.Track{tide, reef}, 0)
	waitPlayer(t, p, "playing", func(s player.State) bool { return s.Playing })
	a.reportControls(NowPlaying{Track: &tide, Playing: true})
	shows("a song that plays", tide, false)
	if err := a.SetPrivateSession(true); err != nil {
		t.Fatal(err)
	}
	shows("the song in a private session", tide, true)
	if err := a.SetPrivateSession(false); err != nil {
		t.Fatal(err)
	}
	// Nothing is shown anew as the session ends, or it is, still not kept.
	a.reportControls(NowPlaying{Track: &tide})
	until(t, "the song paused after the private session", func() bool {
		phone.mu.Lock()
		defer phone.mu.Unlock()
		return phone.now.Title == tide.Title && !phone.now.Playing
	})
	shows("the song after the private session", tide, true)
	a.reportControls(NowPlaying{Track: &reef, Playing: true})
	shows("the next song", reef, false)
	a.reportControls(NowPlaying{Track: &tide, Playing: true})
	shows("the first song, played again", tide, false)
}

// TestWidgetLinks controls the player with the links Android's home screen
// widget opens MixMusic with, once it no longer runs (PlaybackWidget.kt).
func TestWidgetLinks(t *testing.T) {
	for command, want := range map[phoneaudio.Command]PlayerCommand{
		phoneaudio.CommandPlay:     {Command: CommandPlay},
		phoneaudio.CommandNext:     {Command: CommandNext},
		phoneaudio.CommandPrevious: {Command: CommandPrevious},
	} {
		raw := URLScheme + "://" + string(command)
		if got, ok := controlOf(parseLink(t, raw)); !ok || got != want {
			t.Errorf("%s: %+v, %v, want %+v", raw, got, ok, want)
		}
	}
}
