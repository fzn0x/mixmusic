package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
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
		case a.Name != b.Name || a.Value != b.Value || a.Description != b.Description:
			return fmt.Sprintf("%q, %q, %q became %q, %q, %q", a.Name, a.Value, a.Description, b.Name, b.Value, b.Description)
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
// told four times a second as the player's own engine does (followPlayer).
func playsOn(s *shell, tt *ui.Tester) []string {
	from := s.pos.Peek()
	return layoutChanges(tt, 40, func(i int) {
		s.st.Position = from + time.Duration(i+1)*250*time.Millisecond
		s.pos.Set(s.st.Position)
		tt.Advance(250 * time.Millisecond)
	})
}

// songAt has the engine tell that the song s plays is at pos, and shows it.
func songAt(t *testing.T, s *shell, tt *ui.Tester, pos time.Duration) {
	t.Helper()
	s.p.Time(pos, 180*time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == pos })
	drain(s)
	tt.Advance(250 * time.Millisecond)
}

// TestIPhoneReaderKeepsItsPlace plays ten seconds of a song on each page of an
// iPhone, an iPad and the now playing sheet: VoiceOver, which gets every
// element again with each change, is told once at most (#1668).
func TestIPhoneReaderKeepsItsPlace(t *testing.T) {
	steadily(t, true)
	// What the page still loads as the song plays changes it too, but once: what
	// the song changes, it changes each time.
	once := func(where string, s *shell, tt *ui.Tester) {
		t.Helper()
		var got []string
		for range 4 {
			drain(s)
			settle(tt)
			if got = playsOn(s, tt); len(got) <= 1 {
				return
			}
		}
		t.Errorf("%s: ten seconds of a song changed what VoiceOver reads %d times: %q", where, len(got), got[:min(len(got), 4)])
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
	if got := playsOn(s, tt); len(got) < 35 {
		t.Errorf("an Android phone's bar changed %d times in ten seconds, want four a second", len(got))
	}
}

// TestIPhoneSeekBarTellsAtOnce has the seek bar tell VoiceOver its place as
// the user steps it or seeks, as the song pauses and as another plays, each
// time a few seconds past the last ten it told, and not ten seconds later. A
// device's reports that put the time back by part of a second are no seeks.
func TestIPhoneSeekBarTellsAtOnce(t *testing.T) {
	steadily(t, true)
	s := accessShell(t)
	tt := partTester(t, s, func() { s.seekProgress() }, 390, 60)
	at := func(d time.Duration) string { return seekWords(d.Seconds(), 180*time.Second) }
	says := func(after string, want time.Duration) {
		t.Helper()
		a, ok := tt.AccessByRole(ui.RoleSlider, locales.PlayerSeek())
		if !ok || a.Value != at(want) {
			t.Errorf("after %s, the seek bar says %q, not %q", after, a.Value, at(want))
		}
	}
	// The song is told at each of these times, in seconds.
	tells := func(times ...float64) {
		t.Helper()
		for _, v := range times {
			songAt(t, s, tt, time.Duration(v*float64(time.Second)))
		}
	}
	tells(20)
	says("a seek", 20*time.Second)
	tells(21, 22, 23, 24, 25, 26, 27, 28, 29)
	says("9 seconds", 20*time.Second)
	tells(30.1)
	says("10 seconds", 30100*time.Millisecond)
	if got := layoutChanges(tt, 8, func(i int) { tells([]float64{29.9, 30.9, 31.9, 31.7, 32.7, 33.7, 33.5, 34.5}[i]) }); len(got) != 0 {
		t.Errorf("a device's reports, each a little back, tell the place again: %q", got)
	}
	tells(32)
	says("a seek back", 32*time.Second)

	tells(33, 34, 35)
	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	drain(s)
	tt.Frame()
	says("a pause", 35*time.Second)
	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return st.Playing })
	tells(36, 37)

	// A swipe of VoiceOver up steps the bar as the arrow does, by less than a
	// jump in a song of three minutes.
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyRight)
	stepped := s.seekSig().Peek()
	if stepped <= 37 || stepped-37 > steadyJump {
		t.Fatalf("the arrow stepped the bar from 37 s to %v", stepped)
	}
	says("a step", time.Duration(stepped*float64(time.Second)))
}

