package app

import (
	"io"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/nowplaying"
	"github.com/fzn0x/mixmusic/internal/phoneaudio"
)

// wordedSession is a phone's media session, as internal/phoneaudio's, which
// keeps what it was told.
type wordedSession struct {
	mu    sync.Mutex
	words []nowplaying.Words
	shown []string
}

func (p *wordedSession) Listen(func(phoneaudio.Command, time.Duration)) io.Closer {
	return io.NopCloser(nil)
}

func (p *wordedSession) SetWords(w nowplaying.Words) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.words = append(p.words, w)
}

func (p *wordedSession) Show(info phoneaudio.NowPlaying) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.shown = append(p.shown, info.Title)
	return nil
}

func (p *wordedSession) Clear()       {}
func (p *wordedSession) Close() error { return nil }

// told waits until the session was told n times what to say, and returns it
// all with the titles shown.
func (p *wordedSession) told(t *testing.T, n int) (words []nowplaying.Words, shown []string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		p.mu.Lock()
		words, shown = slices.Clone(p.words), slices.Clone(p.shown)
		p.mu.Unlock()
		if len(words) >= n {
			return words, shown
		}
		if time.Now().After(deadline) {
			t.Fatalf("told %d words, want %d: %+v", len(words), n, words)
		}
	}
}

// TestControlsWords has Android's notification and its channel named in the
// app's language, and again as it changes (#1921): once a song plays, and
// before any did, as the channel of the last time MixMusic ran is there, and
// so is the home screen's widget, which the start tells at once (#1924).
func TestControlsWords(t *testing.T) {
	wasSpeak, was, lang := controlsSpeak, i18n.Locale(), "en"
	controlsSpeak = true
	i18n.SetLocaleFunc(func() string { return lang })
	t.Cleanup(func() {
		controlsSpeak = wasSpeak
		i18n.SetLocaleFunc(func() string { return was })
	})
	en := nowplaying.Words{Channel: "Playback", Previous: "Previous", Play: "Play", Pause: "Pause", Next: "Next"}
	id := nowplaying.Words{Channel: "Pemutaran", Previous: "Sebelumnya", Play: "Putar", Pause: "Jeda", Next: "Berikutnya"}
	for _, played := range []bool{true, false} {
		lang = "en"
		phone := &wordedSession{}
		a, _, _ := newCastApp(t, nil)
		opened := 0
		a.opts.Controls = func(handle func(nowplaying.Request)) (*nowplaying.Controls, error) {
			opened++
			c := nowplaying.OpenPhone(phone, handle)
			t.Cleanup(c.Close)
			return c, nil
		}
		want := []nowplaying.Words{id}
		if played {
			a.setNative(true)
			a.reportControls(NowPlaying{Track: &media.Track{ID: "yt:tide", Title: "Tide table"}, Playing: true})
			phone.told(t, 1)
			want = []nowplaying.Words{en, id}
		}
		lang = "id"
		a.languageChanged()
		if got, shown := phone.told(t, len(want)); !slices.Equal(got, want) || opened != 1 {
			t.Errorf("played %v: told %+v, want %+v; shown %q, reached %d times", played, got, want, shown, opened)
		}
	}

	// The start, with nothing played.
	lang = "en"
	phone := &wordedSession{}
	started, _, _ := newCastApp(t, nil)
	started.opts.Controls = func(handle func(nowplaying.Request)) (*nowplaying.Controls, error) {
		c := nowplaying.OpenPhone(phone, handle)
		t.Cleanup(c.Close)
		return c, nil
	}
	started.followLanguage()
	if got, shown := phone.told(t, 1); !slices.Equal(got, []nowplaying.Words{en}) || len(shown) != 0 {
		t.Errorf("at the start: told %+v, want %+v; shown %q", got, en, shown)
	}

	// A computer's controls say nothing of MixMusic's own: the language
	// reaches for none, nor does the start.
	controlsSpeak = false
	a, _, _ := newCastApp(t, nil)
	a.opts.Controls = func(func(nowplaying.Request)) (*nowplaying.Controls, error) {
		t.Error("the language reached for a computer's controls")
		return nil, nowplaying.ErrUnsupported
	}
	a.followLanguage()
	a.languageChanged()
}
