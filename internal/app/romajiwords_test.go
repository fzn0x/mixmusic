package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/lyrics"
)

// TestLyricsRomajiWords writes the words of Japanese lyrics synced word by
// word in romaji too, each as the part of its line's romaji it became, so
// that the romaji lights word by word; lines timed line by line have none.
func TestLyricsRomajiWords(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	c := &Catalog{a: &App{romaji: newRomaji(Options{CacheDir: t.TempDir(), RomajiURL: srv.URL + "/ipa.dict"}, "test")}}
	ly := lyrics.Lyrics{Language: "ja", Synced: true, Lines: []lyrics.Line{
		{TimeMs: 1000, Text: "きみの声", Words: []lyrics.Word{{Text: "き", StartMs: 1000, EndMs: 1200}, {Text: "み", StartMs: 1200, EndMs: 1400}, {Text: "の", StartMs: 1400, EndMs: 1600}, {Text: "声", StartMs: 1600, EndMs: 2000}}},
		{TimeMs: 3000, Text: "さよなら"},
	}}
	got, err := c.LyricsRomaji(context.Background(), ly)
	if err != nil {
		t.Fatal(err)
	}
	// Until the dictionary is there, kanji stay as they are.
	if want := []string{"ki", "mi", "no", "声"}; len(got.Words) != 2 || !slices.Equal(got.Words[0], want) || got.Words[1] != nil {
		t.Errorf("words = %q, want %q and none", got.Words, want)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c.WaitRomaji(ctx)
}
