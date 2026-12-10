package media

import "testing"

// TestSongKey tells the uploads and versions of one song as one, and two
// songs of one title apart by their first artist.
func TestSongKey(t *testing.T) {
	song := func(title string, artists ...string) Track {
		tr := Track{Title: title}
		for _, a := range artists {
			tr.Artists = append(tr.Artists, Ref{Name: a})
		}
		return tr
	}
	if a, b := SongKey(song("Hello (Official Video)", "Adele")), SongKey(song("hello", "ADELE", "Guest")); a != b {
		t.Errorf("one song: %q and %q", a, b)
	}
	if a, b := SongKey(song("Hello", "Adele")), SongKey(song("Hello", "Lionel Richie")); a == b {
		t.Errorf("two songs share %q", a)
	}
	if got := Letters("Beyoncé – Halo!"); got != "beyoncéhalo" {
		t.Errorf("Letters: %q", got)
	}
}
