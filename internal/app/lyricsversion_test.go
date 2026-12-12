package app

import (
	"context"
	"net/http"
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// unisonLong is synced lyrics whose last line starts at 4:10, past the
// end of aSong, 3:20: those of a longer version (#1307).
const unisonLong = `{"success":true,"data":{"format":"ttml","syncType":"linesync","lyrics":"<tt><body><div><p begin=\"0:01.000\">From Unison</p><p begin=\"4:10.000\">Second line</p></div></body></tt>"}}`

// TestLyricsOfAnotherVersionAreNotSynced shows synced lyrics that run past
// the track without their times, with the note that says why, and takes
// the synced lyrics of a later source over them.
func TestLyricsOfAnotherVersionAreNotSynced(t *testing.T) {
	order := []settings.LyricsSource{{Key: settings.LyricsUnison}, {Key: settings.LyricsLRCLIB}}
	ls := newLyricsSources(t)
	ls.unison = status(http.StatusOK, unisonLong)
	ls.lrclib = status(http.StatusNotFound, `{}`)
	withSources(t, ls, false, order...)
	l, err := ls.c.Lyrics(context.Background(), aSong)
	if err != nil || l.Synced || l.Source != "Unison" || l.Note != locales.LyricsVersionNotSynced() {
		t.Fatalf("lyrics = %+v, %v; want Unison's, not synced, with the note", l, err)
	}

	ls = newLyricsSources(t)
	ls.unison = status(http.StatusOK, unisonLong)
	ls.lrclib = status(http.StatusOK, lrclibSynced)
	withSources(t, ls, false, order...)
	l, err = ls.c.Lyrics(context.Background(), aSong)
	if err != nil || !l.Synced || l.Source != "LRCLIB" || l.Note != "" {
		t.Fatalf("lyrics = %+v, %v; want LRCLIB's synced", l, err)
	}
}

// TestLyricsQueryKeepsTheVersion asks for the version a title names.
func TestLyricsQueryKeepsTheVersion(t *testing.T) {
	track := aSong
	track.Title = "La La Lost You (Acoustic Version)"
	if got := lyricsQuery(track).Title; got != track.Title {
		t.Errorf("title asked = %q", got)
	}
	track.Title = "La La Lost You (Official Video)"
	if got := lyricsQuery(track).Title; got != "La La Lost You" {
		t.Errorf("title asked = %q", got)
	}
}
