package lyrics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestAsksCredit tells, for the lyrics each kind of source gives, whether
// their source asks for a linked credit: those that give the address of
// their page do, and the rest don't.
func TestAsksCredit(t *testing.T) {
	ctx := context.Background()
	lines := []Line{{TimeMs: 1000, Text: "one"}, {TimeMs: 2000, Text: "two"}}

	better, err := betterLyricsServer(t, http.StatusOK, betterLyricsFixture(t), nil).Get(ctx, song)
	if err != nil {
		t.Fatal(err)
	}
	q := song
	q.VideoID = "abcdefghijk"
	unison, err := unisonServer(t, "ttml", richsync, nil).Get(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(sampleLrcRedTTML)) }))
	t.Cleanup(srv.Close)
	red := NewLrcRed("test-agent")
	red.BaseURL = srv.URL
	lrcRed, err := red.Get(ctx, Query{ISRC: "GBAYE0000267"})
	if err != nil {
		t.Fatal(err)
	}
	submitted := unison
	submitted.By, submitted.ByURL = "Ann", "https://unison.betterlyrics.org/user/ann"

	for _, c := range []struct {
		kind string
		l    Lyrics
		want bool
	}{
		{"Better Lyrics", better, true},
		{"Unison", unison, true},
		{"Unison, with its submitter", submitted, true},
		{"lrc.red", lrcRed, true},
		{"a plugin's source that asks for a credit", Lyrics{Synced: true, Lines: lines, Source: "Archive", SourceURL: "https://archive.example"}, true},
		{"a plugin's source with a submitter", Lyrics{Synced: true, Lines: lines, Source: "Archive", By: "Bo"}, true},
		{"LRCLIB", timedLyrics(lines, "LRCLIB"), false},
		{"QQ Music", timedLyrics(lines, "QQ Music"), false},
		{"Spotify", timedLyrics(lines, "Spotify"), false},
		{"YouTube Music", timedLyrics(lines, "YouTube Music"), false},
		{"YouTube captions", timedLyrics(lines, "YouTube captions"), false},
		{"a file's", timedLyrics(lines, "song.lrc"), false},
		{"a plugin's source that asks nothing", Lyrics{Synced: true, Lines: lines, Source: "Archive"}, false},
	} {
		if got := c.l.AsksCredit(); got != c.want {
			t.Errorf("%s: AsksCredit = %v, want %v (%q, %q, %q)", c.kind, got, c.want, c.l.Source, c.l.SourceURL, c.l.By)
		}
	}
}
