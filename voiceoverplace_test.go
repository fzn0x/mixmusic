package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// steadily has the test show an iPhone's app until it ends, or an Android
// phone's, whose screen reader isn't told of every element again.
func steadily(t *testing.T, iPhone bool) {
	t.Helper()
	wasPhone, wasSteady := onPhone, steadyReader
	t.Cleanup(func() { onPhone, steadyReader = wasPhone, wasSteady })
	onPhone, steadyReader = true, iPhone
}

// layoutChange tells what of now, what a screen reader reads, has MyGo tell an
// iPhone of a new layout after old (UpdateAccessibility, in MyGo's
// internal/mobile/surface.go), "" for nothing.
func layoutChange(old, now []ui.AccessInfo) string {
	if len(old) != len(now) {
		return fmt.Sprintf("%d elements became %d", len(old), len(now))
	}
	for i, b := range now {
		a := old[i]
		switch {
		case a.ID != b.ID:
			return fmt.Sprintf("%q took the place of %q", b.Name, a.Name)
		case a.Name != b.Name || a.Value != b.Value:
			return fmt.Sprintf("%q, %q became %q, %q", a.Name, a.Value, b.Name, b.Value)
		case a.Now != b.Now || a.Min != b.Min || a.Max != b.Max:
			return fmt.Sprintf("%q went from %v to %v", b.Name, a.Now, b.Now)
		case a.UnclippedBounds != b.UnclippedBounds:
			return fmt.Sprintf("%q moved", b.Name)
		case a.Checked != b.Checked || a.Selected != b.Selected || a.Expanded != b.Expanded || a.Disabled != b.Disabled || a.Focused != b.Focused || a.Busy != b.Busy:
			return fmt.Sprintf("the state of %q changed", b.Name)
		}
	}
	return ""
}

// layoutChanges are the changes of what tt reads in n steps, each of which step
// makes.
func layoutChanges(tt *ui.Tester, n int, step func(i int)) (out []string) {
	was := tt.AccessAll()
	for i := range n {
		step(i)
		now := tt.AccessAll()
		if c := layoutChange(was, now); c != "" {
			out = append(out, c)
		}
		was = now
	}
	return out
}

// playsOn are the changes of what tt reads in ten seconds of the song s plays,
// a tenth of a second at a time.
func playsOn(s *shell, tt *ui.Tester) []string {
	// A bar just made takes the song's time as it next goes on.
	from := s.pos.Peek() + 100*time.Millisecond
	s.pos.Set(from)
	tt.Advance(100 * time.Millisecond)
	return layoutChanges(tt, 100, func(i int) {
		s.pos.Set(from + time.Duration(i+1)*100*time.Millisecond)
		tt.Advance(100 * time.Millisecond)
	})
}

// TestIPhoneReaderKeepsItsPlace plays ten seconds of a song on each page of an
// iPhone, an iPad and the now playing sheet: VoiceOver, which gets every
// element again with each change, is told once at most (#1668).
func TestIPhoneReaderKeepsItsPlace(t *testing.T) {
	steadily(t, true)
	once := func(where string, s *shell, tt *ui.Tester) {
		t.Helper()
		settle(tt)
		if got := playsOn(s, tt); len(got) > 1 {
			t.Errorf("%s: ten seconds of a song changed what VoiceOver reads %d times: %q", where, len(got), got[:min(len(got), 4)])
		}
	}
	for _, w := range []int{390, 820, 1180} {
		s := accessShell(t)
		tt := testerOf(t, s, w, 900)
		for _, p := range accessPaths() {
			show(s, tt, p)
			once(fmt.Sprintf("%d wide, %s", w, p), s, tt)
		}
	}
	s, tt := sheetShell(t)
	for _, page := range []int{0, sheetLyrics, sheetQueue} {
		s.phone.pages.Set(page)
		redraw(s)
		once(fmt.Sprintf("the now playing sheet's page %d", page), s, tt)
	}

	// The measure sees the bar move where nothing holds its words back.
	steadyReader = false
	s, tt = sheetShell(t)
	if got := playsOn(s, tt); len(got) < 90 {
		t.Errorf("an Android phone's bar changed %d times in ten seconds, want each tenth of one", len(got))
	}
}

