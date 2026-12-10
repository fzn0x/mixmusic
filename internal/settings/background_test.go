package settings

import "testing"

// TestBackground keeps no picture in new installs and in the settings of
// earlier versions, which don't have the key, with the defaults the picture
// takes when one is chosen, and holds every value in its range (#667).
func TestBackground(t *testing.T) {
	s, err := Decode([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	b := s.Clean().Background
	want := Background{On: true, Blur: 24, Contrast: 100, Brightness: 100, Fit: BackgroundFill, FocalX: 0.5, FocalY: 0.5, Dim: 40, Panels: 70, MiniPlayer: true}
	if b != want || b.Shows() {
		t.Errorf("a new install has %+v", b)
	}
	// The ends of each range, and what is past them.
	s, err = Decode([]byte(`{"background":{"file":"picture-0123456789ab.png","blur":99,"contrast":10,"brightness":900,"fit":"stretch","focalX":2,"focalY":-1,"dim":100,"panels":0}}`))
	if err != nil {
		t.Fatal(err)
	}
	b = s.Clean().Background
	if b.Blur != 60 || b.Contrast != 50 || b.Brightness != 200 || b.Fit != BackgroundFill || b.FocalX != 0.5 || b.FocalY != 0.5 || b.Dim != 85 || b.Panels != 15 {
		t.Errorf("out of range values became %+v", b)
	}
	if !b.On || !b.Shows() {
		t.Errorf("a picture that was chosen doesn't show: %+v", b)
	}
	b.On = false
	if b.Shows() || b.File == "" {
		t.Error("turning the picture off loses it or still shows it")
	}
}

// TestBackgroundFileStaysInItsFolder forgets a name that could reach a
// file outside the background folder.
func TestBackgroundFileStaysInItsFolder(t *testing.T) {
	for name, ok := range map[string]bool{
		"picture-0123456789ab.jpg": true, "picture-0123456789ab.gif": true, "picture-0123456789ab.png": true,
		"": false, "../settings.json": false, "picture-0123456789ab.exe": false, `picture-0123456789ab.jpg\..\x`: false,
		"picture-01234.jpg": false, "sub/picture-0123456789ab.jpg": false,
	} {
		if ValidBackgroundFile(name) != ok {
			t.Errorf("ValidBackgroundFile(%q) = %v", name, !ok)
		}
		s := Default()
		s.Background.File = name
		if got := s.Clean().Background.File; ok && got != name || !ok && got != "" {
			t.Errorf("Clean keeps %q as %q", name, got)
		}
	}
}
