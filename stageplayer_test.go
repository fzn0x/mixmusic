package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// stageFound is the place of what is named name on the stage.
func stageFound(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(name)
	if !ok {
		t.Fatalf("the stage has no %q: %q", name, tt.Texts())
	}
	return r
}

// TestStagePlayerFits lays the cover, the song's names, its line and the
// buttons one under another, inside the window and beside the lyrics, from a
// small wide window to a large one.
func TestStagePlayerFits(t *testing.T) {
	for _, style := range []settings.LyricStyle{settings.LyricStyleGlass, lyricStyles[0].id} {
		s, _ := stageQueueOn(t)
		s.setPref(func(st *settings.Settings) { st.LyricsStyle = style })
		for _, c := range [][2]int{{700, 600}, {800, 600}, {1024, 640}, {1280, 820}, {1920, 1040}, {2560, 1080}} {
			tt := testerOf(t, s, c[0], c[1])
			tt.Advance(time.Second)
			w, h := float32(c[0]), float32(c[1])
			title := stageFound(t, tt, testTracks[1].Title)
			next, mute, like := stageFound(t, tt, "Next track"), stageFound(t, tt, "Mute"), stageFound(t, tt, "Like")
			seek := stageFound(t, tt, "Seek")
			side := stageSideWidth(w, lyricStyleOf(style))
			if size := stageCoverSize(w, h); size > side-24 || title.Y < size {
				t.Errorf("%s, %v: a cover %v wide in a side of %v, with the title at %v", style, c, size, side, title)
			}
			if seek.Y < title.Y+title.H || next.Y < seek.Y+seek.H-4 || next.Y+next.H > h-12 {
				t.Errorf("%s, %v: the title is at %v, the line at %v and the buttons at %v", style, c, title, seek, next)
			}
			if mute.X < 0 || like.X+like.W > side || mute.X+mute.W > next.X || like.X < next.X+next.W {
				t.Errorf("%s, %v: the buttons are at %v, %v and %v", style, c, mute, next, like)
			}
		}
	}
}

// TestStageSeek seeks with the line of the song, as the player bar's, and tells
// the time left.
func TestStageSeek(t *testing.T) {
	s, tt := stageQueueOn(t)
	line := stageFound(t, tt, "Seek")
	pad := s.st.Duration
	if pad <= 0 {
		t.Fatal("the track has no length")
	}
	tt.ClickAt(pt(line.X+line.W/2, line.Y+line.H/2))
	drain(s)
	half := pad / 2
	s.settle(t, func(st player.State) bool {
		return st.Position > half-3*time.Second && st.Position < half+3*time.Second
	})
	tt.Frame()
	tt.Advance(time.Second)
	left := s.st.Duration - time.Duration(s.seekSig().Peek()*float64(time.Second))
	if _, ok := tt.Find("-" + clock(left)); !ok {
		t.Errorf("the stage doesn't tell the %v left: %q", left, tt.Texts())
	}
	if !s.stageOpen().Peek() {
		t.Error("the line closed the stage")
	}
}

// TestStageLikeAndMute likes and mutes from the buttons at the ends.
func TestStageLikeAndMute(t *testing.T) {
	s, tt := stageQueueOn(t)
	// One of YouTube Music, whose like asks no service.
	s.p.Next()
	s.settle(t, func(st player.State) bool { return st.Index == 2 })
	drain(s)
	tt.Frame()
	id := testTracks[2].ID
	was := s.a.IsLiked(id)
	if err := tt.Click("Like"); err != nil {
		t.Fatal(err)
	}
	eventually(t, s, "the like", func() bool { return s.a.IsLiked(id) != was })
	tt.Frame()
	r := stageFound(t, tt, "Mute")
	tt.ClickAt(pt(r.X+r.W/2, r.Y+r.H/2))
	drain(s)
	s.settle(t, func(st player.State) bool { return st.Muted })
}
