package app

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// sayRig is an app whose main window and mini player tell what they say, and
// whose lyrics are ly.
type sayRig struct {
	*notes
	main, mini chan string
	ly         lyrics.Lyrics
	err        error
}

func newSayRig(t *testing.T, change func(*settings.Settings)) *sayRig {
	t.Helper()
	h := &sayRig{notes: newNotes(t), main: make(chan string, 16), mini: make(chan string, 16)}
	set := h.a.settings.Get()
	change(&set)
	if err := h.a.settings.Set(set); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.a.OnSay(h.a.main, func(text string) { h.main <- text }))
	t.Cleanup(h.a.OnSay(h.a.mini, func(text string) { h.mini <- text }))
	h.a.sung.d.lyrics = func(context.Context, media.Track) (lyrics.Lyrics, error) { return h.ly, h.err }
	h.a.sung.d.anew, h.a.controls.lines.d.lyrics = h.a.sung.d.lyrics, h.a.sung.d.lyrics
	t.Cleanup(h.a.closeSung)
	return h
}

// play reports a track of 3:45 at positionMs, paused.
func (h *sayRig) play(positionMs int) {
	(&Player{h.a}).Report(NowPlaying{PositionMs: positionMs, DurationMs: 224_500,
		Track: &media.Track{ID: "yt:tide", Title: "Tide table", Artists: []media.Ref{{Name: "Ana Testwood"}, {Name: "Bo Fieldfare"}}}})
}

// sing reports the track id playing on from positionMs.
func (h *sayRig) sing(id string, positionMs int) {
	(&Player{h.a}).Report(NowPlaying{PositionMs: positionMs, DurationMs: 224_500, Playing: true, Track: &media.Track{ID: id, Title: "Tide table"}})
}

