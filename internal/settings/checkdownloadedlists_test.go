package settings

import (
	"encoding/json"
	"testing"
)

// TestCheckDownloadedLists keeps new installs and the settings of earlier
// versions from reading the downloaded playlists in the background (#677)
// until the user turns it on.
func TestCheckDownloadedLists(t *testing.T) {
	for file, want := range map[string]bool{`{}`: false, `{"checkDownloadedLists":true}`: true, `{"checkDownloadedLists":false}`: false} {
		s := Default()
		if err := json.Unmarshal([]byte(file), &s); err != nil {
			t.Fatal(err)
		}
		if s = s.Clean(); s.CheckDownloadedLists != want {
			t.Errorf("%s: CheckDownloadedLists %v, not %v", file, s.CheckDownloadedLists, want)
		}
	}
}
