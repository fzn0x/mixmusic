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
		file                string
		ground              Ground
		bar                 bool
		text, title, lyrics string
	}{
		{`{}`, GroundTheme, false, "", "", ""},
		{`{"nowPlayingGround":"blur-gradient","groundUnderBar":true}`, GroundBlurGradient, true, "", "", ""},
		{`{"nowPlayingGround":"sparkles"}`, GroundTheme, false, "", "", ""},
		{`{"textFont":"  Inter ","titleFont":"Quicksand","lyricsFont":" Nunito  "}`, GroundTheme, false, "Inter", "Quicksand", "Nunito"},
		{`{"textFont":"bad\nname","titleFont":"` + strings.Repeat("x", maxFontName+1) + `","lyricsFont":"no\ttabs"}`, GroundTheme, false, "", "", ""},
	} {
		s := Default()
		if err := json.Unmarshal([]byte(c.file), &s); err != nil {
			t.Fatal(err)
		}
		s = s.Clean()
		if s.NowPlayingGround != c.ground || s.GroundUnderBar != c.bar || s.TextFont != c.text || s.TitleFont != c.title || s.LyricsFont != c.lyrics {
			t.Errorf("%s: ground %q, under the bar %v, faces %q, %q and %q", c.file, s.NowPlayingGround, s.GroundUnderBar, s.TextFont, s.TitleFont, s.LyricsFont)
		}
	}
}

// TestGlassGround keeps the Glass layout's ground apart from the other
// layouts': the moving cover until the user chooses one there, whatever the
// others have, and whoever wrote the file.
func TestGlassGround(t *testing.T) {
	for _, c := range []struct {
		file          string
		others, glass Ground
	}{
		{`{}`, GroundTheme, GroundMoving},
		{`{"layout":"blend"}`, GroundTheme, GroundMoving},
		{`{"layout":"glass"}`, GroundTheme, GroundMoving},
		{`{"nowPlayingGround":"blur"}`, GroundBlur, GroundMoving},
		{`{"nowPlayingGround":"moving-cover"}`, GroundMoving, GroundMoving},
		{`{"layout":"glass","nowPlayingGround":""}`, GroundTheme, GroundMoving},
		{`{"layout":"glass","nowPlayingGround":"blur"}`, GroundBlur, GroundMoving},
		{`{"layout":"glass","nowPlayingGround":"moving-cover","glassGround":""}`, GroundMoving, GroundTheme},
		{`{"nowPlayingGround":"","glassGround":"moving-cover"}`, GroundTheme, GroundMoving},
		{`{"nowPlayingGround":"blur","glassGround":""}`, GroundBlur, GroundTheme},
		{`{"nowPlayingGround":"blur","glassGround":"sparkles"}`, GroundBlur, GroundMoving},
	} {
		s, err := Decode([]byte(c.file))
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range Layouts {
			want := c.others
			if l == LayoutGlass {
				want = c.glass
			}
			if s.Layout = l; *s.LayoutGround() != want {
				t.Errorf("%s: %s has the ground %q, want %q", c.file, l, *s.LayoutGround(), want)
			}
		}
	}
}

// TestSongVideos keeps the picture of songs' music videos off in new
// installs and in the settings of earlier versions (#686), and on once the
// user turned it on.
func TestSongVideos(t *testing.T) {
	if Default().SongVideos {
		t.Error("songs show their music video at first")
	}
	for file, want := range map[string]bool{`{}`: false, `{"musicVideos":true}`: false, `{"songVideos":true}`: true} {
		s := Default()
		if err := json.Unmarshal([]byte(file), &s); err != nil {
			t.Fatal(err)
		}
		if got := s.Clean().SongVideos; got != want {
			t.Errorf("%s: songVideos = %v", file, got)
		}
	}
}

// TestContrast has the look follow the system until the user says otherwise,
// and again for a choice this version doesn't know.
func TestContrast(t *testing.T) {
	for file, want := range map[string]Contrast{
		`{}`:                    ContrastSystem,
		`{"contrast":""}`:       ContrastSystem,
		`{"contrast":"system"}`: ContrastSystem,
		`{"contrast":"high"}`:   ContrastHigh,
		`{"contrast":"normal"}`: ContrastNormal,
		`{"contrast":"neon"}`:   ContrastSystem,
	} {
		s, err := Decode([]byte(file))
		if err != nil {
			t.Fatal(err)
		}
		if s = s.Clean(); s.Contrast != want {
			t.Errorf("%s: contrast %q, not %q", file, s.Contrast, want)
		}
	}
}
