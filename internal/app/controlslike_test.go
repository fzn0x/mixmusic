package app

import (
	"context"
	"io"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/nowplaying"
	"github.com/fzn0x/mixmusic/internal/phoneaudio"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// heartSession is a phone's media session, as internal/phoneaudio's, whose
// heart a test reads and presses.
type heartSession struct {
	wordedSession
	ask func(phoneaudio.Command, time.Duration)

	mu  sync.Mutex
	now phoneaudio.NowPlaying
}

func (h *heartSession) Listen(ask func(phoneaudio.Command, time.Duration)) io.Closer {
	h.ask = ask
	return io.NopCloser(nil)
}

func (h *heartSession) Show(info phoneaudio.NowPlaying) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.now = info
	return nil
}

// shows waits until the session shows the track title, with a heart or none,
// filled or not.
func (h *heartSession) shows(t *testing.T, what, title string, likeable, liked bool) {
	t.Helper()
	until(t, what, func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.now.Title == title && h.now.Likeable == likeable && h.now.Liked == liked
	})
}

// heartApp is an app on a phone whose media controls have a heart, where on.
func heartApp(t *testing.T, on bool) (*App, *heartSession) {
	t.Helper()
	wasLike, wasPhone := controlsLike, onPhone
	controlsLike, onPhone = on, true
	t.Cleanup(func() { controlsLike, onPhone = wasLike, wasPhone })
	phone := &heartSession{}
	a := newQuietApp(t, func(o *Options) {
		o.Controls = func(handle func(nowplaying.Request)) (*nowplaying.Controls, error) {
			c := nowplaying.OpenPhone(phone, handle)
			t.Cleanup(c.Close)
			return c, nil
		}
	})
	t.Cleanup(a.marking.Wait)
	// A phone's controls show the line sung, whose lyrics would be looked up.
	if err := a.settings.Update(func(s *settings.Settings) error { s.Desktop.NotificationLyrics = false; return nil }); err != nil {
		t.Fatal(err)
	}
	a.setNative(true)
	return a, phone
}

// playing has the app play track, and its controls told of it.
func (h *heartSession) playing(t *testing.T, a *App, track media.Track) {
	t.Helper()
	a.GoPlayer().PlayTracks([]media.Track{track}, 0)
	waitPlayer(t, a.GoPlayer(), track.Title+" playing", func(s player.State) bool {
		cur, ok := s.Current()
		return ok && cur.Track.ID == track.ID
	})
	a.reportControls(NowPlaying{Track: &track, Playing: true})
}

// TestControlsLike has the heart of Android's media controls follow the
// library, liked in the app or with the heart itself, which takes the like
// back too, and a dislike as the app's heart does. It tells of no like in a
// notification of its own, as the like of a shortcut does (#1922).
func TestControlsLike(t *testing.T) {
	a, phone := heartApp(t, true)
	st := a.settings.Get()
	st.Notifications = true
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var notes []string
	was := showNote
	showNote = func(n *mygo.Notification) error {
		mu.Lock()
		defer mu.Unlock()
		notes = append(notes, n.ID())
		return nil
	}
	t.Cleanup(func() {
		a.marking.Wait()
		showNote = was
	})
	noted := func(want ...string) {
		t.Helper()
		a.marking.Wait()
		mu.Lock()
		defer mu.Unlock()
		if !slices.Equal(notes, want) {
			t.Errorf("notified %q, want %q", notes, want)
		}
	}
	tide := media.Track{ID: "yt:tide", Source: media.SourceYouTube, Title: "Tide table"}
	quay := media.Track{ID: "yt:quay", Source: media.SourceYouTube, Title: "Quay"}
	c := &Collection{a}

	phone.playing(t, a, tide)
	phone.shows(t, "a song not liked", tide.Title, true, false)
	if err := c.SetLiked(context.Background(), tide, true); err != nil {
		t.Fatal(err)
	}
	phone.shows(t, "a like made in the app", tide.Title, true, true)

	phone.ask(phoneaudio.CommandLike, 0)
	phone.shows(t, "the like taken back with the heart", tide.Title, true, false)
	if a.IsLiked(tide.ID) {
		t.Error("the library kept the like")
	}
	if err := c.SetDisliked(context.Background(), tide, true); err != nil {
		t.Fatal(err)
	}
	phone.ask(phoneaudio.CommandLike, 0)
	phone.shows(t, "a like with the heart", tide.Title, true, true)
	if !a.IsLiked(tide.ID) || a.IsDisliked(tide.ID) {
		t.Errorf("liked %v, disliked %v, want a like alone", a.IsLiked(tide.ID), a.IsDisliked(tide.ID))
	}
	noted()

	phone.playing(t, a, quay)
	phone.shows(t, "the next song, not liked", quay.Title, true, false)
	phone.playing(t, a, tide)
	phone.shows(t, "the liked song again", tide.Title, true, true)
	a.command(PlayerCommand{Command: CommandLike})
	phone.shows(t, "the like taken back with a shortcut", tide.Title, true, false)
	noted("liked")
}

// TestControlsLikeStation has no heart for a radio station, which is no song
// to like (#924), and likes none when asked.
func TestControlsLikeStation(t *testing.T) {
	a, phone := heartApp(t, true)
	phone.playing(t, a, media.Track{ID: "yt:tide", Source: media.SourceYouTube, Title: "Tide table"})
	phone.shows(t, "a song", "Tide table", true, false)
	phone.playing(t, a, media.Track{ID: "radio:jazz", Source: media.SourceRadio, Title: "Jazz FM"})
	phone.shows(t, "a station", "Jazz FM", false, false)
	a.controlsAsked(nowplaying.Request{Command: nowplaying.Like})
	a.marking.Wait()
	if liked := a.library.Liked(); len(liked) != 0 {
		t.Errorf("liked %v", liked)
	}
}

// TestControlsLikeElsewhere offers no heart to the controls that have none:
// a computer's and an iPhone's.
func TestControlsLikeElsewhere(t *testing.T) {
	a, phone := heartApp(t, false)
	tide := media.Track{ID: "yt:tide", Source: media.SourceYouTube, Title: "Tide table"}
	if err := (&Collection{a}).SetLiked(context.Background(), tide, true); err != nil {
		t.Fatal(err)
	}
	phone.playing(t, a, tide)
	phone.shows(t, "a liked song", tide.Title, false, false)
}
