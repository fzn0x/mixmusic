package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// barSays is what tt's seek bar tells a screen reader: its words and its
// number, either of which one speaks as it changes with the focus on it.
func barSays(t *testing.T, tt *ui.Tester) string {
	t.Helper()
	a, ok := tt.AccessByRole(ui.RoleSlider, locales.PlayerSeek())
	if !ok {
		t.Fatalf("no seek bar: %q", tt.Texts())
	}
	return fmt.Sprintf("%s (%.2f of %.0f)", a.Value, a.Now, a.Max)
}

// barTells is what tt's seek bar tells in n steps, each of which step makes: one
// for each change.
func barTells(t *testing.T, tt *ui.Tester, n int, step func(i int)) (out []string) {
	t.Helper()
	was := barSays(t, tt)
	for i := range n {
		step(i)
		if now := barSays(t, tt); now != was {
			out, was = append(out, now), now
		}
	}
	return out
}

// TestSeekBarTellsItsPlaceOnFocus plays a song with the keyboard's focus on the
// seek bar of the player bar, the mini player and the full-screen player's line:
// it tells its place as the focus comes, and as the user moves the song, and
// nothing as the song goes on, which a screen reader would speak each second
// (#1822). Without the focus, it follows the song.
func TestSeekBarTellsItsPlaceOnFocus(t *testing.T) {
	for _, bar := range []struct {
		name string
		view func(s *shell)
	}{
		{"the player bar", func(s *shell) { s.seekProgress() }},
		{"the mini player", func(s *shell) { s.miniSeek(400) }},
		{"the full-screen player", func(s *shell) { s.stageSeekLine(s.seekBar(), 4) }},
	} {
		t.Run(bar.name, func(t *testing.T) {
			s := newTestShell(t)
			s.p.PlayTracks(testTracks, 0)
			s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
			tt := partTester(t, s, func() {
				bar.view(s)
				s.button("after", "After it", false)
			}, 640, 80)
			length := 180 * time.Second
			at := func(sec float64) string { return fmt.Sprintf("%s (%.2f of 180)", seekWords(sec, length), sec) }
			play := func(from float64) func(i int) {
				return func(i int) { songAt(t, s, tt, time.Duration((from+float64(i+1)/4)*float64(time.Second))) }
			}
			says := func(after, want string) {
				t.Helper()
				if got := barSays(t, tt); got != want {
					t.Errorf("after %s, the bar says %q, not %q", after, got, want)
				}
			}
			songAt(t, s, tt, 20*time.Second)
			if got := barTells(t, tt, 8, play(20)); len(got) != 8 {
				t.Errorf("without the focus, the bar told %d of 8 places: %q", len(got), got)
			}

			tt.Key(0, ui.KeyTab)
			if !tt.Focused(locales.PlayerSeek()) {
				t.Fatal("Tab doesn't reach the bar")
			}
			says("the focus came", at(22))
			if got := barTells(t, tt, 60, play(22)); len(got) != 0 {
				t.Errorf("15 seconds of the song with the focus on the bar told %q", got)
			}

			// The arrow steps it, by less than a jump in this song.
			got := barTells(t, tt, 1, func(int) {
				tt.Key(0, ui.KeyRight)
				drain(s)
				tt.Frame()
			})
			to := s.seekSig().Peek()
			if to <= 37 || to-37 > steadyJump {
				t.Fatalf("the arrow stepped the bar from 37 s to %v", to)
			}
			if !slices.Equal(got, []string{at(to)}) {
				t.Errorf("the arrow told %q, not %q", got, at(to))
			}
			songAt(t, s, tt, 60*time.Second)
			says("a seek", at(60))
			if got := barTells(t, tt, 12, play(60)); len(got) != 0 {
				t.Errorf("the song going on after a seek told %q", got)
			}
			s.p.Toggle()
			s.settle(t, func(st player.State) bool { return !st.Playing })
			drain(s)
			tt.Frame()
			says("a pause", at(63))
			s.p.Toggle()
			s.settle(t, func(st player.State) bool { return st.Playing })
			songAt(t, s, tt, 70*time.Second)
			barTells(t, tt, 12, play(70))
			says("the song going on", at(70))

			// Another window in front, and this one again, which a screen reader
			// reads then.
			tt.SetWindowActive(false)
			barTells(t, tt, 4, play(73))
			tt.SetWindowActive(true)
			says("the window came to the front", at(74))

			tt.Key(0, ui.KeyTab)
			if got := barTells(t, tt, 8, play(74)); len(got) != 8 {
				t.Errorf("the focus gone on, the bar told %d of 8 places: %q", len(got), got)
			}
		})
	}
}

