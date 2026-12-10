package settings

import (
	"encoding/json"
	"testing"
)

// TestOwnFiles has new installs and the settings of earlier versions play
// a file of this computer when a stream fails (#680), until the user turns
// it off.
func TestOwnFiles(t *testing.T) {
	for file, want := range map[string]bool{`{}`: true, `{"ownFiles":true}`: true, `{"ownFiles":false}`: false} {
		s := Default()
		if err := json.Unmarshal([]byte(file), &s); err != nil {
			t.Fatal(err)
		}
		if s = s.Clean(); s.OwnFiles != want {
			t.Errorf("%s: OwnFiles %v, not %v", file, s.OwnFiles, want)
		}
	}
}
