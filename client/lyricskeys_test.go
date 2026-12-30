package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// longSong is lyrics of 40 lines, two seconds each, some with a translation.
func longSong() lyrics.Lyrics {
	ly := lyrics.Lyrics{Synced: true, Source: "Unison"}
	for i := range 40 {
		ly.Lines = append(ly.Lines, lyrics.Line{TimeMs: 2000 * i, Text: fmt.Sprintf("Line number %d", i)})
	}
	return ly
}

// lyricsViews are the views of the lyrics that keys reach, and what opens each.
var lyricsViews = []struct {
	name string
	open func(s *shell)
	view func(s *shell) *lyricsScroll
}{
	{"the panel", func(s *shell) { s.open("/lyrics") }, func(s *shell) *lyricsScroll { return &s.lyricsView.panel }},
	{"Now playing", func(s *shell) { s.open("/now-playing") }, func(s *shell) *lyricsScroll { return &s.lyricsView.page }},
	{"the full-screen lyrics", (*shell).toggleStage, func(s *shell) *lyricsScroll { return &s.lyricsView.stage }},
	{"the full-screen player", (*shell).toggleFullPlayer, func(s *shell) *lyricsScroll { return &s.lyricsView.full }},
}

// keysOn is a window that plays the first track, paused at 9 seconds, in the
// line number 4 of ly, with the lyrics' view that open opens.
func keysOn(t *testing.T, ly lyrics.Lyrics, open func(s *shell)) (*shell, *ui.Tester) {
	t.Helper()
	s := newTestShell(t)
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: ly}
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	s.p.Pause()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	tt := testerOf(t, s, 1280, 900)
	open(s)
	drain(s)
	tt.Frame()
	tt.Advance(time.Second)
	sungAtTime(t, s, tt, 9*time.Second)
	return s, tt
}

// focusedNow is what screen readers have the focus on.
func focusedNow(tt *ui.Tester) ui.AccessInfo {
	for _, a := range tt.AccessAll() {
		if a.Focused {
			return a
		}
	}
	return ui.AccessInfo{}
}

// tabToLyrics presses Tab until the lyrics of view have the focus.
func tabToLyrics(t *testing.T, tt *ui.Tester, view *lyricsScroll) {
	t.Helper()
	if view.list == nil {
		t.Fatalf("no lyrics show: %q", tt.Texts())
	}
	for range 80 {
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		if ui.Untrack(view.list.Focused) {
			return
		}
	}
	t.Fatalf("Tab never reaches the lyrics: it is at %+v", focusedNow(tt))
}

// pressIn presses key with mods, and lets what it does settle.
func pressIn(s *shell, tt *ui.Tester, mods ui.Modifiers, key ui.Key) {
	tt.Key(mods, key)
	drain(s)
	settle(tt)
}

// roomForLyrics makes the window tall enough for the lyrics of the now playing
// page, which are under its cover, for a pointer to reach them.
func roomForLyrics(s *shell, tt *ui.Tester, view *lyricsScroll) {
	if view == &s.lyricsView.page {
		tt.Resize(1280, 1500)
		drain(s)
		settle(tt)
	}
}

// spaceLyrics has every view of the lyrics made again.
func spaceLyrics(s *shell, tt *ui.Tester, spacing float64) {
	s.setPref(func(st *settings.Settings) { st.LyricsSpacing = spacing })
	drain(s)
	settle(tt)
}

// nextLyrics plays the next song, whose lyrics are ly.
func nextLyrics(t *testing.T, s *shell, tt *ui.Tester, ly *loaded[lyrics.Lyrics]) {
	t.Helper()
	s.loads["lyrics:"+testTracks[1].ID] = ly
	s.p.Next()
	s.settle(t, func(st player.State) bool { return st.Index == 1 })
	drain(s)
	settle(tt)
}

// lyricInSight tells whether line i of view's lyrics is in sight.
func lyricInSight(tt *ui.Tester, view *lyricsScroll, i int) bool {
	r, ok := tt.Find(fmt.Sprintf("Line number %d", i))
	b := view.list.Bounds()
	return ok && r.Y >= b.Y && r.Y+r.H <= b.Y+b.H
}

// TestLyricsKeys goes through the lyrics by keyboard in each view that shows
// them, and has screen readers read where the keys are, and the line sung.
func TestLyricsKeys(t *testing.T) {
	for _, v := range lyricsViews {
		t.Run(v.name, func(t *testing.T) {
			s, tt := keysOn(t, longSong(), v.open)
			throughLyrics(t, s, tt, v.view(s))
		})
	}
}