// TestIPhoneSeekBarTellsTheNextSong plays another song from where this one is:
// the seek bar tells its place.
func TestIPhoneSeekBarTellsTheNextSong(t *testing.T) {
	steadily(t, true)
	s := accessShell(t)
	at := ui.NewSignal(3.0)
	tt := partTester(t, s, func() {
		s.tellsPlace(ui.Slider(at, 0, 180).Label("Seek"), at, func() float64 { return 180 }, func(at float64) string { return seekWords(at, 180*time.Second) })
	}, 390, 60)
	at.Set(4)
	tt.Frame()
	if a, _ := tt.AccessByRole(ui.RoleSlider, "Seek"); a.Value != seekWords(3, 180*time.Second) {
		t.Fatalf("a second on, the bar says %q", a.Value)
	}
	s.curUID.Set("another")
	tt.Frame()
	if a, _ := tt.AccessByRole(ui.RoleSlider, "Seek"); a.Value != seekWords(4, 180*time.Second) {
		t.Errorf("as another song plays, the bar says %q", a.Value)
	}
}

// TestIPhoneSleepTimerTellsMinutes runs a sleep timer on the now playing sheet,
// and has its menu open: VoiceOver hears its whole minutes, and not each second
// of what it shows.
func TestIPhoneSleepTimerTellsMinutes(t *testing.T) {
	steadily(t, true)
	s, tt := sheetShell(t)
	s.p.StartSleep(player.SleepTimer{Mode: player.SleepTracks, N: 1})
	s.settle(t, func(st player.State) bool { return st.Sleep != nil })
	songAt(t, s, tt, 61*time.Second)
	name := locales.SleepTimerLeft("2:00")
	if !tt.HasText("1:59") {
		t.Fatalf("the timer shows no time left: %q", tt.Texts())
	}
	if _, ok := tt.AccessNamed(name); !ok {
		t.Fatalf("the sleep button isn't named %q", name)
	}
	if got := layoutChanges(tt, 10, func(i int) { songAt(t, s, tt, time.Duration(62+i)*time.Second) }); len(got) > 1 {
		t.Errorf("ten seconds of a sleep timer changed what VoiceOver reads %d times: %q", len(got), got[:min(len(got), 4)])
	}

	m := partTester(t, s, func() {
		open := ui.NewSignal(true)
		s.sleepMenu(ui.Box().Style(style.Width(20), style.Height(20)), open, &sleepMenuState{tracks: ui.NewSignal(2), minutes: ui.NewSignal(""), bad: ui.NewSignal(false)})
	}, 390, 600)
	s.p.StartSleep(player.SleepTimer{Mode: player.SleepMinutes, N: 30})
	s.settle(t, func(st player.State) bool { return st.Sleep != nil && !st.Sleep.Ending() })
	drain(s)
	time.Sleep(1100 * time.Millisecond) // the timer's own clock
	m.Advance(time.Second)
	if want := locales.SleepStopsIn("30:00"); !m.HasText(want) {
		t.Errorf("a second on, the menu doesn't say %q: %q", want, m.Texts())
	}
}

// TestIPhoneStageJumpsForAReader is TestIPhoneLyricsJumpForAReader of the
// full-screen lyrics.
func TestIPhoneStageJumpsForAReader(t *testing.T) {
	steadily(t, true)
	s, tt := stageOn(t, stageSong, 4500*time.Millisecond, false)
	sing := func(at time.Duration) []string {
		tt.Advance(2 * time.Second)
		return layoutChanges(tt, 60, func(i int) {
			if i == 0 {
				s.p.Time(at, 200*time.Second)
				s.settle(t, func(st player.State) bool { return st.Position == at })
			}
			tt.Advance(16 * time.Millisecond)
		})
	}
	if got := sing(9200 * time.Millisecond); len(got) < 5 {
		t.Errorf("without a screen reader, the next line glides in %d changes: %q", len(got), got)
	}
	s.readerOn().Set(true)
	if got := sing(19200 * time.Millisecond); len(got) > 2 {
		t.Errorf("with one, the next line changed what it reads %d times: %q", len(got), got[:min(len(got), 4)])
	}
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

	// The line under the cover goes on with the song: its button says no line.
	songAt(t, s, tt, 20*time.Second)
	settle(tt)
	if !tt.HasText(song[6].Text) {
		t.Fatalf("no line of the lyrics shows under the cover: %q", tt.Texts())
	}
	if got := playsOn(s, tt); len(got) > 1 {
		t.Errorf("ten seconds of the lyrics under the cover changed what VoiceOver reads %d times: %q", len(got), got[:min(len(got), 4)])
	}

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
