package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// copiedTexts gathers what the app puts on the clipboard.
func copiedTexts(t *testing.T) func() string {
	var last string
	was := copyText
	copyText = func(text string) { last = text }
	t.Cleanup(func() { copyText = was })
	return func() string {
		text := last
		last = ""
		return text
	}
}

// TestLyricsCopy copies a line of the lyrics, and all of them, from the
// line's menu, as the lines show: with their background vocals, and with the
// credit their source asks for.
func TestLyricsCopy(t *testing.T) {
	copied := copiedTexts(t)
	s := newTestShell(t)
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true,
		Source: "Unison", SourceURL: "https://unison.test/song", By: "Ann", ByURL: "https://unison.test/ann",
		Lines: []lyrics.Line{{Text: ""}, {TimeMs: 1000, Text: "Paper kites"}, {TimeMs: 2000, Text: "Over the river (over)", Background: []lyrics.Vocal{{Text: "(over)"}}},
			{TimeMs: 3000}, {TimeMs: 3500, Text: "♪ "}, {TimeMs: 4000, Text: "Under the bridge"}, {TimeMs: 5000}}}}
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 900)
	s.open("/lyrics")
	tt.Frame()

	const credit = "\n\nLyrics from Unison (https://unison.test/song) · submitted by Ann (https://unison.test/ann)"
	chooseIn(t, s, tt, "Paper kites", "Copy line")
	if got := copied(); got != "Paper kites"+credit || !tt.HasText("Copied the line") {
		t.Errorf("Copy line copied %q, and says %q", got, tt.Texts())
	}
	chooseIn(t, s, tt, "Over the river", "Copy line")
	if got := copied(); got != "Over the river (over)"+credit {
		t.Errorf("a line with background vocals copied %q", got)
	}
	chooseIn(t, s, tt, "Under the bridge", "Copy lyrics")
	if got, want := copied(), "Paper kites\nOver the river (over)\n\nUnder the bridge"+credit; got != want || !tt.HasText("Copied the lyrics") {
		t.Errorf("Copy lyrics copied %q, want %q, and says %q", got, want, tt.Texts())
	}
	// A line without words has none of its own to copy.
	if err := tt.RightClick("♪"); err != nil {
		t.Fatal(err)
	}
	if menu := tt.Menu(); !slices.Equal(menu, []string{"Copy lyrics"}) {
		t.Errorf("the menu of a line without words holds %q", menu)
	}
	tt.CloseMenu()
}

// TestLyricsCopyKeepsMenu keeps a line's menu while the song goes on to the
// line, which makes it again.
func TestLyricsCopyKeepsMenu(t *testing.T) {
	copied := copiedTexts(t)
	s, tt := copyStage(t, 9500*time.Millisecond)
	// MyGo's own menu, which goes with what it opened on, as the system's
	// doesn't.
	tt.SetSystemMenus(false)
	for _, stage := range []bool{true, false} {
		if !stage {
			s.toggleStage()
			drain(s)
			s.open("/lyrics")
			tt.Advance(time.Second)
		}
		s.p.Time(9500*time.Millisecond, 200*time.Second)
		s.settle(t, func(st player.State) bool { return st.Position == 9500*time.Millisecond })
		tt.Advance(time.Second)
		if err := tt.RightClick("Lifts me, sets me down again"); err != nil {
			t.Fatal(err)
		}
		s.p.Time(19500*time.Millisecond, 200*time.Second)
		s.settle(t, func(st player.State) bool { return st.Position == 19500*time.Millisecond })
		tt.Frame()
		chooseDrawn(t, s, tt, "Copy line")
		if got := copied(); got != "Lifts me, sets me down again" {
			t.Errorf("on the stage %v, copied %q", stage, got)
		}
	}
}

