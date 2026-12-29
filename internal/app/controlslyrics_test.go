package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/online"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// onAPhone has the test run as on a phone.
func onAPhone(t *testing.T) {
	was := onPhone
	onPhone = true
	t.Cleanup(func() { onPhone = was })
}

// newControlsSources are the sources of lyrics, whose answers are kept, as
// the app keeps them: Unison and LRCLIB both have the track's, synced.
func newControlsSources(t *testing.T) *lyricsSources {
	ls := newLyricsSources(t)
	ls.c.a.lyricsAsked = newMemo[*lyricsAsked](4)
	ls.unison = status(http.StatusOK, unisonSynced)
	ls.lrclib = status(http.StatusOK, lrclibSynced)
	return ls
}

func (ls *lyricsSources) controls(t *testing.T) lyrics.Lyrics {
	t.Helper()
	l, err := ls.c.controlsLyrics(context.Background(), aSong, ls.c.Lyrics)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// TestControlsLyricsStandIn has a phone's notification show LRCLIB's lines
// where the lyrics panel shows Unison's, which ask for a linked credit, and
// asks each source once. A computer's controls keep the panel's.
func TestControlsLyricsStandIn(t *testing.T) {
	ls := newControlsSources(t)
	if l := ls.controls(t); l.Source != "Unison" || ls.lrcAsks.Load() != 0 {
		t.Errorf("on a computer: from %s, LRCLIB asked %d times", l.Source, ls.lrcAsks.Load())
	}
	onAPhone(t)
	for range 2 {
		if l := ls.controls(t); l.Source != "LRCLIB" || l.AsksCredit() || !l.Synced || l.Lines[0].Text != "From LRCLIB" {
			t.Errorf("on a phone: %+v", l)
		}
	}
	if u, l := ls.unisonAsks.Load(), ls.lrcAsks.Load(); u != 1 || l != 1 {
		t.Errorf("Unison was asked %d times and LRCLIB %d, want once each", u, l)
	}
	if l, err := ls.c.Lyrics(context.Background(), aSong); err != nil || l.Source != "Unison" {
		t.Errorf("the lyrics panel shows %s's, %v", l.Source, err)
	}
}

// TestControlsLyricsNoStandIn keeps the panel's lyrics, whose lines stay
// out of the controls, where no other source has synced ones, the user
// switched it off, or the network is gone.
func TestControlsLyricsNoStandIn(t *testing.T) {
	onAPhone(t)
	for name, c := range map[string]struct {
		change func(ls *lyricsSources)
		asks   int32
	}{
		"plain lyrics": {func(ls *lyricsSources) { ls.lrclib = status(http.StatusOK, `{"plainLyrics":"Plain\nfrom LRCLIB"}`) }, 1},
		"switched off": {func(ls *lyricsSources) {
			set := ls.c.a.settings.Get()
			set.LyricsSources = []settings.LyricsSource{{Key: settings.LyricsLRCLIB, Off: true}}
			if err := ls.c.a.settings.Set(set); err != nil {
				t.Fatal(err)
			}
		}, 0},
		"offline": {func(ls *lyricsSources) {
			ls.controls(t) // looks up the panel's, which stay
			ls.lrcAsks.Store(0)
			ls.c.a.lyricsAsked = newMemo[*lyricsAsked](4)
			ls.c.a.online = online.New(func(context.Context) error { return context.DeadlineExceeded })
			if ls.c.a.online.Check(context.Background()) || !ls.c.a.offline() {
				t.Fatal("it isn't offline")
			}
		}, 0},
	} {
		ls := newControlsSources(t)
		youtube := ls.youtube
		ls.youtube = func(w http.ResponseWriter, r *http.Request) {
			t.Errorf("%s: YouTube was asked for %s", name, r.URL.Path)
			youtube(w, r)
		}
		c.change(ls)
		if l := ls.controls(t); l.Source != "Unison" || !l.AsksCredit() {
			t.Errorf("%s: from %q", name, l.Source)
		}
		if n := ls.lrcAsks.Load(); n != c.asks {
			t.Errorf("%s: LRCLIB was asked %d times, want %d", name, n, c.asks)
		}
	}
}

// follow has the app of ls follow the line of track, at positionMs, as it
// plays in the engine.
func (ls *lyricsSources) follow(t *testing.T, track media.Track, positionMs int) {
	t.Helper()
	a := ls.c.a
	a.opts.Controls = noControls
	a.openSung()
	t.Cleanup(a.closeSung)
	a.setNative(true)
	a.reportControls(NowPlaying{Track: &track, PositionMs: positionMs, DurationMs: track.DurationMs})
}

// line is the line the controls show of track, once it is want or a while
// passed.
func (ls *lyricsSources) line(track media.Track, want string) (line string) {
	a := ls.c.a
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		a.controls.mu.Lock()
		sung := a.controls.sung
		a.controls.mu.Unlock()
		if line, _, _ = mediaLine(sung, track.ID, a.settings.Get().Desktop); line == want {
			break
		}
	}
	return line
}

