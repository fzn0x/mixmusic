package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// skipShell is a test shell playing an episode an hour long, 100 seconds
// in, then a song.
func skipShell(t *testing.T) *shell {
	t.Helper()
	s := newTestShell(t)
	ep := testEpisode("yt:skip1", "A long talk", "2026-11-02", 3600000)
	s.loads["related-"+ep.ID] = &loaded[[]media.Shelf]{done: true}
	s.p.PlayTracks([]media.Track{ep, testTracks[0]}, 0)
	s.settle(t, func(st player.State) bool { cur, ok := st.Current(); return ok && cur.Track.ID == ep.ID && st.Playing })
	s.p.Seek(100 * time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == 100*time.Second })
	return s
}

// TestSkipButtons shows an episode's skip buttons in the player bar, by
// the seconds of Settings › Playback › Speed, 15 back and 30 ahead at
// first, which move by them; the arrow keys move by the same seconds.
// A song shows none, and its keys move 10 seconds (#647).
func TestSkipButtons(t *testing.T) {
	s := skipShell(t)
	tt := testerOf(t, s, 1280, 800)
	show(s, tt, "/")
	for _, want := range []string{"Back 15 seconds", "Forward 30 seconds", "Previous", "Next"} {
		if _, ok := tt.AccessNamed(want); !ok {
			t.Errorf("the player bar has no %q", want)
		}
	}
	back, _ := tt.Find("Back 15 seconds")
	prev, _ := tt.Find("Previous")
	forward, _ := tt.Find("Forward 30 seconds")
	next, _ := tt.Find("Next")
	if !(prev.X < back.X && back.X < forward.X && forward.X < next.X) {
		t.Errorf("the skips aren't inside previous and next: %v %v %v %v", prev, back, forward, next)
	}
	click(t, s, tt, "Forward 30 seconds")
	s.settle(t, func(st player.State) bool { return st.Position == 130*time.Second })
	click(t, s, tt, "Back 15 seconds")
	s.settle(t, func(st player.State) bool { return st.Position == 115*time.Second })
	tt.Key(0, ui.KeyRight)
	s.settle(t, func(st player.State) bool { return st.Position == 145*time.Second })
	tt.Key(0, ui.KeyLeft)
	s.settle(t, func(st player.State) bool { return st.Position == 130*time.Second })

	s.setPref(func(st *settings.Settings) { st.PodcastSkip.Back, st.PodcastSkip.Forward = 5, 60 })
	s.save()
	tt.Frame()
	if _, ok := tt.AccessNamed("Back 5 seconds"); !ok {
		t.Errorf("Skip back at 5 seconds: %q", tt.Texts())
	}
	click(t, s, tt, "Forward 60 seconds")
	s.settle(t, func(st player.State) bool { return st.Position == 190*time.Second })
	titles := map[string]string{}
	for _, cmd := range s.commands() {
		titles[cmd.id] = cmd.title
	}
	if titles["player.back"] != "Back 5 seconds" || titles["player.forward"] != "Forward 60 seconds" {
		t.Errorf("the palette's commands, in an episode: %q, %q", titles["player.back"], titles["player.forward"])
	}

	s.p.Next()
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return ok && cur.Track.ID == testTracks[0].ID && st.Playing
	})
	tt.Frame()
	if _, ok := tt.AccessNamed("Forward 60 seconds"); ok {
		t.Error("a song shows the episode's skip buttons")
	}
	for _, cmd := range s.commands() {
		if cmd.id == "player.forward" && cmd.title != "Forward 10 seconds" {
			t.Errorf("the palette's Forward, in a song: %q", cmd.title)
		}
	}
	tt.Key(0, ui.KeyRight)
	s.settle(t, func(st player.State) bool { return st.Position >= 10*time.Second })
}

