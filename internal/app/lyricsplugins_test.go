package app

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// pluginSource is a plugin's source of lyrics in a test: it answers with
// answer, and keeps what it was asked.
type pluginSource struct {
	asks   atomic.Int32
	mu     sync.Mutex
	asked  []lyrics.Query
	answer func(ctx context.Context, track media.Track, q lyrics.Query) (lyrics.Lyrics, error)
}

func (p *pluginSource) get(ctx context.Context, track media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
	p.asks.Add(1)
	p.mu.Lock()
	p.asked = append(p.asked, q)
	p.mu.Unlock()
	return p.answer(ctx, track, q)
}

// lastQuery returns what the source was asked last.
func (p *pluginSource) lastQuery() lyrics.Query {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.asked) == 0 {
		return lyrics.Query{}
	}
	return p.asked[len(p.asked)-1]
}

// addPluginSource adds the source "archive" of the plugin "more-lyrics",
// which answers with answer, to the app of ls.
func addPluginSource(t *testing.T, ls *lyricsSources, answer func(ctx context.Context, track media.Track, q lyrics.Query) (lyrics.Lyrics, error)) (*pluginSource, func()) {
	t.Helper()
	p := &pluginSource{answer: answer}
	remove := ls.c.a.AddLyricsSource(PluginLyricsSource{Plugin: "more-lyrics", PluginName: "More Lyrics", ID: "archive",
		Name: "Archive", Credit: "The Archive", Get: p.get})
	t.Cleanup(remove)
	return p, remove
}

// syncedFrom answers with lyrics of two lines timed apart.
func syncedFrom(text string) func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
	return func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
		return lyrics.Lyrics{Synced: true, Source: "whatever it says", Lines: []lyrics.Line{{TimeMs: 1000, Text: text}, {TimeMs: 4000, Text: "Again"}}}, nil
	}
}

const archiveKey = "more-lyrics.archive"

// TestPluginLyricsSourceAsked asks a plugin's source after MixMusic's own,
// as it asks them, and credits its lyrics as the plugin asks.
func TestPluginLyricsSourceAsked(t *testing.T) {
	ls := newLyricsSources(t)
	p, _ := addPluginSource(t, ls, syncedFrom("From the archive"))
	l, err := ls.c.Lyrics(context.Background(), aSong)
	if err != nil || !l.Synced || l.Source != "The Archive" || l.Lines[0].Text != "From the archive" {
		t.Fatalf("lyrics = %+v, %v", l, err)
	}
	if ls.unisonAsks.Load() == 0 || ls.lrcAsks.Load() == 0 {
		t.Error("MixMusic's own sources weren't asked first")
	}
	if q := p.lastQuery(); q.Title != "Song" || q.Artist != "Artist" || q.Album != "Album" || q.Duration != 200400*time.Millisecond {
		t.Errorf("the plugin's source was asked for %+v", q)
	}
	if got := ls.c.PluginLyricsSourceName(archiveKey); got != "Archive (More Lyrics)" {
		t.Errorf("named %q", got)
	}
	if got := ls.c.PluginLyricsSourceName(settings.LyricsLRCLIB); got != "" {
		t.Errorf("LRCLIB named %q as a plugin's", got)
	}
	order := ls.c.LyricsSourceOrder(ls.c.a.settings.Get().Lyrics)
	if last := order[len(order)-1]; last.Key != archiveKey || last.Off {
		t.Errorf("the plugin's source isn't last and on: %+v", order)
	}
}

// TestPluginLyricsSourceOrder asks a plugin's source where the user put it,
// and never while it's off.
func TestPluginLyricsSourceOrder(t *testing.T) {
	ls := newLyricsSources(t)
	ls.lrclib = status(http.StatusOK, lrclibSynced)
	p, _ := addPluginSource(t, ls, syncedFrom("From the archive"))
	withSources(t, ls, false, settings.LyricsSource{Key: archiveKey}, settings.LyricsSource{Key: settings.LyricsLRCLIB})
	if l, err := ls.c.Lyrics(context.Background(), aSong); err != nil || l.Source != "The Archive" {
		t.Fatalf("moved first: %+v, %v", l, err)
	}
	if n := ls.lrcAsks.Load(); n != 0 {
		t.Errorf("LRCLIB asked %d times after the plugin's source had synced lyrics", n)
	}
	withSources(t, ls, false, settings.LyricsSource{Key: archiveKey, Off: true})
	if l, err := ls.c.Lyrics(context.Background(), aSong); err != nil || l.Source != "LRCLIB" {
		t.Fatalf("switched off: %+v, %v", l, err)
	}
	if n := p.asks.Load(); n != 1 {
		t.Errorf("the plugin's source asked %d times, once switched off too", n)
	}
}

