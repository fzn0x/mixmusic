package settings

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestMusicVideoLook gives the settings of earlier versions the music
// videos' defaults (#602): the square frame, Auto, and the lyrics on the
// picture; a height no menu offers is Auto.
func TestMusicVideoLook(t *testing.T) {
	for _, c := range []struct {
		file    string
		larger  bool
		quality int
		lyrics  bool
	}{
		{`{}`, false, 0, true},
		{`{"musicVideos":true}`, false, 0, true},
		{`{"musicVideoLarger":true,"musicVideoQuality":720,"musicVideoLyrics":false}`, true, 720, false},
		{`{"musicVideoQuality":1000}`, false, 0, true},
		{`{"musicVideoQuality":4320}`, false, 0, true},
		{`{"musicVideoQuality":-1}`, false, 0, true},
	} {
		s := Default()
		if err := json.Unmarshal([]byte(c.file), &s); err != nil {
			t.Fatal(err)
		}
		s = s.Clean()
		if s.MusicVideoLarger != c.larger || s.MusicVideoQuality != c.quality || s.MusicVideoLyrics != c.lyrics {
			t.Errorf("%s: larger %v, quality %d, lyrics %v", c.file, s.MusicVideoLarger, s.MusicVideoQuality, s.MusicVideoLyrics)
		}
	}
}

// TestGroundAndTypeface keeps the theme's ground and faces in new installs
// and those of earlier versions (#602), and cleans what a hand edit puts.
func TestGroundAndTypeface(t *testing.T) {
	for _, c := range []struct {
		file        string
		ground      Ground
		bar         bool
		text, title string
	}{
		{`{}`, GroundTheme, false, "", ""},
		{`{"nowPlayingGround":"blur-gradient","groundUnderBar":true}`, GroundBlurGradient, true, "", ""},
		{`{"nowPlayingGround":"sparkles"}`, GroundTheme, false, "", ""},
		{`{"textFont":"  Inter ","titleFont":"Quicksand"}`, GroundTheme, false, "Inter", "Quicksand"},
		{`{"textFont":"bad\nname","titleFont":"` + strings.Repeat("x", maxFontName+1) + `"}`, GroundTheme, false, "", ""},
	} {
		s := Default()
		if err := json.Unmarshal([]byte(c.file), &s); err != nil {
			t.Fatal(err)
		}
		s = s.Clean()
		if s.NowPlayingGround != c.ground || s.GroundUnderBar != c.bar || s.TextFont != c.text || s.TitleFont != c.title {
			t.Errorf("%s: ground %q, under the bar %v, faces %q and %q", c.file, s.NowPlayingGround, s.GroundUnderBar, s.TextFont, s.TitleFont)
		}
	}
}
