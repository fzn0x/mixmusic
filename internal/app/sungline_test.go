package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/nowplaying"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// sungRig is a tracker over a track that plays, with lyrics it is given,
// and the lines it told.
type sungRig struct {
	mu     sync.Mutex
	np     NowPlaying
	at     time.Time
	set    settings.Settings
	native bool
	ly     lyrics.Lyrics
	err    error
	asked  int
	told   []sungNow
	t      *sungTracker
}

func newSungRig(ly lyrics.Lyrics) *sungRig {
	r := &sungRig{ly: ly, native: true, at: time.Now()}
	r.set = settings.Default()
	r.set.MediaLyrics = true
	r.np = NowPlaying{Track: &media.Track{ID: "yt:" + "abcdefghijk", Title: "Song"}, Playing: true}
	r.t = &sungTracker{
		wants: func(s settings.Settings, native bool) bool { return s.MediaLyrics && native },
		d: sungDeps{
			view: func() (NowPlaying, time.Time, settings.Settings, bool) {
				r.mu.Lock()
				defer r.mu.Unlock()
				return r.np, r.at, r.set, r.native
			},
			lyrics: func(context.Context, media.Track) (lyrics.Lyrics, error) {
				r.mu.Lock()
				defer r.mu.Unlock()
				r.asked++
				return r.ly, r.err
			},
			offset: func(media.Track, lyrics.Lyrics) time.Duration { return 0 },
			latin:  func(context.Context, lyrics.Lyrics, settings.Lyrics) []string { return nil },
			setup:  func(settings.Settings) string { return "" },
			tell: func(n sungNow) {
				r.mu.Lock()
				r.told = append(r.told, n)
				r.mu.Unlock()
			},
			now: time.Now,
		},
	}
	return r
}

// play reports the player at positionMs, now.
func (r *sungRig) play(positionMs int, playing bool) {
	r.mu.Lock()
	r.np.PositionMs, r.np.Playing, r.at = positionMs, playing, time.Now()
	r.mu.Unlock()
	r.t.update()
}

func (r *sungRig) last() sungNow {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.told) == 0 {
		return sungNow{}
	}
	return r.told[len(r.told)-1]
}

