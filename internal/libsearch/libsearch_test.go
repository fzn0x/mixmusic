package libsearch

import (
	"fmt"
	"runtime"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

func song(id, title, artist, album string) media.Track {
	t := media.Track{ID: id, Source: media.SourceYouTube, Title: title, Artists: []media.Ref{{ID: "a" + artist, Name: artist}}}
	if album != "" {
		t.Album = &media.Ref{ID: "al" + album, Name: album}
	}
	return t
}

func ids(hits []Hit) []string {
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.Track.ID
	}
	return out
}

func TestTracksMatchEveryWordWithoutCaseOrAccents(t *testing.T) {
	x := New()
	x.SetTracks(Part{Key: "liked", Kind: KindLiked}, []media.Track{
		song("1", "Café del Mar", "Energy 52", "Café del Mar"),
		song("2", "Sunrise", "Norah Jones", "Come Away With Me"),
	})
	for q, want := range map[string][]string{
		"CAFE mar":     {"1"},
		"jones sunris": {"2"},
		"away":         {"2"},
		"cafe jones":   nil,
		"  ":           nil,
	} {
		hits, total := x.Tracks(Query{Text: q})
		if !slices.Equal(ids(hits), want) || total != len(want) {
			t.Errorf("%q found %v (%d), want %v", q, ids(hits), total, want)
		}
	}
}

func TestWhereTellsEveryListAndASetPartReplacesItself(t *testing.T) {
	x := New()
	a := song("1", "Aria", "Bach", "")
	b := song("2", "Aria Two", "Bach", "")
	x.SetTracks(Part{Key: "liked", Kind: KindLiked}, []media.Track{a})
	x.SetTracks(Part{Key: "mix:1", Kind: KindMix, Name: "One"}, []media.Track{a, b})
	x.SetTracks(Part{Key: "mix:2", Kind: KindMix, Name: "Two"}, []media.Track{a})
	x.SetTracks(Part{Key: "dl", Kind: KindDownloaded}, []media.Track{a})
	x.SetTracks(Part{Key: "pl:1", Kind: KindPlaylist, Name: "Focus"}, []media.Track{a})
	hits, _ := x.Tracks(Query{Text: "aria"})
	if len(hits) != 2 {
		t.Fatalf("found %v", ids(hits))
	}
	w := hits[0].Where
	if hits[0].Track.ID != "1" || !w.Liked || !w.Downloaded || w.Mixes != 2 || !slices.Equal(w.Lists, []string{"Focus"}) {
		t.Errorf("where = %+v of %s", w, hits[0].Track.ID)
	}
	// Setting a part again drops what it no longer holds.
	x.SetTracks(Part{Key: "mix:1", Kind: KindMix, Name: "One"}, nil)
	hits, _ = x.Tracks(Query{Text: "aria"})
	if len(hits) != 1 || hits[0].Where.Mixes != 1 || x.Len() != 1 {
		t.Errorf("after: %v, %d held", ids(hits), x.Len())
	}
	// A track no part holds leaves, and its place is used again.
	x.RemoveTracks("liked")
	x.RemoveTracks("mix:2")
	x.RemoveTracks("dl")
	x.RemoveTracks("pl:1")
	if x.Len() != 0 {
		t.Errorf("%d held", x.Len())
	}
	x.SetTracks(Part{Key: "liked", Kind: KindLiked}, []media.Track{b})
	if hits, _ := x.Tracks(Query{Text: "aria"}); len(hits) != 1 || hits[0].Track.ID != "2" || len(x.entries) != 2 {
		t.Errorf("reused: %v, %d places", ids(hits), len(x.entries))
	}
}

func TestOrders(t *testing.T) {
	x := New()
	x.SetTracks(Part{Key: "liked", Kind: KindLiked}, []media.Track{
		song("1", "Night Drive", "X", ""),
		song("2", "Drive", "Y", ""),
		song("3", "Drive Home", "Z", ""),
	})
	x.SetTracks(Part{Key: "mix", Kind: KindMix}, []media.Track{song("4", "Fast Drive", "W", ""), song("5", "Drive Slow", "V", "")})
	q := Query{Text: "drive"}
	hits, _ := x.Tracks(q)
	// Titles that start with the query come first, then the others.
	if got, want := ids(hits), []string{"2", "3", "5", "1", "4"}; !slices.Equal(got, want) {
		t.Errorf("best match = %v, want %v", got, want)
	}
	q.Order = Recent
	hits, _ = x.Tracks(q)
	if got, want := ids(hits), []string{"1", "4", "2", "5", "3"}; !slices.Equal(got, want) {
		t.Errorf("recent = %v, want %v", got, want)
	}
	q.Order, q.Plays = MostPlayed, map[string]int{"3": 9, "4": 5}
	hits, _ = x.Tracks(q)
	if got := ids(hits)[:2]; !slices.Equal(got, []string{"3", "4"}) {
		t.Errorf("most played = %v", got)
	}
	q.Limit = 2
	if hits, total := x.Tracks(q); len(hits) != 2 || total != 5 {
		t.Errorf("limit gave %d of %d", len(hits), total)
	}
}

