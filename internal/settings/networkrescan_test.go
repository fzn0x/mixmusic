package settings

import "testing"

// TestNetworkRescanClean keeps the minutes between the scans of the music
// folders on a network drive one of the choices (#925): the one below
// another, and 15 for a settings file from before them.
func TestNetworkRescanClean(t *testing.T) {
	for in, want := range map[int]int{-5: 0, 0: 0, 4: 0, 5: 5, 14: 5, 15: 15, 59: 15, 60: 60, 600: 60} {
		if got := (LocalFiles{NetworkRescan: in}).clean().NetworkRescan; got != want {
			t.Errorf("every %d minutes cleans to %d, want %d", in, got, want)
		}
	}
	s, err := Decode([]byte(`{"musicFolders": []}`))
	if err != nil || s.NetworkRescan != 15 {
		t.Errorf("a file from before: every %d minutes, %v", s.NetworkRescan, err)
	}
}