func throughLyrics(t *testing.T, s *shell, tt *ui.Tester, view *lyricsScroll) {
	t.Helper()
	press := func(key ui.Key) {
		t.Helper()
		tt.Key(0, key)
		drain(s)
		settle(tt)
	}
	current := func() (names []string) {
		for _, a := range tt.AccessAll() {
			if a.Current == ui.CurrentItem && a.Role == ui.RoleListItem {
				names = append(names, a.Name)
			}
		}
		return names
	}
	if got := current(); len(got) != 1 || got[0] != "Line number 4" {
		t.Errorf("the current lines are %q, not the one sung", got)
	}
	tabToLyrics(t, tt, view)
	if a := focusedNow(tt); a.Role != ui.RoleList || a.Name != locales.EpisodeLyrics() || a.Description == "" {
		t.Errorf("Tab reaches %+v", a)
	}
	if on := ui.Untrack(view.keys.on.Get); on != 4 {
		t.Errorf("the focus shows on line %d, not on the one sung", on)
	}
	// The arrows go by lines, from the one sung.
	press(ui.KeyDown)
	press(ui.KeyDown)
	if a := focusedNow(tt); a.Name != "Line number 6" {
		t.Errorf("two lines down, the focus is on %q", a.Name)
	}
	press(ui.KeyUp)
	if a := focusedNow(tt); a.Name != "Line number 5" {
		t.Errorf("a line up, the focus is on %q", a.Name)
	}
	press(ui.KeyEnd)
	press(ui.KeyUp)
	if a := focusedNow(tt); a.Name != "Line number 39" || a.Offscreen {
		t.Errorf("at the end, the focus is on %+v", a)
	}
	// They stay there as the song goes on, however long they are read.
	tt.Advance(3 * lyricsPause())
	sungAtTime(t, s, tt, 13*time.Second)
	if a := focusedNow(tt); a.Name != "Line number 39" || a.Offscreen {
		t.Errorf("as the song goes on, the focus is on %+v", a)
	}
	// Backspace goes back to the line sung.
	press(ui.KeyBackspace)
	tt.Advance(time.Second)
	if a := focusedNow(tt); a.Name != "Line number 6" {
		t.Errorf("back at the line sung, the focus is on %q", a.Name)
	}
	if r, ok := tt.Find("Line number 6"); !ok || r.Y < 100 || r.Y > 800 || ui.Untrack(view.keys.on.Get) != 6 {
		t.Errorf("back at the line sung, it is at %v, %v, and the focus on %d", r, ok, ui.Untrack(view.keys.on.Get))
	}
	// Enter plays from the line.
	press(ui.KeyDown)
	press(ui.KeyDown)
	press(ui.KeyEnter)
	s.settle(t, func(st player.State) bool { return st.Position == 16*time.Second })
	if view.keys.away.Peek() {
		t.Error("the lyrics don't follow the song they play from")
	}
	// Tab leaves them in one press, and Shift+Tab comes back.
	tt.Key(0, ui.KeyTab)
	settle(tt)
	if ui.Untrack(view.list.Focused) || ui.Untrack(view.keys.on.Get) != -1 {
		t.Errorf("Tab stays in the lyrics, on %+v", focusedNow(tt))
	}
	// From the line sung, not from the line the keys were on: nor does a screen
	// reader find that one, and read it by itself as the song comes to it.
	press(ui.KeyDown)
	pressIn(s, tt, ui.Shift, ui.KeyTab)
	if !ui.Untrack(view.list.Focused) {
		t.Fatalf("Shift+Tab goes to %+v, not back to the lyrics", focusedNow(tt))
	}
	for _, line := range []int{8, 9} {
		sungAtTime(t, s, tt, time.Duration(2*line)*time.Second+500*time.Millisecond)
		if a := focusedNow(tt); a.Role != ui.RoleList || ui.Untrack(view.keys.on.Get) != line {
			t.Errorf("back in the lyrics at line %d, the focus shows on %d, and screen readers have it on %+v", line, ui.Untrack(view.keys.on.Get), a)
		}
	}
}