// TestSeekBarKeepsTheFocus has the next song play with the focus on a seek bar,
// which it keeps as that loads: turned off then, it lost it, and a screen reader
// read the window. It tells the new song's place once, and nothing as that goes
// on. A key pressed as the song loads seeks once it sounds (#1822).
func TestSeekBarKeepsTheFocus(t *testing.T) {
	for _, bar := range []struct {
		name string
		open func(t *testing.T, s *shell) *ui.Tester
	}{
		{"the player bar", func(t *testing.T, s *shell) *ui.Tester {
			tt := testerOf(t, s, 1280, 800)
			show(s, tt, "/library")
			return tt
		}},
		{"the full-screen player", func(t *testing.T, s *shell) *ui.Tester {
			s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "Unison", Language: "en", Lines: stageSong}}
			tt := testerOf(t, s, 1280, 820)
			s.toggleStage()
			drain(s)
			settle(tt)
			return tt
		}},
		{"the mini player", func(t *testing.T, s *shell) *ui.Tester {
			return newTester(t, s, s.miniView, miniWidth, miniHeight)
		}},
		{"the mini player's card", func(t *testing.T, s *shell) *ui.Tester { return newTester(t, s, s.miniView, 280, 436) }},
	} {
		t.Run(bar.name, func(t *testing.T) {
			s := newTestShell(t)
			// Their lyrics, which the card shows, are there: as they land the bar
			// is made again, and a screen reader reads it again.
			for _, id := range []string{testTracks[0].ID, quietTrack.ID, "yt:quiet2"} {
				s.loads["lyrics:"+id] = &loaded[lyrics.Lyrics]{done: true}
			}
			// The two after the first load until the test has them sound.
			s.p.PlayTracks([]media.Track{testTracks[0], quietTrack,
				testTrack("yt:quiet2", "Wait", "M83", "Hurry Up, We're Dreaming", media.SourceYouTube)}, 0)
			s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
			tt := bar.open(t, s)
			songAt(t, s, tt, 175*time.Second)
			if err := tt.Focus(locales.PlayerSeek()); err != nil {
				t.Fatal(err)
			}
			keeps := func(when string) {
				t.Helper()
				if !tt.Focused(locales.PlayerSeek()) {
					t.Fatalf("%s, the focus is on %q", when, focusedName(tt))
				}
			}
			loads := func() {
				t.Helper()
				was, _ := s.p.State().Current()
				s.p.Next()
				s.settle(t, func(st player.State) bool { c, _ := st.Current(); return st.Loading && c.UID != was.UID })
				drain(s)
				tt.Advance(250 * time.Millisecond)
				keeps("as the next song loads")
			}
			goesOn := func(from float64) func(i int) {
				return func(i int) {
					s.p.Time(time.Duration((from+float64(i+1)/4)*float64(time.Second)), 0)
					s.settle(t, func(st player.State) bool { return !st.Loading })
					drain(s)
					tt.Advance(250 * time.Millisecond)
				}
			}
			if got := barTells(t, tt, 1, func(int) { loads() }); len(got) != 1 {
				t.Errorf("the next song told %q, not its place alone", got)
			}
			if got := barTells(t, tt, 40, goesOn(0)); len(got) != 0 {
				t.Errorf("its first ten seconds told %q", got)
			}
			keeps("as it plays")

			loads()
			tt.Key(0, ui.KeyRight)
			drain(s)
			tt.Frame()
			to := s.seekSig().Peek()
			if at := s.p.State().Position; to < 1 || at != 0 {
				t.Fatalf("the arrow, as the song loads, leaves the bar at %.1f s and the song at %v", to, at)
			}
			// What the window fetched lands meanwhile, as the song's lyrics.
			redraw(s)
			tt.Advance(250 * time.Millisecond)
			keeps("as something lands")
			if at := s.seekSig().Peek(); at != to {
				t.Fatalf("as something lands, the bar goes from %.1f s to %.1f", to, at)
			}
			goesOn(0.5)(0)
			until(t, s, tt, "the seek once the song sounds", func() bool {
				return s.p.State().Position.Seconds() > to-0.01 && !s.seeking
			})
			keeps("after the seek")
		})
	}
}

// loadsNext goes to the next song, which loads until the test has it sound.
func loadsNext(t *testing.T, s *shell, tt *ui.Tester) {
	t.Helper()
	was, _ := s.p.State().Current()
	s.p.Next()
	s.settle(t, func(st player.State) bool { c, _ := st.Current(); return st.Loading && c.UID != was.UID })
	drain(s)
	tt.Advance(250 * time.Millisecond)
}