// says waits for the texts want on win, in order, then for any more until none
// comes for a moment.
func says(t *testing.T, what string, win chan string, want ...string) {
	t.Helper()
	var got []string
	for range want {
		select {
		case text := <-win:
			got = append(got, text)
		case <-time.After(5 * time.Second):
		}
	}
	for more := true; more; {
		select {
		case text := <-win:
			got = append(got, text)
		case <-time.After(60 * time.Millisecond):
			more = false
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s: it says %q, not %q", what, got, want)
	}
}

// TestSayPlaying says what plays through the window in front, and shows it in a
// notification while another app is, though Notifications is off: a global
// shortcut asked for it (#1612).
func TestSayPlaying(t *testing.T) {
	h := newSayRig(t, func(s *settings.Settings) { s.Notifications = false })
	if got := h.a.PlayingSaid(); got != "Nothing is playing" {
		t.Errorf("with nothing playing, it says %q", got)
	}
	h.play(83_900)
	const want = "Tide table, Ana Testwood, Bo Fieldfare, 1:23 of 3:45"
	h.front.Store(h.a.main)
	h.a.globalCommand("player.sayPlaying")
	says(t, "the main window in front", h.main, want)
	h.front.Store(h.a.mini)
	h.a.globalCommand("player.sayPlaying")
	says(t, "the mini player in front", h.mini, want)
	h.want(t, "a window in front")
	h.front.Store(nil)
	h.a.globalCommand("player.sayPlaying")
	h.want(t, "another app in front", "say")
	says(t, "another app in front", h.main)
	if title, body := h.a.playingWords(); title != "Tide table" || body != "Ana Testwood, Bo Fieldfare, 1:23 of 3:45" {
		t.Errorf("the notification says %q over %q", title, body)
	}
	(&Player{h.a}).Report(NowPlaying{PositionMs: 61_000, Live: true, Track: &media.Track{ID: "yt:live", Title: "Harbour radio"}})
	if got := h.a.PlayingSaid(); got != "Harbour radio, 1:01" {
		t.Errorf("a live stream says %q", got)
	}
}

// TestSayLine says the line sung now, with the lyrics' source where it asks to
// be credited, or why there is none (#1612).
func TestSayLine(t *testing.T) {
	h := newSayRig(t, func(*settings.Settings) {})
	want := func(what, line string) {
		t.Helper()
		if got := h.a.LineSaid(); got != line {
			t.Errorf("%s: it says %q, not %q", what, got, line)
		}
	}
	want("nothing plays", "Nothing is playing")
	h.ly = syncedLyrics("LRCLIB", "")
	h.play(0)
	want("before the first line", "No words are being sung right now")
	h.play(1000)
	want("on a line", "one")
	h.play(1500)
	want("on a blank line", "No words are being sung right now")
	h.ly = syncedLyrics("Unison", lyrics.UnisonURL)
	h.play(2100)
	want("lyrics whose source asks to be credited", "two, Lyrics from Unison")
	if got := LyricsCredit(h.ly, true); got != "Lyrics from Unison ("+lyrics.UnisonURL+")" {
		t.Errorf("a notification credits %q", got)
	}
	h.ly = h.ly.Untimed()
	want("lyrics without times", "These lyrics have no times")
	h.ly = lyrics.Lyrics{Instrumental: true}
	want("an instrumental", "This track is instrumental.")
	h.err = lyrics.ErrNotFound
	want("no lyrics", ErrorText(lyrics.ErrNotFound))
}

// TestReadTracks says each track as it starts through the window in front, once,
// and leaves it to the notification while another app is in front (#1612). It is
// on at first, and stays off for who turned it off (#1822).
func TestReadTracks(t *testing.T) {
	h := newSayRig(t, func(*settings.Settings) {})
	h.front.Store(h.a.main)
	h.start()
	says(t, "a track starts", h.main, "Made-up song, Nobody")
	h.want(t, "a window in front")
	switched := func(on bool) {
		t.Helper()
		set := h.a.settings.Get()
		set.ReadTracks = on
		if err := h.a.settings.Set(set); err != nil {
			t.Fatal(err)
		}
	}
	switched(false)
	h.start()
	says(t, "switched off", h.main)
	switched(true)
	h.front.Store(nil)
	h.start()
	says(t, "another app in front", h.main)
	h.want(t, "another app in front", "now-playing")
	// A phone's app in the background says nothing, then or as it comes back.
	h.front.Store(h.a.main)
	h.a.voice.away.Store(true)
	h.start()
	says(t, "a phone's app in the background", h.main)
	h.a.voice.away.Store(false)
	says(t, "a phone's app back in front", h.main)
}

// TestReadLyrics says each line as it comes, two that say the same too, through
// the window in front, with the lyrics' source beside the first it says of each
// track where it asks to be credited. The media controls show none of it (#1612).
func TestReadLyrics(t *testing.T) {
	h := newSayRig(t, func(s *settings.Settings) { s.ReadTracks, s.ReadLyrics = false, true })
	h.front.Store(h.a.main)
	unison := lyrics.Lyrics{Synced: true, Source: "Unison", SourceURL: lyrics.UnisonURL, Lines: []lyrics.Line{
		{TimeMs: 10_000, Text: "low water"}, {TimeMs: 20_000, Text: "low water"}, {TimeMs: 30_000, Text: "♪"}, {TimeMs: 40_000, Text: "home"},
		{TimeMs: 50_000, Text: "again"}}}
	h.ly = unison
	h.play(10_000)
	says(t, "a line the paused track is on, as MixMusic starts", h.main)
	h.sing("yt:tide", 0)
	says(t, "before the first line", h.main)
	h.sing("yt:tide", 10_000)
	says(t, "the first line", h.main, "low water, Lyrics from Unison")
	h.sing("yt:tide", 12_000)
	says(t, "the same line", h.main)
	h.sing("yt:tide", 20_000)
	says(t, "a line that says the same", h.main, "low water")
	h.sing("yt:tide", 19_600)
	h.sing("yt:tide", 20_100)
	says(t, "a report a moment behind the clock", h.main)
	h.sing("yt:tide", 10_000)
	says(t, "a seek back", h.main, "low water")
	h.sing("yt:tide", 30_000)
	says(t, "a stretch without words", h.main)
	h.play(40_000)
	says(t, "a seek while paused", h.main)
	h.sing("yt:tide", 50_000)
	says(t, "playing on", h.main, "again")

	// The first line of the next track is sung while another app is in front:
	// the first that is said names the source, once a track between had none.
	h.front.Store(nil)
	h.ly = syncedLyrics("LRCLIB", "")
	h.sing("yt:other", 1000)
	says(t, "another app in front", h.main)
	h.want(t, "the lines, but for the track that starts", "now-playing")
	h.front.Store(h.a.main)
	h.sing("yt:other", 2000)
	says(t, "a source that asks for no credit", h.main, "two")
	h.ly = unison
	h.front.Store(nil)
	h.sing("yt:tide", 10_000)
	says(t, "the first song again, behind another app", h.main)
	h.front.Store(h.a.main)
	h.sing("yt:tide", 20_000)
	says(t, "the first song again, in front", h.main, "low water, Lyrics from Unison")

	h.a.controls.mu.Lock()
	sung := h.a.controls.sung
	h.a.controls.mu.Unlock()
	if line, whole, _ := mediaLine(sung, "yt:tide", h.a.settings.Get().Desktop); line != "" || whole != "" {
		t.Errorf("the media controls show %q of %q", line, whole)
	}
}

// TestLyricsCreditName names a source in the interface's language, as the
// lyrics panel does.
func TestLyricsCreditName(t *testing.T) {
	was := i18n.Locale()
	i18n.SetLocaleFunc(func() string { return "de" })
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return was }) })
	ly := lyrics.Lyrics{Source: YouTubePageSource, SourceURL: "https://youtu.test/a"}
	if got := LyricsCredit(ly, false); got != "Songtext von YouTube-Video & Kommentare" {
		t.Errorf("it credits %q", got)
	}
}