// TestLyricsKeysGoOn has screen readers leave the line that Enter played, or
// Backspace went back to, as the song goes on from it: Enter would play from
// another than theirs, and they would read it as the song comes to it again.
func TestLyricsKeysGoOn(t *testing.T) {
	for _, v := range lyricsViews {
		for _, key := range []ui.Key{ui.KeyEnter, ui.KeyBackspace} {
			t.Run(fmt.Sprintf("%s, %v", v.name, key), func(t *testing.T) {
				s, tt := keysOn(t, longSong(), v.open)
				view := v.view(s)
				tabToLyrics(t, tt, view)
				pressIn(s, tt, 0, ui.KeyDown)
				pressIn(s, tt, 0, key)
				line := 4
				if key == ui.KeyEnter {
					line = 5
					s.settle(t, func(st player.State) bool { return st.Position == 10*time.Second })
				}
				sungAtTime(t, s, tt, time.Duration(2*line)*time.Second+500*time.Millisecond)
				if a := focusedNow(tt); a.Name != fmt.Sprintf("Line number %d", line) {
					t.Errorf("on the line sung, the focus is on %+v", a)
				}
				for _, sung := range []int{line + 1, line + 3, 30, line, line + 1} {
					sungAtTime(t, s, tt, time.Duration(2*sung)*time.Second+500*time.Millisecond)
					if a := focusedNow(tt); a.Role != ui.RoleList || a.Description != "" || ui.Untrack(view.keys.on.Get) != sung {
						t.Errorf("with line %d sung, the focus shows on %d, and screen readers have it on %+v", sung, ui.Untrack(view.keys.on.Get), a)
					}
				}
				pressIn(s, tt, 0, ui.KeyDown)
				if a := focusedNow(tt); a.Name != fmt.Sprintf("Line number %d", line+2) {
					t.Errorf("a line down, the focus is on %+v", a)
				}
				// They have their help again as they come back.
				pressIn(s, tt, 0, ui.KeyTab)
				pressIn(s, tt, ui.Shift, ui.KeyTab)
				if a := focusedNow(tt); a.Role != ui.RoleList || a.Description != locales.LyricsKeys() {
					t.Errorf("back in the lyrics, screen readers have the focus on %+v", a)
				}
			})
		}
	}
}

// TestLyricsKeysPlain goes through lyrics without times, which play from no
// line and follow no song.
func TestLyricsKeysPlain(t *testing.T) {
	ly := longSong()
	ly.Synced = false
	for i := range ly.Lines {
		ly.Lines[i].TimeMs = 0
	}
	s, tt := keysOn(t, ly, lyricsViews[0].open)
	view := &s.lyricsView.panel
	for _, a := range tt.AccessAll() {
		if a.Current == ui.CurrentItem && a.Role == ui.RoleListItem {
			t.Errorf("%q is the current line of lyrics without times", a.Name)
		}
	}
	tabToLyrics(t, tt, view)
	at := s.p.State().Position
	for _, key := range []ui.Key{ui.KeyDown, ui.KeyDown, ui.KeyDown, ui.KeyEnter} {
		tt.Key(0, key)
		drain(s)
		settle(tt)
	}
	if a := focusedNow(tt); a.Name != "Line number 2" || s.p.State().Position != at {
		t.Errorf("the focus is on %q, and the song at %v, not %v", a.Name, s.p.State().Position, at)
	}
}

// TestLyricsKeysMadeAgain keeps the focus, and the line the keys are on, as
// the lyrics are made again beside them, and starts over with the next song.
func TestLyricsKeysMadeAgain(t *testing.T) {
	for _, v := range lyricsViews {
		t.Run(v.name, func(t *testing.T) {
			s, tt := keysOn(t, longSong(), v.open)
			view := v.view(s)
			tabToLyrics(t, tt, view)
			for range 3 {
				tt.Key(0, ui.KeyDown)
				settle(tt)
			}
			was := view.list
			s.setPref(func(st *settings.Settings) { st.LyricsSpacing = 1.5 })
			drain(s)
			settle(tt)
			if view.list == was {
				t.Fatal("the lyrics weren't made again")
			}
			if a := focusedNow(tt); a.Name != "Line number 7" || a.Offscreen || !view.keysAway() || !view.reading.Peek() {
				t.Errorf("made again, the focus is on %+v, away %v, read %v", a, view.keysAway(), view.reading.Peek())
			}
			tt.Key(0, ui.KeyDown)
			settle(tt)
			if a := focusedNow(tt); a.Name != "Line number 8" {
				t.Errorf("a line down, the focus is on %q", a.Name)
			}
			s.loads["lyrics:"+testTracks[1].ID] = &loaded[lyrics.Lyrics]{done: true, value: longSong()}
			s.p.Next()
			s.settle(t, func(st player.State) bool { return st.Index == 1 })
			drain(s)
			settle(tt)
			if view.keys.away.Peek() || view.keys.at.Peek() != -1 || view.reading.Peek() || readingLyrics(view) {
				t.Errorf("the next song's lyrics have the keys on line %d, away %v, read %v", view.keys.at.Peek(), view.keys.away.Peek(), view.reading.Peek())
			}
			// Whose help screen readers had with the first song's.
			if a := focusedNow(tt); !ui.Untrack(view.list.Focused) || a.Name != locales.EpisodeLyrics() || a.Description != "" {
				t.Errorf("with the next song's lyrics, the focus is on %+v", a)
			}
		})
	}
}