// TestSkipButtonsMini shows an episode's skip buttons in the mini player
// where it has room, and in its menu where it hasn't.
func TestSkipButtonsMini(t *testing.T) {
	s := skipShell(t)
	tt := newTester(t, s, s.miniView, 420, 132)
	tt.Frame()
	if _, ok := tt.AccessNamed("Back 15 seconds"); !ok {
		t.Errorf("the mini player has no skip back: %q", tt.Texts())
	}
	click(t, s, tt, "Forward 30 seconds")
	s.settle(t, func(st player.State) bool { return st.Position == 130*time.Second })
	for _, c := range []struct {
		w      float32
		hidden miniOptional
	}{
		{420, 0},
		{264, miniRepeat | miniShuffle | miniDislike},
		{140, miniRepeat | miniShuffle | miniDislike | miniLike | miniSkips},
	} {
		if r := miniRowWith(c.w, true, true); r.hidden != c.hidden {
			t.Errorf("in %v, an episode's row hides %b, want %b", c.w, r.hidden, c.hidden)
		}
	}
	if r := miniRowWith(250, true, false); r.hidden != miniRepeat {
		t.Errorf("a song's row hides %b, as it did before the skips", r.hidden)
	}
}

// TestSkipIcons draws the seconds inside the skip buttons' circles.
func TestSkipIcons(t *testing.T) {
	const n = 48
	for _, name := range []string{skipIconName(false, 15), skipIconName(true, 30)} {
		img := ui.Render(func() {
			ui.Box().Style(style.Width(n), style.Height(n), style.Background(style.RGB(0, 0, 0))).Children(func() {
				ui.Icon(icon(name)).Style(style.FontSize(n), style.TextColor(style.RGB(255, 255, 255)))
			})
		}, n, n, 1)
		inked := 0
		// The middle of the circle, which only the seconds ink.
		for y := n * 2 / 5; y < n*3/5; y++ {
			for x := n * 2 / 5; x < n*3/5; x++ {
				if img.RGBAAt(x, y).R > 128 {
					inked++
				}
			}
		}
		if inked < 10 {
			t.Errorf("%s: %d pixels of its seconds", name, inked)
		}
	}
}

// TestSkipButtonsPhone fits an episode's skip buttons in the transport of
// a phone's now playing sheet, at the narrowest phone the tests take, with
// shuffle and repeat at its ends.
func TestSkipButtonsPhone(t *testing.T) {
	s := skipShell(t)
	tt := testerOf(t, s, 360, 800)
	show(s, tt, "/")
	tapOn(t, s, tt, locales.PlayerOpenNowPlaying())
	settle(tt)
	if !s.phone.sheet.Peek() {
		t.Fatal("the player bar opened no sheet")
	}
	for _, label := range []string{locales.PlayerShuffle(), "Back 15 seconds", locales.PlayerPrevious(), locales.PlayerNext(), "Forward 30 seconds", locales.PlayerRepeatOff()} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.X+r.W > 360 {
			t.Errorf("%q isn't in the sheet: %v, %v", label, r, ok)
		}
	}
}

// TestSkipSettings shows Skip back and Skip forward in Settings ›
// Playback › Speed, below Podcasts, at 15 and 30 seconds at first.
func TestSkipSettings(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3200)
	show(s, tt, "/settings/playback")
	podcasts, ok := tt.Find("Speed of podcasts")
	back, ok2 := tt.Find("Skip back")
	forward, ok3 := tt.Find("Skip forward")
	if !ok || !ok2 || !ok3 || back.Y <= podcasts.Y || forward.Y <= back.Y {
		t.Fatalf("the skips aren't below the podcasts' speed: %q", tt.Texts())
	}
	if !showsText(tt.Texts(), "15 s") || !showsText(tt.Texts(), "30 s") {
		t.Errorf("the skips at first: %q", tt.Texts())
	}
	for _, q := range []string{"skip back", "rewind", "seconds"} {
		show(s, tt, settingsPath("playback", q))
		if _, ok := tt.Find("Skip back"); !ok {
			t.Errorf("searching %q doesn't find Skip back", q)
		}
	}
}