// TestNotificationLineStandsIn shows LRCLIB's line in a phone's controls,
// by the trackers the app has, with the lines read out too, and asks each
// source once.
func TestNotificationLineStandsIn(t *testing.T) {
	onAPhone(t)
	ls := newControlsSources(t)
	set := ls.c.a.settings.Get()
	set.ReadLyrics = true
	if err := ls.c.a.settings.Set(set); err != nil {
		t.Fatal(err)
	}
	ls.follow(t, aSong, 1200)
	if got := ls.line(aSong, "From LRCLIB"); got != "From LRCLIB" {
		t.Errorf("the controls show %q", got)
	}
	if u, l := ls.unisonAsks.Load(), ls.lrcAsks.Load(); u != 1 || l != 1 {
		t.Errorf("Unison was asked %d times and LRCLIB %d, want once each", u, l)
	}
}

// TestSayLineAsksAnew says the line once the sources are back, right after
// they were out of reach.
func TestSayLineAsksAnew(t *testing.T) {
	ls := newControlsSources(t)
	up, down := ls.unison, status(http.StatusBadGateway, unisonDown)
	ls.unison, ls.lrclib = down, status(http.StatusBadGateway, "")
	ls.follow(t, aSong, 1200)
	if got := ls.c.a.LineSaid(); strings.Contains(got, "From Unison") {
		t.Fatalf("with the sources down it says %q", got)
	}
	ls.unison = up
	if got := ls.c.a.LineSaid(); !strings.Contains(got, "From Unison") {
		t.Errorf("with the sources back it says %q", got)
	}
}

// TestControlsLyricsPicked shows no other source's line in place of the
// lyrics the listener picked, or edited.
func TestControlsLyricsPicked(t *testing.T) {
	onAPhone(t)
	for name, pick := range map[string]LyricsPick{
		"picked": {Source: settings.LyricsUnison},
		"edited": {Edited: &lyrics.Lyrics{Synced: true, Source: "Unison", SourceURL: "https://unison.betterlyrics.org", Lines: []lyrics.Line{{TimeMs: 1000, Text: "Corrected"}}}},
	} {
		ls := newControlsSources(t)
		ls.c.a.lyricsPicks = newLyricsPicks(t.TempDir())
		if err := ls.c.PickLyrics(aSong, pick, nil); err != nil {
			t.Fatal(err)
		}
		if l := ls.controls(t); l.Source != "Unison" || !l.AsksCredit() || ls.lrcAsks.Load() != 0 {
			t.Errorf("%s: from %s, LRCLIB asked %d times", name, l.Source, ls.lrcAsks.Load())
		}
	}
	// One of a source switched off since is in effect no more.
	ls := newControlsSources(t)
	ls.c.a.lyricsPicks = newLyricsPicks(t.TempDir())
	if err := ls.c.PickLyrics(aSong, LyricsPick{Source: settings.LyricsLrcRed}, nil); err != nil {
		t.Fatal(err)
	}
	set := ls.c.a.settings.Get()
	set.LyricsSources = []settings.LyricsSource{{Key: settings.LyricsLrcRed, Off: true}}
	if err := ls.c.a.settings.Set(set); err != nil {
		t.Fatal(err)
	}
	if l := ls.controls(t); l.Source != "LRCLIB" {
		t.Errorf("a source off since: from %s", l.Source)
	}
}