// TestLyricsKeysWindowMadeAgain keeps the focus and the line as the whole
// window is made again, as for a theme, or a cover whose colour the accent
// follows, and the full-screen views with it, whose own box takes the focus.
func TestLyricsKeysWindowMadeAgain(t *testing.T) {
	looks := []struct {
		name string
		set  func(st *settings.Settings)
	}{
		{"a theme", func(st *settings.Settings) { st.FollowSystem, st.Theme = false, "material-dark" }},
		{"the accent of a cover", func(*settings.Settings) {}},
		{"a text size", func(st *settings.Settings) { st.FontScale = 1.25 }},
		{"a layout", func(st *settings.Settings) { st.Layout = settings.LayoutCrate }},
		{"another theme and size", func(st *settings.Settings) { st.Theme, st.FontScale = "daylight", 1 }},
	}
	for _, v := range lyricsViews {
		t.Run(v.name, func(t *testing.T) {
			s, tt := keysOn(t, longSong(), v.open)
			view := v.view(s)
			tabToLyrics(t, tt, view)
			for range 3 {
				pressIn(s, tt, 0, ui.KeyDown)
			}
			for i, look := range looks {
				was, made := view.list, s.layout.Peek()
				s.setPref(look.set)
				s.artColor = []string{"#cc3344", "#3355cc"}[i%2]
				s.update(s.restyle)
				drain(s)
				settle(tt)
				if s.layout.Peek() == made || view.list == was {
					t.Fatalf("%s doesn't make the window again", look.name)
				}
				if a := focusedNow(tt); a.Name != "Line number 7" || a.Offscreen || !view.keysAway() || ui.Untrack(view.keys.on.Get) != 7 {
					t.Errorf("made again for %s, the focus is on %+v, away %v, shown on %d", look.name, a, view.keysAway(), ui.Untrack(view.keys.on.Get))
				}
			}
		})
	}
}

// TestLyricsKeysClosed has lyrics closed while the keys were away in them follow
// the song once they open again.
func TestLyricsKeysClosed(t *testing.T) {
	s, tt := keysOn(t, longSong(), lyricsViews[0].open)
	view := &s.lyricsView.panel
	tabToLyrics(t, tt, view)
	tt.Key(0, ui.KeyEnd)
	settle(tt)
	if !view.keys.away.Peek() {
		t.Fatal("End doesn't hold the lyrics")
	}
	s.panel.Set("")
	drain(s)
	settle(tt)
	s.open("/lyrics")
	drain(s)
	settle(tt)
	if view.keys.away.Peek() || view.reading.Peek() || readingLyrics(view) {
		t.Error("the lyrics opened again don't follow the song")
	}
	if a, ok := tt.AccessNamed("Line number 4"); !ok || a.Offscreen {
		t.Errorf("the lyrics opened again don't show the line sung: %+v", a)
	}
}

// TestLyricsKeysAfterAClick leaves the arrows to the volume once a click gave
// the lyrics the focus, which shows none.
func TestLyricsKeysAfterAClick(t *testing.T) {
	s, tt := keysOn(t, longSong(), lyricsViews[0].open)
	if err := tt.Click("Line number 5"); err != nil {
		t.Fatal(err)
	}
	s.settle(t, func(st player.State) bool { return st.Position == 10*time.Second })
	was := s.p.State().Volume
	tt.Key(0, ui.KeyDown)
	s.settle(t, func(st player.State) bool { return st.Volume < was })
	settle(tt)
	if s.lyricsView.panel.keysAway() {
		t.Error("after a click, Down turns the volume, and moves in the lyrics too")
	}
}

// TestLyricsKeysTranslated reads a line's translation after its words.
func TestLyricsKeysTranslated(t *testing.T) {
	ly := longSong()
	ly.Language = "ja"
	tr := lyrics.Translation{From: "ja", To: "en"}
	for i := range ly.Lines {
		tr.Lines = append(tr.Lines, lyrics.TranslatedLine{Text: fmt.Sprintf("Meaning %d", i)})
	}
	for _, v := range lyricsViews {
		t.Run(v.name, func(t *testing.T) {
			s, tt := keysOn(t, ly, func(s *shell) {
				s.loads["lyrics-translation:"+testTracks[0].ID+":en"] = &loaded[translated]{done: true, value: translated{tr, true}}
				s.setPref(func(st *settings.Settings) { st.LyricsTranslate = []string{"ja"} })
				v.open(s)
			})
			tabToLyrics(t, tt, v.view(s))
			tt.Key(0, ui.KeyDown)
			settle(tt)
			if a := focusedNow(tt); a.Name != "Line number 5 Meaning 5" {
				t.Errorf("a translated line reads %q", a.Name)
			}
		})
	}
}

