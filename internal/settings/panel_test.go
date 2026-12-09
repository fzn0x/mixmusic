package settings

import "testing"

// TestPanel keeps the side panel the window showed, the comments too
// (#585), and shows the queue for one it doesn't know.
func TestPanel(t *testing.T) {
	for file, want := range map[string]string{
		`{}`:                    "queue",
		`{"panel":"queue"}`:     "queue",
		`{"panel":"lyrics"}`:    "lyrics",
		`{"panel":"comments"}`:  "comments",
		`{"panel":"none"}`:      "none",
		`{"panel":"Comments"}`:  "queue",
		`{"panel":"something"}`: "queue",
	} {
		s, err := Decode([]byte(file))
		if err != nil {
			t.Fatal(err)
		}
		if got := s.Clean().Panel; got != want {
			t.Errorf("%s shows the panel %q, not %q", file, got, want)
		}
	}
}