// newNotifiedVideo plays instantCrushVideo, whose song starts 1.2 s into it,
// with a record in the cache of tracks, as the player makes as it streams it.
func newNotifiedVideo(t *testing.T) (*timedVideo, media.Track) {
	t.Helper()
	onAPhone(t)
	video := instantCrushVideo
	video.DurationMs = (5*60 + 38 + 1) * 1000
	tv := newTimedVideo(t, 1200*time.Millisecond, t.TempDir())
	tv.c.a.lyricsAsked = newMemo[*lyricsAsked](4)
	tv.c.a.lyricsPicks = newLyricsPicks(t.TempDir())
	tv.c.a.recordCached("a5uQMwRMHcs", video)
	if _, ok := tv.c.a.record("a5uQMwRMHcs"); !ok {
		t.Fatal("the video has no record")
	}
	return tv, video
}

// audioOpens returns how many times the audio of any video opened.
func (tv *timedVideo) audioOpens() (n int) {
	tv.mu.Lock()
	defer tv.mu.Unlock()
	for _, k := range tv.opened {
		n += k
	}
	return n
}

// keepsTimed waits until the lyrics kept of video have its own times.
func (tv *timedVideo) keepsTimed(t *testing.T, video media.Track) {
	t.Helper()
	eventually(t, "the timed lyrics kept", func() bool {
		l, toTime, ok := tv.c.a.keptToTime(video)
		return ok && !toTime && len(l.Lines) > 0 && l.Lines[0].TimeMs > 2100
	})
}

// TestNotificationLineOfAVideo shows the line of a music video by its own
// times once it was timed, while it plays, and the lyrics panel too, as
// those it was timed by aren't kept.
func TestNotificationLineOfAVideo(t *testing.T) {
	tv, video := newNotifiedVideo(t)
	// 4.6 s into the video its song is at 3.4 s, before its second line.
	tv.follow(t, video, 4600)
	tv.waitTold(t, video.ID)
	if got := tv.line(video, "From LRCLIB"); got != "From LRCLIB" {
		t.Errorf("once timed, the controls show %q", got)
	}
	if l, err := tv.c.Lyrics(t.Context(), video); err != nil || len(l.Lines) == 0 || l.Lines[0].TimeMs < 2100 || l.Note == timingNote() {
		t.Errorf("the lyrics panel shows %+v, %v", l, err)
	}
	tv.keepsTimed(t, video)
}