// TestLyricsCopyLatin copies the words in the letters they show in.
func TestLyricsCopyLatin(t *testing.T) {
	copied := copiedTexts(t)
	s, texts := romanizedIn(t, "ko", seoulLines)
	for _, c := range []struct{ how, shows, want string }{
		{settings.RomanizeUnder, seoulLines[1].Text, seoulLines[1].Text},
		{settings.RomanizeOnly, seoulRoman[1], seoulRoman[1]},
	} {
		s.setPref(func(st *settings.Settings) { st.LyricsRomanize = map[string]string{"ko": c.how} })
		texts()
		tt := testerOf(t, s, 1280, 900)
		tt.Frame()
		chooseIn(t, s, tt, c.shows, "Copy line")
		if got := copied(); got != c.want {
			t.Errorf("romanized %q, copied %q, want %q", c.how, got, c.want)
		}
		chooseIn(t, s, tt, c.shows, "Copy lyrics")
		if got := copied(); !strings.Contains(got, c.want+"\n") && !strings.HasSuffix(got, c.want) {
			t.Errorf("romanized %q, all copied is %q", c.how, got)
		}
	}
}

// TestLyricsCopyCredit ends what is copied with where the words come from,
// where the source asks for it.
func TestLyricsCopyCredit(t *testing.T) {
	for _, c := range []struct {
		ly   lyrics.Lyrics
		want string
	}{
		{lyrics.Lyrics{Source: "LRCLIB"}, "words"},
		{lyrics.Lyrics{}, "words"},
		{lyrics.Lyrics{Source: "Better Lyrics", SourceURL: "https://better.test"}, "words\n\nLyrics from Better Lyrics (https://better.test)"},
		{lyrics.Lyrics{Source: "Unison", SourceURL: "https://unison.test/song", By: "Ann", ByURL: "https://unison.test/ann"},
			"words\n\nLyrics from Unison (https://unison.test/song) · submitted by Ann (https://unison.test/ann)"},
		{lyrics.Lyrics{Source: "Unison", SourceURL: "https://unison.test/song", By: "Ann"},
			"words\n\nLyrics from Unison (https://unison.test/song) · submitted by Ann"},
	} {
		if got := withLyricsCredit("words", c.ly); got != c.want {
			t.Errorf("%+v: %q, want %q", c.ly, got, c.want)
		}
	}
}

// TestPhoneLyricsCopy opens a line's menu as a finger rests on it, headed by
// the line, and plays nothing from there.
func TestPhoneLyricsCopy(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	copied := copiedTexts(t)
	asDevice(t, "android", 390, 844)
	s, tt := copyStage(t, 9500*time.Millisecond)
	r, ok := tt.Find("Slow wind over the pier")
	if !ok {
		t.Fatalf("no line to hold: %q", tt.Texts())
	}
	mid := pt(r.X+r.W/2, r.Y+r.H/2)
	tt.FingerDown(mid)
	tt.Advance(700 * time.Millisecond)
	tt.FingerUp(mid)
	settle(tt)
	if menu, want := drawnMenu(tt), []string{"Slow wind over the pier", locales.LyricsCopyLine(), locales.LyricsCopyAll()}; !slices.Equal(menu, want) {
		t.Fatalf("the menu holds %q, want %q", menu, want)
	}
	chooseDrawn(t, s, tt, locales.LyricsCopyLine())
	if got := copied(); got != "Slow wind over the pier" {
		t.Errorf("copied %q", got)
	}
	if st := s.p.State(); st.Position != 9500*time.Millisecond {
		t.Errorf("holding the line moved the song to %v", st.Position)
	}
}

// copyStage shows the full-screen lyrics of stageSong, with the song at
// pos.
func copyStage(t *testing.T, pos time.Duration) (*shell, *ui.Tester) {
	t.Helper()
	s, tt := stageOn(t, stageSong, pos, false)
	s.setPref(func(st *settings.Settings) { st.LyricsBall = false })
	tt.Advance(time.Second)
	return s, tt
}
