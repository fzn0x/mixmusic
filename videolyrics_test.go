package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/lyrics"
)

// within tells whether the box of what shows text in the last frame of tt
// lies inside frame: the first that shows it.
func within(tt *ui.Tester, text string, frame ui.Rect) bool {
	r, ok := tt.Find(text)
	return ok && r.X >= frame.X && r.X+r.W <= frame.X+frame.W+0.5 && r.Y >= frame.Y && r.Y+r.H <= frame.Y+frame.H+0.5
}

// TestVideoLyrics lays the line sung over the foot of a music video's
// picture, with the lyrics' credit for the song's first seconds (#602); the
// switch beside the video button, on at first, takes them off, and the
// settings keep it.
func TestVideoLyrics(t *testing.T) {
	track := musicVideo()
	s, tt, page, _ := videoShell(t, track)
	s.loads["lyrics:"+track.ID] = &loaded[lyrics.Lyrics]{done: true, value: floatingSong}
	waitScript(t, s, page, "mv.load(")
	drain(s)
	tt.Frame()
	frame, ok := tt.Find("Music video: " + track.Title)
	if !ok {
		t.Fatalf("no picture: %q", tt.Texts())
	}
	for _, text := range []string{"Paper boats on the river", "lyrics from LRCLIB"} {
		if !within(tt, text, frame) {
			t.Errorf("%q isn't over the picture: %q", text, tt.Texts())
		}
	}
	// Past the song's first seconds, the credit goes; the line sung then
	// shows.
	s.p.Seek(31 * time.Second)
	s.settle(t, func(st player.State) bool { return st.Position >= 31*time.Second })
	drain(s)
	tt.Frame()
	if !within(tt, "Carry what the morning said", frame) || within(tt, "lyrics from LRCLIB", frame) {
		t.Errorf("after a seek, the picture shows %q", tt.Texts())
	}
	if !turnedOn(tt, "Lyrics on the video") {
		t.Error("the switch of the lyrics on the picture reads as off")
	}
	if err := tt.Click("Lyrics on the video"); err != nil {
		t.Fatal(err)
	}
	drain(s)
	tt.Frame()
	if turnedOn(tt, "Lyrics on the video") {
		t.Error("the switch of the lyrics off the picture reads as on")
	}
	if within(tt, "Carry what the morning said", frame) {
		t.Error("the switch doesn't take the lyrics off the picture")
	}
	if s.svc.Preferences.Get().MusicVideoLyrics {
		t.Error("the settings don't keep the lyrics off")
	}
}

// TestVideoLyricsUntimed lays nothing over the picture of a song whose
// lyrics aren't synced.
func TestVideoLyricsUntimed(t *testing.T) {
	track := musicVideo()
	s, tt, page, _ := videoShell(t, track)
	s.loads["lyrics:"+track.ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Source: "LRCLIB",
		Lines: []lyrics.Line{{Text: "Paper boats on the river"}}}}
	waitScript(t, s, page, "mv.load(")
	drain(s)
	tt.Frame()
	frame, _ := tt.Find("Music video: " + track.Title)
	if within(tt, "Paper boats on the river", frame) || within(tt, "lyrics from LRCLIB", frame) {
		t.Errorf("plain lyrics show over the picture: %q", tt.Texts())
	}
}