// TestLyricsKeysOnTV has a remote's Up and Down go through the lyrics and leave
// them past their ends, and Left and Right leave them anywhere.
func TestLyricsKeysOnTV(t *testing.T) {
	tabs, _ := asTV(t)
	s, tt := keysOn(t, longSong(), lyricsViews[2].open)
	view := &s.lyricsView.stage
	tabToLyrics(t, tt, view)
	press := func(key ui.Key) int {
		t.Helper()
		*tabs = nil
		tt.Key(0, key)
		drain(s)
		settle(tt)
		return len(*tabs)
	}
	if n := press(ui.KeyDown); n != 0 || view.keys.at.Peek() != 5 {
		t.Errorf("Down presses Tab %d times, and goes to line %d", n, view.keys.at.Peek())
	}
	if n := press(ui.KeyRight); n != 1 {
		t.Errorf("Right presses Tab %d times", n)
	}
	press(ui.KeyHome)
	if n := press(ui.KeyUp); n != 1 || view.keys.at.Peek() != 0 {
		t.Errorf("Up on the first line presses Tab %d times, on line %d", n, view.keys.at.Peek())
	}
	press(ui.KeyEnd)
	if n := press(ui.KeyDown); n != 1 || view.keys.at.Peek() != 40 {
		t.Errorf("Down past the last line presses Tab %d times, on line %d", n, view.keys.at.Peek())
	}
}

// TestLyricsKeysWait has the next song's lyrics, which take a while to come,
// take the focus back, unless the user went elsewhere meanwhile.
func TestLyricsKeysWait(t *testing.T) {
	for _, v := range lyricsViews {
		t.Run(v.name, func(t *testing.T) {
			s, tt := keysOn(t, longSong(), v.open)
			view := v.view(s)
			tabToLyrics(t, tt, view)
			pressIn(s, tt, 0, ui.KeyEnd)
			next := &loaded[lyrics.Lyrics]{}
			nextLyrics(t, s, tt, next)
			if view.list.Valid() {
				t.Fatal("the lyrics show before they came")
			}
			next.done, next.value = true, longSong()
			redraw(s)
			settle(tt)
			if !ui.Untrack(view.list.Focused) || view.keys.away.Peek() || ui.Untrack(view.keys.on.Get) != 0 {
				t.Errorf("the lyrics that came have the focus on %d, away %v: it is at %+v", ui.Untrack(view.keys.on.Get), view.keys.away.Peek(), focusedNow(tt))
			}
		})
	}
	for _, v := range lyricsViews[:2] {
		t.Run(v.name+", the user in the search box", func(t *testing.T) {
			s, tt := keysOn(t, longSong(), v.open)
			view := v.view(s)
			tabToLyrics(t, tt, view)
			next := &loaded[lyrics.Lyrics]{}
			nextLyrics(t, s, tt, next)
			pressIn(s, tt, ui.Cmd, ui.KeyF)
			tt.Type("ab")
			next.done, next.value = true, longSong()
			redraw(s)
			settle(tt)
			tt.Type("c")
			drain(s)
			// Its first row, which it searches for.
			if a := focusedNow(tt); a.Name != "abc" {
				t.Errorf("the lyrics that came took the focus from the search box to %+v", a)
			}
		})
		t.Run(v.name+", the same song's", func(t *testing.T) {
			s, tt := keysOn(t, longSong(), v.open)
			view := v.view(s)
			again := func(ly lyrics.Lyrics, meanwhile func()) {
				l := &loaded[lyrics.Lyrics]{}
				s.loads["lyrics:"+testTracks[0].ID] = l
				redraw(s)
				settle(tt)
				if view.list.Valid() {
					t.Fatal("the lyrics show before they came")
				}
				meanwhile()
				l.done, l.value = true, ly
				redraw(s)
				settle(tt)
			}
			tabToLyrics(t, tt, view)
			pressIn(s, tt, 0, ui.KeyEnd)
			// Another source's are shorter.
			short := longSong()
			short.Lines = short.Lines[:20]
			again(short, func() {})
			pressIn(s, tt, 0, ui.KeyUp)
			if a := focusedNow(tt); a.Name != "Line number 19" || a.Offscreen {
				t.Errorf("a line up from the end, the focus is on %+v", a)
			}
			again(longSong(), func() { pressIn(s, tt, ui.Cmd, ui.KeyF) })
			if view.keysAway() || view.reading.Peek() || readingLyrics(view) {
				t.Error("the lyrics don't follow the song, with the user in the search box")
			}
		})
	}
}

