package media

import "testing"

func TestRadioIDs(t *testing.T) {
	id := StationID("960e57c5-0601-11e8-ae97-52543be04c81")
	if id != "radio:960e57c5-0601-11e8-ae97-52543be04c81" {
		t.Fatalf("id = %q", id)
	}
	src, native, err := ParseID(id)
	if err != nil || src != SourceRadio {
		t.Fatalf("ParseID = %v, %q, %v", src, native, err)
	}
	uuid, address, ok := StationOf(native)
	if !ok || uuid != "960e57c5-0601-11e8-ae97-52543be04c81" || address != "" {
		t.Errorf("StationOf = %q, %q, %v", uuid, address, ok)
	}

	// An address has colons and slashes: it rides in base64, whole.
	addr := "http://radio.example:8000/live?token=a:b&x=1"
	id = AddressID(addr)
	src, native, err = ParseID(id)
	if err != nil || src != SourceRadio {
		t.Fatalf("ParseID(%q) = %v, %v", id, src, err)
	}
	uuid, address, ok = StationOf(native)
	if !ok || uuid != "" || address != addr {
		t.Errorf("StationOf = %q, %q, %v", uuid, address, ok)
	}
	for _, bad := range []string{"", "u.", "u.!!!"} {
		if _, _, ok := StationOf(bad); ok {
			t.Errorf("StationOf(%q) is a station", bad)
		}
	}
}

func TestRadioIsNotAServicesCatalog(t *testing.T) {
	if !Owned(SourceRadio) {
		t.Error("a station asks a service something: autoplay would start a radio of it")
	}
}

func TestStationTrackAndOnAir(t *testing.T) {
	s := Station{ID: StationID("960e57c5-0601-11e8-ae97-52543be04c81"), Name: "Jazz FM", Logo: "http://j.example/l.png", Homepage: "http://j.example/"}
	tr := s.Track()
	if tr.ID != s.ID || tr.Source != SourceRadio || tr.Title != "Jazz FM" || len(tr.Artists) != 0 || tr.DurationMs != 0 ||
		len(tr.Artwork) != 1 || tr.Artwork[0].URL != s.Logo || tr.URL != s.Homepage {
		t.Errorf("track = %+v", tr)
	}
	if noLogo := (Station{ID: s.ID, Name: "x"}).Track(); len(noLogo.Artwork) != 0 {
		t.Errorf("artwork of no logo: %v", noLogo.Artwork)
	}
	got := s.OnAir("Miles Davis - So What")
	if got.ID != s.ID || got.Title != "So What" || got.ArtistNames() != "Miles Davis" || got.Album == nil || got.Album.Name != "Jazz FM" {
		t.Errorf("a song on air = %+v", got)
	}
	got = s.OnAir("  The news at nine  ")
	if got.Title != "The news at nine" || got.ArtistNames() != "Jazz FM" || got.Album != nil {
		t.Errorf("words on air = %+v", got)
	}
	if got := s.OnAir("   "); got.Title != "Jazz FM" || len(got.Artists) != 0 {
		t.Errorf("nothing on air = %+v", got)
	}
}

func TestSplitOnAir(t *testing.T) {
	for _, c := range []struct {
		in, artist, title string
		ok                bool
	}{
		{"Daft Punk - Around the World", "Daft Punk", "Around the World", true},
		{"  A  -  B  ", "A", "B", true},
		{"A - B - C", "A", "B - C", true},
		{"Station jingle", "", "", false},
		{"A-B", "", "", false},
		{" - B", "", "", false},
		{"A - ", "", "", false},
		{"", "", "", false},
	} {
		a, ti, ok := SplitOnAir(c.in)
		if a != c.artist || ti != c.title || ok != c.ok {
			t.Errorf("SplitOnAir(%q) = %q, %q, %v; want %q, %q, %v", c.in, a, ti, ok, c.artist, c.title, c.ok)
		}
	}
}
