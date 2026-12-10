package settings

import "testing"

// TestMiniShape opens the mini player as a bar in new installs and in the
// settings of earlier versions, which don't have the key, keeps the shapes
// it has, and reads any other value as a bar (#608).
func TestMiniShape(t *testing.T) {
	for file, want := range map[string]string{
		`{}`:                     MiniBar,
		`{"miniPanel":"queue"}`:  MiniBar,
		`{"miniShape":"strip"}`:  MiniStrip,
		`{"miniShape":"bar"}`:    MiniBar,
		`{"miniShape":"card"}`:   MiniCard,
		`{"miniShape":"Card"}`:   MiniBar,
		`{"miniShape":""}`:       MiniBar,
		`{"miniShape":"square"}`: MiniBar,
		`{"miniShape":"strip "}`: MiniBar,
	} {
		s, err := Decode([]byte(file))
		if err != nil {
			t.Fatal(err)
		}
		if got := s.Clean().MiniShape; got != want {
			t.Errorf("%s opens the mini player as %q, not %q", file, got, want)
		}
	}
	if Default().MiniShape != MiniBar {
		t.Error("a new install opens the mini player as something but a bar")
	}
}
