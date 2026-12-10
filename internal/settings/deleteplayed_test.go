package settings

import "testing"

// TestDeletePlayedEpisodes keeps downloaded episodes after they are
// played, in new installs and in the settings of earlier versions (#683),
// until the user turns the removal on.
func TestDeletePlayedEpisodes(t *testing.T) {
	if Default().DeletePlayedEpisodes {
		t.Error("a new install deletes the episodes played")
	}
	if s, err := Decode([]byte(`{"downloadOnMetered": true}`)); err != nil || s.DeletePlayedEpisodes {
		t.Errorf("settings of before delete the episodes played %v: %v", s.DeletePlayedEpisodes, err)
	}
	if s, err := Decode([]byte(`{"deletePlayedEpisodes": true}`)); err != nil || !s.DeletePlayedEpisodes {
		t.Errorf("turned on, the episodes played stay %v: %v", s.DeletePlayedEpisodes, err)
	}
}