// TestLyricsKeysLeaveTheSearchBox keeps the focus in the search box as the
// lyrics are made again, after a click in them, or their keys.
func TestLyricsKeysLeaveTheSearchBox(t *testing.T) {
	for _, v := range lyricsViews[:2] {
		for _, click := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, after a click %v", v.name, click), func(t *testing.T) {
				s, tt := keysOn(t, longSong(), v.open)
				view := v.view(s)
				roomForLyrics(s, tt, view)
				if click {
					if err := tt.Click("Line number 4"); err != nil {
						t.Fatal(err)
					}
					drain(s)
					settle(tt)
				} else {
					tabToLyrics(t, tt, view)
				}
				spaceLyrics(s, tt, 1.5)
				pressIn(s, tt, ui.Cmd, ui.KeyF)
				box := focusedNow(tt)
				if ui.Untrack(view.list.Focused) || box.Name == "" {
					t.Fatalf("Ctrl+F goes to %+v", box)
				}
				spaceLyrics(s, tt, 1.2)
				if a := focusedNow(tt); a.Name != box.Name {
					t.Errorf("the lyrics made again took the focus from %q to %q", box.Name, a.Name)
				}
				nextLyrics(t, s, tt, &loaded[lyrics.Lyrics]{done: true, value: longSong()})
				if a := focusedNow(tt); a.Name != box.Name {
					t.Errorf("the next song's lyrics took the focus from %q to %q", box.Name, a.Name)
				}
			})
		}
	}
}

// TestLyricsKeysTwoPages goes through the lyrics of a Now playing page while
// the router keeps another, on either side of it.
func TestLyricsKeysTwoPages(t *testing.T) {
	for _, back := range []bool{false, true} {
		t.Run(fmt.Sprintf("back %v", back), func(t *testing.T) {
			s, tt := keysOn(t, longSong(), lyricsViews[1].open)
			view := &s.lyricsView.page
			first := view.list
			goes := func(fn func()) {
				fn()
				drain(s)
				tt.Frame()
				tt.Advance(time.Second)
				settle(tt)
			}
			goes(func() { s.navigate("/library") })
			goes(func() { s.navigate("/now-playing") })
			if view.list == first || !first.Valid() {
				t.Fatal("the history doesn't keep two pages")
			}
			if back {
				goes(func() { s.router.Back() })
				goes(func() { s.router.Back() })
			}
			tab := func() {
				for range 80 {
					if tt.Key(0, ui.KeyTab); focusedNow(tt).Name == locales.EpisodeLyrics() {
						break
					}
				}
				settle(tt)
			}
			tab()
			on := func(when string, line int) {
				t.Helper()
				if a := focusedNow(tt); a.Name != fmt.Sprintf("Line number %d", line) || a.Offscreen || ui.Untrack(view.keys.on.Get) != line {
					t.Errorf("%s: the focus shows on line %d, not %d, and screen readers have it on %+v", when, ui.Untrack(view.keys.on.Get), line, a)
				}
				if !view.keysAway() || !view.reading.Peek() {
					t.Errorf("%s: the lyrics hold the line: %v, read: %v", when, view.keysAway(), view.reading.Peek())
				}
			}
			pressIn(s, tt, 0, ui.KeyDown)
			pressIn(s, tt, 0, ui.KeyDown)
			on("two lines down", 6)
			for _, spacing := range []float64{1.5, 1.2, 1.4} {
				spaceLyrics(s, tt, spacing)
				on("made again", 6)
			}
			pressIn(s, tt, 0, ui.KeyDown)
			on("a line down", 7)
			// As the page goes out of sight, those of the other follow the song.
			if back {
				goes(func() { s.navigate("/library") })
				goes(func() { s.navigate("/now-playing") })
			} else {
				goes(func() { s.router.Back() })
				goes(func() { s.router.Back() })
			}
			if view.keysAway() || view.reading.Peek() || readingLyrics(view) {
				t.Error("the other page doesn't follow the song")
			}
			tab()
			if a := focusedNow(tt); a.Name != locales.EpisodeLyrics() || view.keysAway() || ui.Untrack(view.keys.on.Get) != 4 {
				t.Errorf("in the other page, the focus shows on line %d, away %v, not on the one sung: %+v", ui.Untrack(view.keys.on.Get), view.keysAway(), a)
			}
		})
	}
}

// TestLyricsKeysOutOfSight gives the focus to no lyrics that come to a page the
// router keeps while another shows.
func TestLyricsKeysOutOfSight(t *testing.T) {
	s, tt := keysOn(t, longSong(), lyricsViews[1].open)
	view := &s.lyricsView.page
	tabToLyrics(t, tt, view)
	pressIn(s, tt, 0, ui.KeyDown)
	next := &loaded[lyrics.Lyrics]{}
	nextLyrics(t, s, tt, next)
	s.navigate("/library")
	drain(s)
	tt.Frame()
	tt.Advance(time.Second)
	settle(tt)
	next.done, next.value = true, longSong()
	redraw(s)
	settle(tt)
	if ui.Untrack(view.list.FocusWithin) {
		t.Error("lyrics out of sight have the focus")
	}
	s.router.Back()
	drain(s)
	tt.Frame()
	tt.Advance(time.Second)
	settle(tt)
	if !view.list.Valid() || view.keysAway() || view.reading.Peek() {
		t.Errorf("the lyrics back in sight don't follow the song: made %v, away %v, read %v", view.list.Valid(), view.keysAway(), view.reading.Peek())
	}
}