// TestSeekThatWaitsIsLetGo has a seek wait for a song that loads, and the song
// never sound: with the next one, and as it fails, the bar goes back to where the
// song is, and tells it (#1822).
func TestSeekThatWaitsIsLetGo(t *testing.T) {
	for _, c := range []struct {
		name string
		mini bool
		goes func(t *testing.T, s *shell, tt *ui.Tester)
	}{
		{"the next song", false, loadsNext},
		{"the next song, in the mini player", true, loadsNext},
		{"the song fails", false, func(t *testing.T, s *shell, tt *ui.Tester) {
			until(t, s, tt, "the player giving up", func() bool {
				if s.p.State().Error == "" {
					s.p.Error(errors.New("refused"))
				}
				return s.st.Error != ""
			})
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newTestShell(t)
			s.p.PlayTracks([]media.Track{testTracks[0], quietTrack,
				testTrack("yt:quiet2", "Wait", "M83", "Hurry Up, We're Dreaming", media.SourceYouTube)}, 0)
			s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
			var tt *ui.Tester
			if c.mini {
				tt = newTester(t, s, s.miniView, miniWidth, miniHeight)
			} else {
				tt = testerOf(t, s, 1280, 800)
				show(s, tt, "/library")
			}
			songAt(t, s, tt, 175*time.Second)
			if err := tt.Focus(locales.PlayerSeek()); err != nil {
				t.Fatal(err)
			}
			loadsNext(t, s, tt)
			tt.Key(0, ui.KeyRight)
			drain(s)
			tt.Frame()
			if to := s.seekSig().Peek(); to < 1 || !s.seeking {
				t.Fatalf("the arrow left the bar at %.1f s, waiting %v", to, s.seeking)
			}
			c.goes(t, s, tt)
			if at := s.seekSig().Peek(); at != 0 || s.seeking {
				t.Errorf("the bar stands at %.1f s, waiting %v", at, s.seeking)
			}
			if a, _ := tt.AccessByRole(ui.RoleSlider, locales.PlayerSeek()); !strings.HasPrefix(a.Value, clock(0)+" ") {
				t.Errorf("the bar says %q", a.Value)
			}
		})
	}
}

// TestSeekByMouseAsItLoads clicks a seek bar that has the keyboard's focus while
// the next song loads, which seeks once it sounds, in the player bar and the mini
// player; and has a song load again as the mouse holds the bar, which seeks
// nowhere: the user hasn't let go of it (#1822).
func TestSeekByMouseAsItLoads(t *testing.T) {
	for _, mini := range []bool{false, true} {
		s := newTestShell(t)
		s.p.PlayTracks([]media.Track{testTracks[0], quietTrack}, 0)
		s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
		var tt *ui.Tester
		if mini {
			tt = newTester(t, s, s.miniView, miniWidth, miniHeight)
		} else {
			tt = testerOf(t, s, 1280, 800)
			show(s, tt, "/library")
		}
		songAt(t, s, tt, 175*time.Second)
		if err := tt.Focus(locales.PlayerSeek()); err != nil {
			t.Fatal(err)
		}
		loadsNext(t, s, tt)
		bar, _ := tt.Find(locales.PlayerSeek())
		half := pt(bar.X+bar.W/2, bar.Y+bar.H/2)
		tt.MoveTo(half)
		tt.PressButton(half, 0, 1)
		tt.Frame()
		tt.ReleaseButton(half, 0)
		drain(s)
		tt.Frame()
		to := s.seekSig().Peek()
		s.p.Time(500*time.Millisecond, 0)
		s.settle(t, func(st player.State) bool { return !st.Loading })
		until(t, s, tt, "the seek once the song sounds", func() bool {
			return to > 30 && s.p.State().Position.Seconds() > to-1 && !s.seeking
		})
	}

	s := newTestShell(t)
	s.p.PlayTracks([]media.Track{quietTrack}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	s.p.Time(250*time.Millisecond, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, 1280, 800)
	show(s, tt, "/library")
	bar, _ := tt.Find(locales.PlayerSeek())
	half := pt(bar.X+bar.W/2, bar.Y+bar.H/2)
	tt.MoveTo(half)
	tt.PressButton(half, 0, 1)
	tt.Frame()
	was := breakStream(t, s, tt)
	drain(s)
	tt.Frame()
	soundAgain(t, s, tt, was)
	if at := s.p.State().Position; at > 5*time.Second {
		t.Errorf("the song goes to %v with the button still down", at)
	}
	tt.ReleaseButton(half, 0)
}