// TestPluginLyricsSourceOutOfReach passes over a plugin's source that
// takes too long or fails, as a source out of reach, and tells it so in the
// lyrics panel.
func TestPluginLyricsSourceOutOfReach(t *testing.T) {
	pluginLyricsWait = 50 * time.Millisecond
	t.Cleanup(func() { pluginLyricsWait = 3 * time.Second })
	for name, answer := range map[string]func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error){
		"too long": func(ctx context.Context, _ media.Track, _ lyrics.Query) (lyrics.Lyrics, error) {
			<-ctx.Done()
			return lyrics.Lyrics{}, ctx.Err()
		},
		"failing": func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			return lyrics.Lyrics{}, errors.New("Error: the archive is closed")
		},
	} {
		ls := newLyricsSources(t)
		withPicks(t, ls)
		ls.lrclib = status(http.StatusOK, lrclibSynced)
		addPluginSource(t, ls, answer)
		withSources(t, ls, false, settings.LyricsSource{Key: archiveKey}, settings.LyricsSource{Key: settings.LyricsLRCLIB})
		start := time.Now()
		if l, err := ls.c.Lyrics(context.Background(), aSong); err != nil || l.Source != "LRCLIB" {
			t.Fatalf("%s: lyrics = %+v, %v", name, l, err)
		}
		if took := time.Since(start); took > 2*time.Second {
			t.Errorf("%s: the lookup took %v", name, took)
		}
		ch := ls.c.LyricsChoices(aSong)
		if i := slices.IndexFunc(ch.Sources, func(f LyricsChoice) bool { return f.Pick.Source == archiveKey }); i < 0 ||
			ch.Sources[i].State != LyricsUnreachable || ch.Sources[i].Name != "Archive (More Lyrics)" {
			t.Errorf("%s: the lyrics panel tells %+v", name, ch.Sources)
		}
	}
}

// TestPluginLyricsChecked holds a plugin's lyrics to MixMusic's checks:
// one timed line is plain (#277), and lyrics of no words are none.
func TestPluginLyricsChecked(t *testing.T) {
	ls := newLyricsSources(t)
	addPluginSource(t, ls, func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
		return lyrics.Lyrics{Synced: true, Lines: []lyrics.Line{{TimeMs: 0, Text: "probe"}}}, nil
	})
	if l, err := ls.c.Lyrics(context.Background(), aSong); err != nil || l.Synced || l.Source != "The Archive" {
		t.Errorf("one timed line: %+v, %v", l, err)
	}
	ls = newLyricsSources(t)
	addPluginSource(t, ls, func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
		return lyrics.Lyrics{Lines: []lyrics.Line{{Text: " "}}}, nil
	})
	if _, err := ls.c.Lyrics(context.Background(), aSong); !errors.Is(err, lyrics.ErrNotFound) {
		t.Errorf("lyrics of no words: %v", err)
	}
	if got := (PluginLyricsSource{Name: "Archive"}).credit(); got != "Archive" {
		t.Errorf("a source of no credit of its own credits %q", got)
	}
}