// TestLyricsKeysCredit has Tab reach the links of the lyrics' credit, which
// stay in sight, and leave the lyrics past them.
func TestLyricsKeysCredit(t *testing.T) {
	ly := longSong()
	ly.SourceURL, ly.By, ly.ByURL = "https://unison.test/song", "Ann", "https://unison.test/ann"
	for _, v := range lyricsViews {
		t.Run(v.name, func(t *testing.T) {
			s, tt := keysOn(t, ly, v.open)
			view := v.view(s)
			tabToLyrics(t, tt, view)
			pressIn(s, tt, 0, ui.KeyEnd)
			for _, name := range []string{"Unison", "Ann"} {
				pressIn(s, tt, 0, ui.KeyTab)
				if a := focusedNow(tt); a.Name != name || a.Offscreen {
					t.Errorf("Tab goes to %+v, not to %s in sight", a, name)
				}
			}
			pressIn(s, tt, 0, ui.KeyTab)
			tt.Advance(time.Second)
			if view.keysAway() || !lyricInSight(tt, view, 4) {
				t.Errorf("past the links, the lyrics don't go back to the line sung: %+v", focusedNow(tt))
			}
		})
	}
}

// TestLyricsKeysScrolled shows the line the keys are on, wherever the wheel
// took the lyrics, as Tab reaches them, and as Backspace goes back to it.
func TestLyricsKeysScrolled(t *testing.T) {
	for _, v := range lyricsViews {
		t.Run(v.name, func(t *testing.T) {
			s, tt := keysOn(t, longSong(), v.open)
			view := v.view(s)
			roomForLyrics(s, tt, view)
			wheel := func() {
				t.Helper()
				b := view.list.Bounds()
				tt.Scroll(pt(b.X+b.W/2, b.Y+b.H/2), 0, 900)
				settle(tt)
				if lyricInSight(tt, view, 4) {
					t.Fatal("the wheel doesn't scroll the lyrics")
				}
			}
			wheel()
			tabToLyrics(t, tt, view)
			settle(tt)
			if !lyricInSight(tt, view, 4) || readingLyrics(view) {
				t.Error("Tab goes to a line out of sight")
			}
			wheel()
			pressIn(s, tt, 0, ui.KeyBackspace)
			tt.Advance(time.Second)
			if a := focusedNow(tt); !lyricInSight(tt, view, 4) || a.Name != "Line number 4" || readingLyrics(view) {
				t.Errorf("Backspace goes to %+v", a)
			}
		})
	}
}

// TestLyricsKeysFound goes on from the line that Find in the lyrics holds, and
// leaves the lyrics there.
func TestLyricsKeysFound(t *testing.T) {
	for _, synced := range []bool{true, false} {
		t.Run(fmt.Sprintf("synced %v", synced), func(t *testing.T) {
			ly := longSong()
			ly.Synced = synced
			s, tt := keysOn(t, ly, lyricsViews[0].open)
			view := &s.lyricsView.panel
			s.findInLyrics()
			drain(s)
			settle(tt)
			tt.Type("number 30")
			drain(s)
			settle(tt)
			tabToLyrics(t, tt, view)
			if on := ui.Untrack(view.keys.on.Get); on != 30 || !lyricInSight(tt, view, 30) {
				t.Errorf("Tab goes to line %d, not to the one found", on)
			}
			pressIn(s, tt, 0, ui.KeyDown)
			if a := focusedNow(tt); a.Name != "Line number 31" {
				t.Errorf("a line down, the focus is on %+v", a)
			}
			if synced {
				// Enter leaves the keys on the line it plays from.
				pressIn(s, tt, 0, ui.KeyEnter)
				s.settle(t, func(st player.State) bool { return st.Position == 62*time.Second })
				sungAtTime(t, s, tt, 9*time.Second)
				if on := ui.Untrack(view.keys.on.Get); on != 31 {
					t.Errorf("Enter takes the keys to line %d, from the line they play from", on)
				}
				pressIn(s, tt, 0, ui.KeyBackspace)
				if a := focusedNow(tt); a.Name != "Line number 4" || a.Offscreen {
					t.Errorf("Backspace goes to %+v, not to the line sung", a)
				}
			}
			pressIn(s, tt, 0, ui.KeyHome)
			pressIn(s, tt, 0, ui.KeyTab)
			tt.Advance(time.Second)
			if view.keysAway() || !lyricInSight(tt, view, 30) {
				first, end := view.list.Visible()
				t.Errorf("Tab leaves the lyrics at lines %d to %d, not at the line found", first, end)
			}
		})
	}
}

