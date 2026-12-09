package settings

import (
	"encoding/json"
	"testing"
)

// TestFontNotice tells of missing fonts in new installs and in files that
// say nothing of it, until the file turns it off.
func TestFontNotice(t *testing.T) {
	for file, want := range map[string]bool{`{}`: true, `{"keepOnTop":true}`: true, `{"fontNotice":false}`: false, `{"fontNotice":true}`: true} {
		s := Default()
		if err := json.Unmarshal([]byte(file), &s); err != nil {
			t.Fatal(err)
		}
		if s.Clean().FontNotice != want {
			t.Errorf("%s tells of missing fonts %v, not %v", file, s.FontNotice, want)
		}
	}
	if !Default().FontNotice {
		t.Error("a new install doesn't tell of missing fonts")
	}
}
