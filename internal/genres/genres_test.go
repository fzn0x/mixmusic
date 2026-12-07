package genres

import (
	"slices"
	"testing"
)

// TestNames lists more than 110 genres, each once, as MusicBrainz names
// them: in lower case.
func TestNames(t *testing.T) {
	if len(names) < 110 {
		t.Errorf("%d genres, want at least 110", len(names))
	}
	seen := map[string]bool{}
	for _, n := range names {
		if seen[key(n)] {
			t.Errorf("%q twice", n)
		}
		seen[key(n)] = true
		if Display(n) == "" {
			t.Errorf("%q has no name to show", n)
		}
	}
	if !slices.IsSorted(names) {
		t.Error("the genres aren't in order")
	}
}

// TestPick keeps the genres of the list, the first two, written as
// MusicBrainz names them however a tag spells them.
func TestPick(t *testing.T) {
	got := Pick([]string{"seen live", "Synth Pop", "female vocalists", "synth-pop", "R&B", "rock"}, 2)
	if !slices.Equal(got, []string{"synth-pop", "r&b"}) {
		t.Errorf("picked %q", got)
	}
	if got := Pick([]string{"british"}, 2); len(got) != 0 {
		t.Errorf("picked %q of no genre", got)
	}
	if Display("r&b") != "R&B" || Display("hip hop") != "Hip hop" || Display("forró") != "Forró" {
		t.Errorf("shown as %q, %q, %q", Display("r&b"), Display("hip hop"), Display("forró"))
	}
}