// TestIPhoneSeekBarTellsAtOnce has the seek bar tell VoiceOver its place as
// the user steps it or seeks, as the song pauses and as another plays, and not
// ten seconds later.
func TestIPhoneSeekBarTellsAtOnce(t *testing.T) {
	steadily(t, true)
	s := accessShell(t)
	tt := partTester(t, s, func() { s.seekProgress() }, 390, 60)
	says := func(after, want string) {
		t.Helper()
		drain(s)
		tt.Frame()
		a, ok := tt.AccessByRole(ui.RoleSlider, locales.PlayerSeek())
		if !ok || a.Value != want {
			t.Errorf("after %s, the seek bar says %q, not %q", after, a.Value, want)
		}
	}
	at := func(d time.Duration) string { return seekWords(d.Seconds(), 211*time.Second) }
	plays := func(d time.Duration) {
		for range d / time.Second {
			s.pos.Set(s.pos.Peek() + time.Second)
			tt.Frame()
		}
	}
	s.pos.Set(20 * time.Second)
	says("a seek", at(20*time.Second))
	plays(9 * time.Second)
	says("9 seconds", at(20*time.Second))
	plays(time.Second)
	says("10 seconds", at(30*time.Second))
	plays(3 * time.Second)
	says("3 more", at(30*time.Second))
	s.pos.Set(32 * time.Second)
	says("a seek back", at(32*time.Second))
	plays(7 * time.Second)
	says("7 more", at(32*time.Second))
	plays(time.Second)
	says("the next ten", at(40*time.Second))
	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	paused := s.pos.Peek()
	says("a pause", at(paused))

	// VoiceOver's swipe up steps the bar as the arrow does.
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyRight)
	stepped := s.seekSig().Peek()
	if stepped == paused.Seconds() {
		t.Fatal("the arrow didn't step the bar")
	}
	if a, _ := tt.AccessByRole(ui.RoleSlider, locales.PlayerSeek()); a.Value != seekWords(stepped, 211*time.Second) {
		t.Errorf("stepped to %v s, the seek bar says %q", stepped, a.Value)
	}

	s.p.PlayAt(1)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Index == 1 })
	says("the next song", at(s.pos.Peek()))
}

// TestIPhoneLyricsJumpForAReader sings on to the next line of the lyrics on an
// iPhone: they glide to it, and jump, which is one change, while a screen
// reader runs.
func TestIPhoneLyricsJumpForAReader(t *testing.T) {
	steadily(t, true)
	s := accessShell(t)
	song := make([]lyrics.Line, 60)
	for i := range song {
		song[i] = lyrics.Line{TimeMs: i * 3000, Text: fmt.Sprintf("Line %d of the song", i)}
	}
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "Unison", Language: "en", Lines: song}}
	tt := testerOf(t, s, 390, 844)
	show(s, tt, "/")
	tapBarSong(t, s, tt)
	s.phone.pages.Set(sheetLyrics)
	redraw(s)
	sing := func(at time.Duration) {
		s.p.Seek(at)
		s.settle(t, func(st player.State) bool { return st.Position >= at })
		drain(s)
	}
	for _, c := range []struct {
		reads bool
		at    time.Duration
		ok    func(changes int) bool
	}{{false, 30 * time.Second, func(n int) bool { return n > 5 }}, {true, 60 * time.Second, func(n int) bool { return n == 1 }}} {
		s.readerOn().Set(c.reads)
		sing(c.at)
		tt.Advance(2 * time.Second)
		got := layoutChanges(tt, 60, func(i int) {
			if i == 0 {
				sing(c.at + 3200*time.Millisecond)
			}
			tt.Advance(16 * time.Millisecond)
		})
		if !c.ok(len(got)) {
			t.Errorf("a screen reader runs %v: the next line changed what it reads %d times: %q", c.reads, len(got), got[:min(len(got), 4)])
		}
	}
}