// TestNotificationLineTimedMeanwhile follows a video's own times as it plays
// on, though it was timed while the controls followed nothing.
func TestNotificationLineTimedMeanwhile(t *testing.T) {
	tv, video := newNotifiedVideo(t)
	// The timing waits until the controls followed the song's times.
	gate := make(chan struct{})
	tv.c.a.lyricsTiming.open = func(ctx context.Context, id string) (io.ReadSeekCloser, error) {
		select {
		case <-gate:
			return tv.open(ctx, id)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	tv.follow(t, video, 4600)
	if got := tv.line(video, "Again"); got != "Again" {
		t.Fatalf("while it is timed, the controls show %q", got)
	}
	tv.c.a.setNative(false)
	close(gate)
	tv.waitTold(t, video.ID)
	tv.c.a.setNative(true)
	if got := tv.line(video, "From LRCLIB"); got != "From LRCLIB" {
		t.Errorf("once timed, the controls show %q", got)
	}
	tv.keepsTimed(t, video)
}

// TestNotificationLineMetered times no video for the notification over a
// metered connection, and keeps nothing that would stop the lyrics panel,
// or the lines read out, from timing it.
func TestNotificationLineMetered(t *testing.T) {
	for name, pick := range map[string]*LyricsPick{"automatic": nil, "picked": {Source: settings.LyricsLRCLIB}} {
		tv, video := newNotifiedVideo(t)
		if pick != nil {
			if err := tv.c.PickLyrics(video, *pick, nil); err != nil {
				t.Fatal(err)
			}
		}
		tv.c.a.metered.Store(true)
		if l, err := tv.c.controlsLyrics(t.Context(), video, tv.c.Lyrics); err != nil || l.Source != "LRCLIB" {
			t.Fatalf("%s: %+v, %v", name, l, err)
		}
		if n := tv.audioOpens(); n != 0 {
			t.Errorf("%s: a metered connection opened audio %d times", name, n)
		}
		if err := tv.c.PickLyrics(video, LyricsPick{}, nil); err != nil {
			t.Fatal(err)
		}
		tv.c.a.metered.Store(false)
		if l, err := tv.c.Lyrics(t.Context(), video); err != nil || l.Note != timingNote() {
			t.Errorf("%s: then the lyrics panel times nothing: %+v, %v", name, l, err)
		}
		tv.waitTold(t, video.ID)
	}
}

// TestReadLinesMetered times the video for the lines read out, as before,
// though the notification, which looks first, doesn't.
func TestReadLinesMetered(t *testing.T) {
	tv, video := newNotifiedVideo(t)
	set := tv.c.a.settings.Get()
	set.ReadLyrics = true
	if err := tv.c.a.settings.Set(set); err != nil {
		t.Fatal(err)
	}
	tv.c.a.metered.Store(true)
	tv.follow(t, video, 4600)
	tv.waitTold(t, video.ID)
	if tv.audioOpens() == 0 {
		t.Error("the video wasn't timed")
	}
	tv.keepsTimed(t, video)
}

// TestLyricsKeptToTime looks a video's lyrics up again that were kept while
// they were still to be timed, as the note of files of before tells, or the
// file itself in any language, and shows them where it can't: with their
// source down, with only plain lyrics elsewhere, and offline, at once.
func TestLyricsKeptToTime(t *testing.T) {
	kept := lyrics.Lyrics{Synced: true, Source: "LRCLIB", Lines: []lyrics.Line{{TimeMs: 1000, Text: "Kept"}}}
	noted, translated := kept, kept
	noted.Note, translated.Note = timingNote(), "Mencocokkan lirik ini dengan video…"
	for name, r := range map[string]cachedRecord{"by its note": {Lyrics: &noted}, "in another language": {Lyrics: &translated, ToTime: true}} {
		tv, video := newNotifiedVideo(t)
		r.Track = video
		tv.c.a.writeRecord("a5uQMwRMHcs", r)
		shows := func(what string) {
			t.Helper()
			if l, err := tv.c.Lyrics(t.Context(), video); err != nil || len(l.Lines) != 1 || l.Lines[0].Text != "Kept" {
				t.Errorf("%s, %s: %+v, %v", name, what, l, err)
			}
		}
		up := tv.lrclib
		asks := tv.lrcAsks.Load()
		tv.c.a.online = online.New(func(context.Context) error { return context.DeadlineExceeded })
		tv.c.a.online.Check(t.Context())
		if !tv.c.a.offline() {
			t.Fatal("not offline")
		}
		shows("offline")
		if n := tv.lrcAsks.Load() - asks; n != 0 {
			t.Errorf("%s: offline, LRCLIB was asked %d times", name, n)
		}
		tv.c.a.online = nil
		tv.lrclib = status(http.StatusBadGateway, "")
		shows("with LRCLIB down")
		withLyrics, page := recorded(t, "next"), recorded(t, "lyrics")
		tv.music.radio = func(string) []byte { return withLyrics }
		tv.music.browse = func(string) []byte { return page }
		tv.c.a.lyricsAsked = newMemo[*lyricsAsked](4)
		shows("with plain lyrics elsewhere")
		tv.lrclib = up
		tv.c.a.lyricsAsked, tv.c.a.lyricsMemo = newMemo[*lyricsAsked](4), newMemo[lyrics.Lyrics](4)
		if l, err := tv.c.Lyrics(t.Context(), video); err != nil || len(l.Lines) != 2 {
			t.Errorf("%s, with LRCLIB back: %+v, %v", name, l, err)
		}
		tv.waitTold(t, video.ID)
		if _, err := tv.c.Lyrics(t.Context(), video); err != nil {
			t.Error(err)
		}
		tv.keepsTimed(t, video)
	}
}

// TestLyricsOfAFailedTiming times a video again once the wait after a timing
// that failed is over: its lyrics of meanwhile aren't kept as they are, and
// what is kept for a download says so.
func TestLyricsOfAFailedTiming(t *testing.T) {
	tv, video := newNotifiedVideo(t)
	tv.mu.Lock()
	tv.fail = errors.New("no audio")
	tv.mu.Unlock()
	if l, err := tv.c.Lyrics(t.Context(), video); err != nil || l.Source != "LRCLIB" {
		t.Fatalf("%+v, %v", l, err)
	}
	tv.waitTold(t, video.ID)
	l, err := tv.c.Lyrics(t.Context(), video)
	if err != nil || l.Note == timingNote() || !tv.c.a.timingHeld(video.ID) {
		t.Fatalf("after the failure: %+v, %v", l, err)
	}
	if !tv.c.a.keepLyrics(video, "a5uQMwRMHcs", &l) {
		t.Fatal("not kept")
	}
	if _, toTime, ok := tv.c.a.keptToTime(video); !ok || !toTime {
		t.Errorf("the lyrics kept meanwhile are to be timed: %v, %v", toTime, ok)
	}
	tv.mu.Lock()
	tv.fail = nil
	tv.mu.Unlock()
	timing := &tv.c.a.lyricsTiming
	timing.mu.Lock()
	clear(timing.held)
	timing.mu.Unlock()
	if l, err := tv.c.Lyrics(t.Context(), video); err != nil || l.Note != timingNote() {
		t.Errorf("after the wait it isn't timed again: %+v, %v", l, err)
	}
	tv.waitTold(t, video.ID)
	if _, err := tv.c.Lyrics(t.Context(), video); err != nil {
		t.Error(err)
	}
	tv.keepsTimed(t, video)
}

// TestSungLookupShared has the tracker of the controls and the one read out
// look a track up once between them, found or not, and again once its lyrics
// changed, for another track, after a lookup that was given up, and while a
// source is out of reach.
func TestSungLookupShared(t *testing.T) {
	var asks atomic.Int32
	giveUp := func() {}
	s := newSungLookup(func(ctx context.Context, track media.Track) (lyrics.Lyrics, error) {
		asks.Add(1)
		giveUp()
		switch track.ID {
		case "none":
			return lyrics.Lyrics{}, lyrics.ErrNotFound
		case "down":
			return lyrics.Lyrics{}, lyrics.ErrUnavailable
		}
		return lyrics.Lyrics{Source: track.ID}, ctx.Err()
	}, func() string { return "" })
	look := func(ctx context.Context, id string, want int32) {
		t.Helper()
		var wg sync.WaitGroup
		for range 2 {
			wg.Go(func() {
				l, err := s.lyrics(ctx, media.Track{ID: id})
				if id == "none" && !errors.Is(err, lyrics.ErrNotFound) || id == "down" && !errors.Is(err, lyrics.ErrUnavailable) ||
					id != "none" && id != "down" && l.Source != id {
					t.Errorf("%s: %q, %v", id, l.Source, err)
				}
			})
		}
		wg.Wait()
		if n := asks.Swap(0); n != want {
			t.Errorf("%s: %d lookups, want %d", id, n, want)
		}
	}
	bg := context.Background()
	look(bg, "a", 1)
	look(bg, "a", 0)
	s.forget()
	look(bg, "a", 1)
	look(bg, "none", 1)
	gone, cancel := context.WithCancel(bg)
	giveUp = cancel
	if _, err := s.lyrics(gone, media.Track{ID: "b"}); !errors.Is(err, context.Canceled) || asks.Swap(0) != 1 {
		t.Errorf("a lookup given up: %v", err)
	}
	look(bg, "b", 1)
	look(bg, "down", 2)
}

// TestNotificationLyricsOnAtFirst shows the line sung in a phone's controls
// with the settings of a new install, and in a computer's only once its own
// setting is on.
func TestNotificationLyricsOnAtFirst(t *testing.T) {
	lineNow := func(t *testing.T, change func(*settings.Settings)) string {
		h := newSayRig(t, change)
		h.ly = syncedLyrics("LRCLIB", "")
		h.a.opts.Controls = noControls
		h.a.setNative(true)
		h.play(1200)
		// The lookup runs beside: the tracker told once it's in.
		for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
			h.a.controls.mu.Lock()
			sung := h.a.controls.sung
			h.a.controls.mu.Unlock()
			if sung.Track == "" {
				return "" // it follows none
			}
			if sung.Lyrics != "" {
				line, _, _ := mediaLine(sung, "yt:tide", h.a.settings.Get().Desktop)
				return line
			}
		}
		t.Fatal("no lyrics came")
		return ""
	}
	if got := lineNow(t, func(*settings.Settings) {}); got != "" {
		t.Errorf("a computer shows %q at first", got)
	}
	onAPhone(t)
	if got := lineNow(t, func(*settings.Settings) {}); got != "one" {
		t.Errorf("a phone shows %q at first", got)
	}
	if got := lineNow(t, func(s *settings.Settings) { s.NotificationLyrics, s.MediaLyrics = false, true }); got != "" {
		t.Errorf("a phone with its switch off shows %q", got)
	}
}