// TestPluginLyricsSourceGone stops asking a source once its plugin takes
// it away, keeps its place for when it comes back, and has the windows
// look the lyrics of the track that plays up again each time.
func TestPluginLyricsSourceGone(t *testing.T) {
	ls := newLyricsSources(t)
	told := withPicks(t, ls)
	ls.c.a.nowPlaying.Track = &aSong
	ls.lrclib = status(http.StatusOK, lrclibSynced)
	withSources(t, ls, false, settings.LyricsSource{Key: archiveKey}, settings.LyricsSource{Key: settings.LyricsLRCLIB})
	p, remove := addPluginSource(t, ls, syncedFrom("From the archive"))
	if l, err := ls.c.Lyrics(context.Background(), aSong); err != nil || l.Source != "The Archive" {
		t.Fatalf("lyrics = %+v, %v", l, err)
	}
	if err := ls.c.PickLyrics(aSong, LyricsPick{Source: archiveKey}, nil); err != nil {
		t.Fatal(err)
	}
	remove()
	remove()
	if l, err := ls.c.Lyrics(context.Background(), aSong); err != nil || l.Source != "LRCLIB" {
		t.Fatalf("its plugin off: %+v, %v", l, err)
	}
	if ch := ls.c.LyricsChoices(aSong); !ch.Picked.IsZero() || slices.ContainsFunc(ch.Sources, func(f LyricsChoice) bool { return f.Pick.Source == archiveKey }) {
		t.Errorf("its plugin off, the lyrics panel offers %+v", ch)
	}
	if got := ls.c.a.settings.Get().LyricsSources; len(got) == 0 || got[0].Key != archiveKey {
		t.Errorf("its place went: %+v", got)
	}
	// Back, its answer kept shows at once, as picked.
	addPluginSource(t, ls, syncedFrom("From the archive"))
	if l, err := ls.c.Lyrics(context.Background(), aSong); err != nil || l.Source != "The Archive" {
		t.Errorf("back: %+v, %v", l, err)
	}
	if n := p.asks.Load(); n != 1 {
		t.Errorf("asked %d times", n)
	}
	// Added, picked, taken away, the second time a no-op, and added again.
	if got, want := told(), slices.Repeat([]string{aSong.ID + " ready"}, 4); !slices.Equal(got, want) {
		t.Errorf("the windows were told %q, want %q", got, want)
	}
}

// TestPluginLyricsSourceAsksBack doesn't ask a plugin's source again for a
// track while its answer for it is on its way, as when it asks MixMusic
// for the lyrics of the track itself.
func TestPluginLyricsSourceAsksBack(t *testing.T) {
	ls := newLyricsSources(t)
	ls.lrclib = status(http.StatusOK, `{"plainLyrics":"Uno\nDos"}`)
	var inner lyrics.Lyrics
	p, _ := addPluginSource(t, ls, func(ctx context.Context, track media.Track, _ lyrics.Query) (lyrics.Lyrics, error) {
		l, err := ls.c.Lyrics(ctx, track)
		if err != nil {
			return lyrics.Lyrics{}, err
		}
		inner = l
		return lyrics.Lyrics{Synced: true, Lines: []lyrics.Line{{TimeMs: 1000, Text: "Uno"}, {TimeMs: 3000, Text: "Dos"}}}, nil
	})
	l, err := ls.c.Lyrics(context.Background(), aSong)
	if err != nil || l.Source != "The Archive" || !l.Synced {
		t.Fatalf("lyrics = %+v, %v", l, err)
	}
	if n := p.asks.Load(); n != 1 || inner.Source != "LRCLIB" {
		t.Errorf("asked %d times; inside, it got lyrics from %q", n, inner.Source)
	}
}

// TestPluginLyricsSourceSearched asks a plugin's source for the title and
// artist the listener searches.
func TestPluginLyricsSourceSearched(t *testing.T) {
	ls := newLyricsSources(t)
	withPicks(t, ls)
	p, _ := addPluginSource(t, ls, syncedFrom("Searched"))
	found := ls.c.SearchLyrics(context.Background(), aSong, "Other Song", "Other Artist")
	i := slices.IndexFunc(found, func(f LyricsChoice) bool { return f.Pick.Source == archiveKey })
	if i < 0 || found[i].State != LyricsFound || found[i].Name != "Archive (More Lyrics)" || found[i].Pick.Title != "Other Song" {
		t.Fatalf("the search found %+v", found)
	}
	if q := p.lastQuery(); q.Title != "Other Song" || q.Artist != "Other Artist" || q.VideoID != "" {
		t.Errorf("the plugin's source was asked for %+v", q)
	}
}
