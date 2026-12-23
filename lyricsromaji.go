package main

import (
	"context"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/romaji"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// romajiView is what the lyrics views know of romaji: whether the lyrics
// of the lines of, n of them, are Japanese, which ja tells; whether they
// wait for the dictionary of the readings of kanji to download, and the
// keys of the romaji to make again then; and the key of the romaji made
// without it they last asked again for, once it was there.
type romajiView struct {
	of       *lyrics.Line
	n        int
	ja       bool
	waiting  bool
	awaiting []string
	again    string
}

// japanese tells whether lyrics are in Japanese, whose romaji MixMusic
// makes: lines in kana or kanji, of lyrics in Japanese, or of a language
// MixMusic couldn't tell, with kana among them. It looks at their lines
// once, while the views show the same lyrics.
func (s *shell) japanese(ly lyrics.Lyrics) bool {
	if ly.Language != "ja" && ly.Language != "" || len(ly.Lines) == 0 {
		return false
	}
	v := &s.lyricsView.romaji
	if v.of != &ly.Lines[0] || v.n != len(ly.Lines) {
		is := romaji.Japanese
		if ly.Language == "" {
			is = romaji.HasKana
		}
		v.of, v.n = &ly.Lines[0], len(ly.Lines)
		v.ja = slices.ContainsFunc(ly.Lines, func(l lyrics.Line) bool { return is(l.Text) })
	}
	return v.ja
}

// romajiKey is the key fetch keeps the romaji of a track's lyrics under.
func romajiKey(t media.Track) string { return "lyrics-romaji:" + lyricsTrackKey(t) }

// lyricsRomaji returns the lines of Japanese lyrics in romaji, made once,
// nil until they are, and the romaji of the words of each line synced word
// by word (romaji.Lines' Words); and says, above the lyrics, while the
// readings of their kanji download, or that they couldn't, with try again.
// Where quiet is set, as for the full-screen lyrics, it says nothing: kanji
// show as they are until the readings come.
func (s *shell) lyricsRomaji(t media.Track, ly lyrics.Lyrics, where string, quiet bool) ([]string, [][]string) {
	key := romajiKey(t)
	r := fetch(s, key, func(ctx context.Context) (romaji.Lines, error) { return s.svc.Catalog.LyricsRomaji(ctx, ly) })
	switch {
	case !r.done:
		if !quiet {
			s.lyricsNote(locales.LyricsRomajiWaiting())
		}
		return nil, nil
	case r.err != nil || len(r.value.Romaji) != len(ly.Lines):
		// The romaji of other lyrics of the track.
		return nil, nil
	}
	// Romaji made before the dictionary came, for another track since, is
	// made again, once: after the view, which may not write what it reads.
	// Nothing tells the window the dictionary came for other lyrics: while
	// these show without it, it looks again every second. While they are
	// being made again, nothing asks once more: fetch drops the answer to an
	// older ask, and lyrics that take longer to make than to ask for would
	// never come.
	making := r.again || r.asking
	if v := &s.lyricsView.romaji; r.value.Readings != romaji.Read && v.again != key && !making {
		if s.svc.Catalog.RomajiReady() {
			v.again = key
			ui.Current().Post(func() { s.refetch(key) })
		} else if r.value.Readings == romaji.Unavailable {
			s.romajiLater(key)
		}
	}
	switch r.value.Readings {
	case romaji.Downloading:
		if !quiet {
			s.lyricsNote(locales.LyricsKanjiDownloading())
		}
		if !making {
			s.awaitRomaji(key)
		}
	case romaji.Unavailable:
		if quiet {
			break
		}
		k := &s.lk
		ui.Row().Style(style.Padding(0, 24, 8), style.Gap(12), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			ui.Text(locales.LyricsKanjiUnavailable()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			s.link("lyrics-romaji-again-"+where, locales.WidgetsTryAgain(), func() {
				s.svc.Catalog.RomajiAgain()
				s.refetch(key)
			})
		})
	}
	return r.value.Romaji, r.value.Words
}

// timedRomaji returns the words of line, synced word by word, in romaji,
// romaji[k] that of its word k, with their times, to light as they're
// sung: a word whose romaji is part of the next's, as a kanji read with
// the next, is sung with the word before it, or after it, the first. It is
// nil for romaji not of the line's words.
func timedRomaji(line lyrics.Line, romaji []string) []lyrics.Word {
	if len(romaji) == 0 || len(romaji) != len(line.Words) {
		return nil
	}
	out := make([]lyrics.Word, 0, len(romaji))
	start := -1
	for k, w := range line.Words {
		if romaji[k] == "" {
			if n := len(out); n > 0 {
				out[n-1].EndMs = max(out[n-1].EndMs, w.EndMs)
			} else if start < 0 {
				start = w.StartMs
			}
			continue
		}
		word := lyrics.Word{Text: romaji[k], StartMs: w.StartMs, EndMs: w.EndMs}
		if start >= 0 {
			word.StartMs, start = min(start, word.StartMs), -1
		}
		out = append(out, word)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// romajiLater makes the romaji of key, made while the dictionary of the
// readings of kanji couldn't be downloaded, again once it has downloaded
// for other lyrics: it looks every second while the lyrics that call it
// show.
func (s *shell) romajiLater(key string) {
	c := ui.Current()
	var stop func()
	var look func()
	look = func() {
		if v := &s.lyricsView.romaji; v.again != key && s.svc.Catalog.RomajiReady() {
			v.again = key
			s.refetch(key)
			return
		}
		stop = c.After(time.Second, look)
	}
	stop = c.After(time.Second, look)
	ui.OnCleanup(func() { stop() })
}

// awaitRomaji makes the romaji of key again once the dictionary of the
// readings of kanji has downloaded, or failed to: one wait for the views,
// and for every song whose lyrics showed meanwhile.
func (s *shell) awaitRomaji(key string) {
	v := &s.lyricsView.romaji
	if !slices.Contains(v.awaiting, key) {
		v.awaiting = append(v.awaiting, key)
	}
	if v.waiting {
		return
	}
	v.waiting = true
	go func() {
		s.svc.Catalog.WaitRomaji(context.Background())
		s.update(func() {
			keys := v.awaiting
			v.waiting, v.awaiting = false, nil
			for _, key := range keys {
				s.refetch(key)
			}
		})
	}()
}