func (r *sungRig) waitLine(t *testing.T, what, line string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); r.last().Line != line; {
		if time.Now().After(deadline) {
			t.Fatalf("%s: the line is %q, want %q", what, r.last().Line, line)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func syncedLyrics(source, url string) lyrics.Lyrics {
	return lyrics.Lyrics{Synced: true, Source: source, SourceURL: url, Lines: []lyrics.Line{
		{TimeMs: 1000, Text: "one"}, {TimeMs: 1500, Text: ""}, {TimeMs: 2000, Text: "two"}, {TimeMs: 600000, Text: "far"}}}
}

// TestSungLineFollowsTheTrack tells each line as it is sung, with the
// panel's lead, wakes for the next, keeps the paused line, plans again at
// a seek, and shows the plain text in a gap and on a blank line.
func TestSungLineFollowsTheTrack(t *testing.T) {
	r := newSungRig(syncedLyrics("LRCLIB", ""))
	defer r.t.close()
	r.play(0, true)
	for deadline := time.Now().Add(time.Second); r.last().Lyrics == "" && time.Now().Before(deadline); {
		time.Sleep(2 * time.Millisecond)
	}
	if r.last().Lyrics != "one\n\ntwo\nfar" || r.last().Credit {
		t.Errorf("told %+v", r.last())
	}
	// 1000 ms less the lead of 250 ms, from 0: about 750 ms.
	start := r.at
	r.waitLine(t, "the first line", "one")
	if d := time.Since(start); d < 600*time.Millisecond || d > 1200*time.Millisecond {
		t.Errorf("the first line came after %v, want about 750 ms", d)
	}
	r.waitLine(t, "a blank line", "")
	r.waitLine(t, "the second line", "two")
	// A pause keeps the line, and no wake follows it.
	r.play(2100, false)
	time.Sleep(100 * time.Millisecond)
	if r.last().Line != "two" {
		t.Errorf("paused on %q", r.last().Line)
	}
	// A seek back plans again.
	r.play(1100, false)
	if r.last().Line != "one" {
		t.Errorf("after a seek back: %q", r.last().Line)
	}
	// Before the first line.
	r.play(100, false)
	if r.last().Line != "" {
		t.Errorf("before the first line: %q", r.last().Line)
	}
}

// TestSungLineSpeedAndTiming wakes by the song's clock: twice as fast, the
// next line comes in half the time; and moves by the timing of every song.
func TestSungLineSpeedAndTiming(t *testing.T) {
	r := newSungRig(syncedLyrics("LRCLIB", ""))
	defer r.t.close()
	r.mu.Lock()
	r.np.Speed = 2
	r.mu.Unlock()
	r.play(0, true)
	start := time.Now()
	r.waitLine(t, "the first line at 2×", "one")
	// (1000 - 500) / 2
	if d := time.Since(start); d > 600*time.Millisecond {
		t.Errorf("at 2× the first line came after %v", d)
	}

	// Timing: 400 ms earlier shows the first line at once at 700 ms.
	r.mu.Lock()
	r.np.Speed = 0
	r.set.LyricsOffset = 400
	r.mu.Unlock()
	r.play(700, false)
	if r.last().Line != "one" {
		t.Errorf("with the lyrics 400 ms earlier: %q", r.last().Line)
	}
}

// TestSungLineStaysPlain keeps the plain text for plain lyrics, none, an
// episode, a track a Spotify device plays, and while the switch is off,
// and restores it when the track changes or the setting turns off.
func TestSungLineStaysPlain(t *testing.T) {
	plain := lyrics.Lyrics{Source: "LRCLIB", Lines: []lyrics.Line{{Text: "a"}, {Text: "b"}}}
	r := newSungRig(plain)
	defer r.t.close()
	r.play(5000, true)
	for deadline := time.Now().Add(time.Second); r.last().Lyrics == "" && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}
	if got := r.last(); got.Line != "" || got.Lyrics != "a\nb" {
		t.Errorf("plain lyrics: %+v", got)
	}

	none := newSungRig(lyrics.Lyrics{})
	none.err = errors.New("no")
	defer none.t.close()
	none.play(5000, true)
	time.Sleep(50 * time.Millisecond)
	if got := none.last(); got.Line != "" || got.Lyrics != "" {
		t.Errorf("no lyrics: %+v", got)
	}

	ep := newSungRig(syncedLyrics("LRCLIB", ""))
	defer ep.t.close()
	ep.np.Track = &media.Track{ID: "yt:episode", Episode: &media.Episode{}}
	ep.play(5000, true)
	time.Sleep(50 * time.Millisecond)
	if ep.asked != 0 {
		t.Error("an episode's lyrics were looked up")
	}

	sp := newSungRig(syncedLyrics("LRCLIB", ""))
	defer sp.t.close()
	sp.native = false
	sp.play(1200, true)
	time.Sleep(50 * time.Millisecond)
	if sp.asked != 0 {
		t.Error("a Spotify device's track was looked up")
	}

	off := newSungRig(syncedLyrics("LRCLIB", ""))
	defer off.t.close()
	off.set.MediaLyrics = false
	off.play(1200, true)
	time.Sleep(50 * time.Millisecond)
	if off.asked != 0 {
		t.Error("lyrics were looked up with the switch off")
	}

	// A line shows, then the track changes, and the line is gone at once.
	on := newSungRig(syncedLyrics("LRCLIB", ""))
	defer on.t.close()
	on.play(1200, false)
	on.waitLine(t, "a line", "one")
	on.mu.Lock()
	on.np.Track = &media.Track{ID: "yt:" + "zzzzzzzzzzz"}
	on.mu.Unlock()
	on.play(1200, false)
	if got := on.told[len(on.told)-1]; got.Line != "" || got.Track != "yt:zzzzzzzzzzz" {
		t.Errorf("another track: %+v", got)
	}
	// And the switch turning off.
	on.mu.Lock()
	on.set.MediaLyrics = false
	on.mu.Unlock()
	on.t.update()
	if got := on.last(); got != (sungNow{}) {
		t.Errorf("switched off: %+v", got)
	}
}

// TestMediaLineCredit keeps the lines of lyrics whose source asks for a
// linked credit out of the media controls, and shows those of the others:
// no other source's lines stand in for them.
func TestMediaLineCredit(t *testing.T) {
	set := settings.Default().Desktop
	set.MediaLyrics = true
	for _, c := range []struct {
		kind string
		ly   lyrics.Lyrics
		want string
	}{
		{"Better Lyrics", syncedLyrics("Better Lyrics", lyrics.BetterLyricsSite), ""},
		{"Unison", syncedLyrics("Unison", lyrics.UnisonURL), ""},
		{"lrc.red", syncedLyrics("lrc.red", lyrics.LrcRedSite+"/s/X"), ""},
		{"a plugin that asks a credit", func() lyrics.Lyrics { l := syncedLyrics("Archive", ""); l.By = "Bo"; return l }(), ""},
		{"LRCLIB", syncedLyrics("LRCLIB", ""), "one"},
		{"QQ Music", syncedLyrics("QQ Music", ""), "one"},
		{"Spotify", syncedLyrics("Spotify", ""), "one"},
		{"YouTube Music", syncedLyrics("YouTube Music", ""), "one"},
		{"captions", syncedLyrics(CaptionsSource, ""), "one"},
		{"a file", syncedLyrics("song.lrc", ""), "one"},
	} {
		r := newSungRig(c.ly)
		r.set.Desktop = set
		r.play(1200, false)
		for deadline := time.Now().Add(time.Second); r.last().Lyrics == "" && time.Now().Before(deadline); {
			time.Sleep(5 * time.Millisecond)
		}
		now := r.last()
		line, whole, _ := mediaLine(now, r.np.Track.ID, set)
		r.t.close()
		if line != c.want || (c.want == "" && whole != "") || (c.want != "" && whole == "") {
			t.Errorf("%s: the media controls show %q with lyrics %q, want line %q", c.kind, line, whole, c.want)
		}
	}
}

func TestMediaLineSettings(t *testing.T) {
	now := sungNow{Track: "a", Line: "x", Lyrics: "x"}
	set := settings.Default().Desktop
	if l, w, _ := mediaLine(now, "a", set); l != "" || w != "" {
		t.Error("shown with the switch off")
	}
	set.MediaLyrics = true
	if l, _, in := mediaLine(now, "a", set); l != "x" || in != nowplaying.LineInArtist {
		t.Errorf("line %q in %v", l, in)
	}
	set.MediaLyricsIn = settings.MediaLyricsTitle
	if _, _, in := mediaLine(now, "a", set); in != nowplaying.LineInTitle {
		t.Errorf("in %v", in)
	}
	if l, _, _ := mediaLine(now, "b", set); l != "" {
		t.Error("a line of another track")
	}
}

// TestMediaLineApart: Android's controls take the line beside the title and
// the artist, whatever a computer's choice is, so that the apps that read the
// two get the song's (#1814).
func TestMediaLineApart(t *testing.T) {
	onAPhone(t)
	was := lineApart
	t.Cleanup(func() { lineApart = was })
	now := sungNow{Track: "a", Line: "x", Lyrics: "x"}
	set := settings.Default().Desktop
	for _, in := range []string{settings.MediaLyricsArtist, settings.MediaLyricsTitle} {
		set.MediaLyricsIn = in
		lineApart = true
		if l, _, at := mediaLine(now, "a", set); l != "x" || at != nowplaying.LineApart {
			t.Errorf("Android, with %s chosen: the line %q in %v", in, l, at)
		}
		lineApart = false
		if l, _, at := mediaLine(now, "a", set); l != "x" || at == nowplaying.LineApart {
			t.Errorf("an iPhone, with %s chosen: the line %q in %v", in, l, at)
		}
	}
}

// TestSungLinePlainSetting leaves no line lit for synced lyrics shown as
// plain text.
func TestSungLinePlainSetting(t *testing.T) {
	r := newSungRig(syncedLyrics("LRCLIB", ""))
	defer r.t.close()
	r.set.LyricsPlain = true
	r.play(1200, false)
	for deadline := time.Now().Add(time.Second); r.last().Lyrics == "" && time.Now().Before(deadline); {
		time.Sleep(2 * time.Millisecond)
	}
	if got := r.last(); got.Line != "" || got.Lyrics == "" {
		t.Errorf("plain: %+v", got)
	}
}
