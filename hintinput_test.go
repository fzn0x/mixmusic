package main

import "testing"

// TestHintsFitTheInput checks which text of a hint each input gets (#1299):
// the keys where the window shows them, the remote's words on a TV that
// shows none, and the touch words elsewhere.
func TestHintsFitTheInput(t *testing.T) {
	text := func() string { return "press Alt+Up" }
	touch := func() string { return "drag" }
	remote := func() string { return "press OK" }
	for _, c := range []struct {
		name     string
		goos     string
		tv, keys bool
		want     string
	}{
		{"windows", "windows", false, true, "press Alt+Up"},
		{"linux", "linux", false, true, "press Alt+Up"},
		{"macOS names Option", "darwin", false, true, "press Option+Up"},
		{"iPad with a keyboard", "ios", false, true, "press Option+Up"},
		{"phone without keys", "android", false, false, "drag"},
		{"tv remote", "android", true, false, "press OK"},
		{"tv with a keyboard", "android", true, true, "press Alt+Up"},
	} {
		if got := hintOn(c.goos, c.tv, c.keys, text, touch, remote); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// TestNameKeys checks that macOS calls Alt Option as a word, in any
// language, and that other systems and other words stay.
func TestNameKeys(t *testing.T) {
	for _, c := range []struct{ goos, in, want string }{
		{"darwin", "Alt+Pfeil nach oben oder Alt+Pfeil nach unten", "Option+Pfeil nach oben oder Option+Pfeil nach unten"},
		{"darwin", "move it with Alt and the arrows", "move it with Option and the arrows"},
		{"darwin", "Ctrl+K, Shift, Alternate", "Ctrl+K, Shift, Alternate"},
		{"windows", "Alt+Up", "Alt+Up"},
		{"linux", "Alt+Up", "Alt+Up"},
	} {
		if got := nameKeys(c.goos, c.in); got != c.want {
			t.Errorf("%s %q: got %q, want %q", c.goos, c.in, got, c.want)
		}
	}
}

// TestTapOrOK checks the word for a press: a tap, or OK on a TV.
func TestTapOrOK(t *testing.T) {
	tap, ok := func() string { return "tap" }, func() string { return "ok" }
	if tapOrOK(false, tap, ok) != "tap" || tapOrOK(true, tap, ok) != "ok" {
		t.Error("tapOrOK picked the wrong text")
	}
}