// TestLyricsKeysNoCredit ends at the last line of lyrics of no source, written
// in Edit lyrics.
func TestLyricsKeysNoCredit(t *testing.T) {
	ly := longSong()
	ly.Source = ""
	s, tt := keysOn(t, ly, lyricsViews[0].open)
	tabToLyrics(t, tt, &s.lyricsView.panel)
	for _, key := range []ui.Key{ui.KeyEnd, ui.KeyDown} {
		pressIn(s, tt, 0, key)
		if a := focusedNow(tt); a.Name != "Line number 39" || a.Offscreen {
			t.Errorf("%v goes to %+v", key, a)
		}
	}
}

// TestLyricsKeysPlainAndBack keeps the line the keys are on as the lyrics turn
// to plain ones and back, held until Backspace.
func TestLyricsKeysPlainAndBack(t *testing.T) {
	s, tt := keysOn(t, longSong(), lyricsViews[0].open)
	view := &s.lyricsView.panel
	for i, plain := range []bool{false, true, false} {
		s.setPref(func(st *settings.Settings) { st.LyricsPlain = plain })
		drain(s)
		settle(tt)
		if i == 0 {
			tabToLyrics(t, tt, view)
			pressIn(s, tt, 0, ui.KeyEnd)
		} else if !view.keysAway() || !view.reading.Peek() {
			t.Errorf("plain %v, the lyrics made again hold the line: %v, read: %v", plain, view.keysAway(), view.reading.Peek())
		}
		pressIn(s, tt, 0, ui.KeyUp)
		if a := focusedNow(tt); a.Name != fmt.Sprintf("Line number %d", 39-i) || a.Offscreen {
			t.Errorf("plain %v, a line up is %+v", plain, a)
		}
		if i == 1 {
			// Reached in plain lyrics, from outside.
			pressIn(s, tt, 0, ui.KeyTab)
			pressIn(s, tt, ui.Shift, ui.KeyTab)
			pressIn(s, tt, 0, ui.KeyUp)
			pressIn(s, tt, 0, ui.KeyDown)
		}
	}
	pressIn(s, tt, 0, ui.KeyBackspace)
	tt.Advance(time.Second)
	if readingLyrics(view) || view.reading.Peek() || !lyricInSight(tt, view, 4) {
		t.Error("back in the synced lyrics, Backspace doesn't follow the song")
	}
}

// TestLyricsKeysThenAClick plays the line pressed while the keys are at
// another: the lyrics don't go back to the line sung under the pointer.
func TestLyricsKeysThenAClick(t *testing.T) {
	for _, v := range lyricsViews {
		t.Run(v.name, func(t *testing.T) {
			s, tt := keysOn(t, longSong(), v.open)
			view := v.view(s)
			tabToLyrics(t, tt, view)
			pressIn(s, tt, 0, ui.KeyEnd)
			r, ok := tt.Find("Line number 38")
			if !ok {
				t.Fatal("the end shows no line 38")
			}
			at := pt(r.X+r.W/2, r.Y+r.H/2)
			tt.Press(at, 0)
			settle(tt)
			if now, ok := tt.Find("Line number 38"); !ok || now != r {
				t.Errorf("a press moves the line under it from %v to %v", r, now)
			}
			tt.Release(at)
			s.settle(t, func(st player.State) bool { return st.Position == 76*time.Second })
			if view.keysAway() {
				t.Error("the keys hold the lyrics after a click")
			}
		})
	}
}

// TestLyricsKeysOnAPhone tells a phone's screen readers the line sung as the
// one selected: MyGo tells them no current item.
func TestLyricsKeysOnAPhone(t *testing.T) {
	asPhone(t)
	s, tt := keysOn(t, longSong(), func(s *shell) { s.open("/now-playing") })
	selected := func() (names []string) {
		for _, a := range tt.AccessAll() {
			if a.Selected && a.Role == ui.RoleListItem {
				names = append(names, a.Name)
			}
		}
		return names
	}
	for _, line := range []int{4, 5} {
		sungAtTime(t, s, tt, time.Duration(2*line)*time.Second+500*time.Millisecond)
		if got := selected(); len(got) != 1 || got[0] != fmt.Sprintf("Line number %d", line) {
			t.Errorf("the lines selected are %q, with line %d sung", got, line)
		}
	}
}