// TestRecentGoesByTheRecordedTime is #1249: the songs with a time come
// first, the last added first, whatever list keeps them; those without
// come after, in the order of their lists. A mix's tracks have no time,
// and a song in two lists came at the earlier of their times.
func TestRecentGoesByTheRecordedTime(t *testing.T) {
	at := func(id string, sec int64) media.Track {
		tr := song(id, "Drive "+id, "X", "")
		tr.Added = sec * 1000
		return tr
	}
	x := New()
	x.SetTracks(Part{Key: "liked", Kind: KindLiked}, []media.Track{at("1", 300), song("2", "Drive 2", "X", ""), at("3", 100)})
	x.SetTracks(Part{Key: "spotify:liked", Kind: KindSaved, Name: "S"}, []media.Track{at("4", 200), song("5", "Drive 5", "X", "")})
	x.SetTracks(Part{Key: "downloads", Kind: KindDownloaded}, []media.Track{at("3", 900), at("6", 250)})
	x.SetTracks(Part{Key: "mix", Kind: KindMix}, []media.Track{at("7", 1000), song("8", "Drive 8", "X", "")})
	hits, _ := x.Tracks(Query{Text: "drive", Order: Recent})
	// 1:300, 6:250, 4:200, 3:100 (liked at 100, downloaded at 900: the
	// earlier), then those without a time, as before: by their place in
	// their lists, the mix's 7 first of its list, then 2, 5 and 8.
	if got, want := ids(hits), []string{"1", "6", "4", "3", "7", "2", "5", "8"}; !slices.Equal(got, want) {
		t.Errorf("recent = %v, want %v", got, want)
	}
}

func TestItemsAreSearchedByNameAndReplacedByTheirPart(t *testing.T) {
	x := New()
	p := Part{Key: "spotify:playlists", Kind: KindPlaylist, Name: "Spotify"}
	x.SetItems(Playlists, p, []Item{
		{Playlist: &media.Playlist{ID: "1", Title: "Gym Mix", Tracks: []media.Track{{ID: "t"}}}, Unread: true},
		{Playlist: &media.Playlist{ID: "2", Title: "Chill"}},
	})
	got := x.Items(Playlists, "GYM")
	if len(got) != 1 || got[0].Playlist.ID != "1" || !got[0].Unread || got[0].Playlist.Tracks != nil {
		t.Fatalf("found %+v", got)
	}
	x.SetItems(Playlists, p, []Item{{Playlist: &media.Playlist{ID: "2", Title: "Chill"}}})
	if got := x.Items(Playlists, "gym"); len(got) != 0 {
		t.Errorf("a replaced part's item stays: %+v", got)
	}
	x.SetItems(Albums, Part{Key: "a"}, []Item{{Album: &media.Album{ID: "9", Title: "Blue", Artists: []media.Ref{{Name: "Joni Mitchell"}}}}})
	if got := x.Items(Albums, "joni blue"); len(got) != 1 {
		t.Errorf("album by artist: %+v", got)
	}
}

// library builds n songs, with names of about the length a library's have.
func library(n int) []media.Track {
	out := make([]media.Track, n)
	for i := range out {
		out[i] = media.Track{
			ID: fmt.Sprintf("youtube:%011d", i), Source: media.SourceYouTube,
			Title:      fmt.Sprintf("Song number %d of the library", i),
			Artists:    []media.Ref{{ID: fmt.Sprintf("UC%022d", i%2000), Name: fmt.Sprintf("Artist %d", i%2000)}},
			Album:      &media.Ref{ID: fmt.Sprintf("MPRE%d", i%5000), Name: fmt.Sprintf("Album %d", i%5000)},
			Artwork:    []media.Image{{URL: fmt.Sprintf("https://lh3.googleusercontent.com/%d=w226-h226", i), Width: 226, Height: 226}},
			DurationMs: 200000,
		}
	}
	return out
}

// TestMemoryOfALargeLibrary keeps what the index costs for 50,000 tracks:
// the tracks themselves are the lists' own, whose strings the index shares,
// so the figure is the index's alone.
func TestMemoryOfALargeLibrary(t *testing.T) {
	if testing.Short() {
		t.Skip("builds 50,000 tracks")
	}
	tracks := library(50000)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	x := New()
	x.SetTracks(Part{Key: "liked", Kind: KindLiked}, tracks[:30000])
	x.SetTracks(Part{Key: "mix", Kind: KindMix, Name: "Mix"}, tracks[20000:])
	runtime.GC()
	runtime.ReadMemStats(&after)
	cost := int64(after.HeapAlloc) - int64(before.HeapAlloc)
	t.Logf("50,000 tracks: %d MB, %d bytes each", cost>>20, cost/50000)
	if cost > 40<<20 {
		t.Errorf("the index costs %d MB for 50,000 tracks", cost>>20)
	}
	runtime.KeepAlive(x)
	runtime.KeepAlive(tracks)
}

func BenchmarkSearch50000(b *testing.B) {
	x := New()
	x.SetTracks(Part{Key: "liked", Kind: KindLiked}, library(50000))
	b.ReportAllocs()
	for b.Loop() {
		x.Tracks(Query{Text: "artist 17 album", Limit: 50})
	}
}

func BenchmarkBuild50000(b *testing.B) {
	tracks := library(50000)
	b.ReportAllocs()
	for b.Loop() {
		New().SetTracks(Part{Key: "liked", Kind: KindLiked}, tracks)
	}
}
