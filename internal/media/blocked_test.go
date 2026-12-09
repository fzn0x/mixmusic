package media

import "testing"

func TestBlockable(t *testing.T) {
	for name, want := range map[string]bool{
		"Daft Punk": true, "Beyoncé": true, "!!!": false, "": false, "  ": false,
		"Various artists": false, "Various Artists": false, "various-artists": false,
		"Unknown artist": false, "Unknown Artist": false, "Unknown": false, "Various": false,
		"Variousartists Band": true,
	} {
		if got := Blockable(name); got != want {
			t.Errorf("Blockable(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestBlocklistMatch(t *testing.T) {
	yt := func(id, name string) Ref { return Ref{ID: ID(SourceYouTube, id), Name: name} }
	list := NewBlocklist([]BlockedArtist{
		{ID: ID(SourceYouTube, "UC1"), Source: SourceYouTube, Name: "Beyoncé"},
		{ID: ID(SourceSpotify, "sp2"), Source: SourceSpotify, Name: "A.R. Rahman"},
	})
	tests := []struct {
		what   string
		source Source
		ref    Ref
		want   bool
	}{
		{"same ID", SourceYouTube, yt("UC1", "Another name"), true},
		{"same name, same source, other ID", SourceYouTube, yt("UC9", "Beyoncé"), false},
		{"same name, no ID", SourceYouTube, Ref{Name: "Beyoncé"}, true},
		{"name without accents or case", SourceYouTube, Ref{Name: "BEYONCE"}, true},
		{"name across sources", SourceSpotify, Ref{ID: ID(SourceSpotify, "x"), Name: "beyonce"}, true},
		{"name of a file's tags", SourceFile, Ref{Name: "Beyoncé"}, true},
		{"punctuation set aside", SourceFile, Ref{Name: "AR Rahman"}, true},
		{"punctuation across sources", SourceYouTube, yt("UC7", "A. R. Rahman"), true},
		{"another artist", SourceYouTube, yt("UC2", "Adele"), false},
		{"empty credit", SourceYouTube, Ref{}, false},
	}
	for _, tc := range tests {
		if got := list.Ref(tc.source, tc.ref); got != tc.want {
			t.Errorf("%s: Ref = %v, want %v", tc.what, got, tc.want)
		}
	}
	// Any credited artist, featured ones too.
	track := Track{Source: SourceYouTube, Artists: []Ref{yt("UC2", "Adele"), yt("UC1", "Beyoncé")}}
	if !list.Track(track) {
		t.Error("a song that features a blocked artist isn't blocked")
	}
	if list.Track(Track{Source: SourceYouTube, Artists: []Ref{yt("UC2", "Adele")}}) {
		t.Error("a song of another artist is blocked")
	}
	if !list.Album(Album{Source: SourceYouTube, Artists: []Ref{yt("UC1", "Beyoncé")}}) {
		t.Error("an album of a blocked artist isn't blocked")
	}
	if !list.Artist(Artist{ID: ID(SourceYouTube, "UC1"), Source: SourceYouTube, Name: "Beyoncé"}) {
		t.Error("a blocked artist's tile isn't blocked")
	}
}

func TestBlocklistPlaceholders(t *testing.T) {
	list := NewBlocklist([]BlockedArtist{{Name: "Various artists"}, {Name: "Unknown artist"}})
	for _, name := range []string{"Various artists", "Unknown artist", "various artists"} {
		if list.Ref(SourceFile, Ref{Name: name}) {
			t.Errorf("%q matched a placeholder", name)
		}
	}
}

func TestNilBlocklist(t *testing.T) {
	var list *Blocklist
	if !list.Empty() || list.Track(Track{Artists: []Ref{{Name: "A"}}}) || len(list.Artists()) != 0 {
		t.Error("the nil blocklist blocks")
	}
	if f := Hiding().Blocking(list); f.Hides() {
		t.Error("an empty blocklist hides")
	}
}

// TestFilterBlocked hides a blocked artist's songs, albums, tile and
// related credit through the same filter as explicit content, with the
// reason's name for a note.
func TestFilterBlocked(t *testing.T) {
	list := NewBlocklist([]BlockedArtist{{Name: "Bad Band"}})
	f := Hiding(HideMusicVideos).Blocking(list)
	bad, good := Track{ID: "1", Artists: []Ref{{Name: "Bad Band"}}}, Track{ID: "2", Artists: []Ref{{Name: "Good Band"}}}
	if got := f.Why(bad); got != HideBlockedArtists {
		t.Errorf("Why = %q", got)
	}
	if got := f.Tracks([]Track{bad, good}); len(got) != 1 || got[0].ID != "2" {
		t.Errorf("Tracks = %v", got)
	}
	badAlbum := Album{ID: "a", Artists: []Ref{{Name: "Bad Band"}}}
	if got := f.Albums([]Album{badAlbum, {ID: "b"}}); len(got) != 1 || got[0].ID != "b" {
		t.Errorf("Albums = %v", got)
	}
	items := []Item{{Kind: ItemTrack, Track: &bad}, {Kind: ItemTrack, Track: &good},
		{Kind: ItemArtist, Artist: &Artist{Name: "Bad Band"}}, {Kind: ItemArtist, Artist: &Artist{Name: "Good Band"}}}
	if got := f.Items(items); len(got) != 2 {
		t.Errorf("Items = %d, want the good song and tile", len(got))
	}
	// Search keeps the artist's tile.
	r := f.Results(SearchResults{Tracks: []Track{bad, good}, Artists: []Artist{{Name: "Bad Band"}}})
	if len(r.Tracks) != 1 || len(r.Artists) != 1 {
		t.Errorf("Results = %d songs, %d artists", len(r.Tracks), len(r.Artists))
	}
	page := f.Artist(Artist{Name: "Good Band", TopTracks: []Track{bad, good}, Related: []Ref{{Name: "Bad Band"}, {Name: "Other"}}})
	if len(page.TopTracks) != 1 || len(page.Related) != 1 || page.Related[0].Name != "Other" {
		t.Errorf("Artist = %+v", page)
	}
	// The user's own playlist keeps them.
	own := Playlist{Source: SourceLocal}
	if got := f.Of(own, []Track{bad, good}); len(got) != 2 {
		t.Errorf("an own playlist lost songs: %v", got)
	}
	// Two blocklists are two filters, though they hide for the same name.
	if f.Same(Hiding(HideMusicVideos).Blocking(NewBlocklist([]BlockedArtist{{Name: "Bad Band"}}))) {
		t.Error("filters of two blocklists are the same")
	}
	if !f.Same(f) {
		t.Error("a filter differs from itself")
	}
}
