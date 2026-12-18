package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/sharecard"
	"github.com/fzn0x/mixmusic/internal/sharevideo"
	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/lyrics"
)

// syncedKites are synced lyrics of three lines, 2 s apart.
func syncedKites() lyrics.Lyrics {
	return lyrics.Lyrics{Source: "LRCLIB", Synced: true, Lines: []lyrics.Line{
		{TimeMs: 0, Text: "Paper kites"}, {TimeMs: 2000, Text: "Over the river"}, {TimeMs: 4000, Text: "Under the bridge"}}}
}

// TestShareVideo makes a video of lines of synced lyrics: Share lines
// offers it once lines are chosen, the panel previews the card of each,
// and Save video makes it where the user says (#1378).
func TestShareVideo(t *testing.T) {
	s := newTestShell(t)
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: syncedKites()}
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 900)
	dir := t.TempDir()
	out := filepath.Join(dir, "kites.mp4")
	asked := savesTo(t, out)

	was, wasFF := shareVideoMaker, shareVideoFFmpeg
	t.Cleanup(func() { shareVideoMaker, shareVideoFFmpeg = was, wasFF })
	shareVideoFFmpeg = func(*shell) (string, error) { return "", tools.ErrNoFFmpeg }
	made := make(chan shareVideoWork, 1)
	shareVideoMaker = func(_ *shell, _ context.Context, w shareVideoWork, path string, progress func(float64)) error {
		progress(0.5)
		made <- w
		return os.WriteFile(path, []byte("mp4"), 0o644)
	}

	s.open("/lyrics")
	tt.Frame()
	click(t, s, tt, "share lines")
	if tt.HasText("make a video") {
		t.Fatal("a video is offered before any line is chosen")
	}
	click(t, s, tt, "Paper kites")
	click(t, s, tt, "Over the river")
	click(t, s, tt, "make a video")
	if !tt.HasText("Lyrics video") || !tt.HasText("2 lines, 0:04") {
		t.Fatalf("texts: %q", tt.Texts())
	}
	v := &s.shareVideo
	if got := []int{v.tl.Lit[0].Line, v.tl.Lit[1].Line}; !slices.Equal(got, []int{0, 1}) || v.tl.Length() != 4*time.Second {
		t.Fatalf("the timeline is %+v", v.tl)
	}
	// The preview is drawn once the cover is known.
	for deadline := time.Now().Add(30 * time.Second); len(v.frames) == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("no preview; failed %q", v.failed)
		}
		s.drain()
		tt.Frame()
	}

	// Without ffmpeg, the panel says so.
	click(t, s, tt, "save video")
	if !v.needFFmpeg || !tt.HasText("MixMusic makes videos with ffmpeg, a free program it hasn't found on this computer.") {
		t.Fatalf("no word of ffmpeg: %q", tt.Texts())
	}

	shareVideoFFmpeg = func(*shell) (string, error) { return "ffmpeg", nil }
	click(t, s, tt, "theme")
	if s.set.LyricsVideoGround != "theme" {
		t.Errorf("the ground is %q", s.set.LyricsVideoGround)
	}
	click(t, s, tt, "save video")
	select {
	case <-asked:
	case <-time.After(5 * time.Second):
		t.Fatal("no save dialog opened")
	}
	var w shareVideoWork
	select {
	case w = <-made:
	case <-time.After(10 * time.Second):
		t.Fatal("no video made")
	}
	if w.ffmpeg != "ffmpeg" || w.track.ID != testTracks[0].ID || len(w.tl.Lit) != 2 {
		t.Errorf("made %+v", w)
	}
	// The cards are the theme's poster, the line lit in the text's colour.
	card := w.cards(nil, 1)
	if card.Style != sharecard.StylePoster || len(card.Lines) != 2 || card.Lines[1].Ink != card.Colors.Text || card.Lines[0].Ink != card.Colors.Muted {
		t.Errorf("the card of the second line is %+v", card)
	}
	if card.Mark == nil {
		t.Error("the card has no mark")
	}
	until(t, s, tt, "the video saved", func() bool { return tt.HasText("Saved the video as kites.mp4") })
	if v.making || v.failed != "" {
		t.Errorf("making %v, failed %q", v.making, v.failed)
	}
	if _, err := os.Stat(out); err != nil {
		t.Error(err)
	}

	// Closing the panel lets its cards go.
	click(t, s, tt, "close")
	tt.Frame()
	if v.open || v.frames != nil {
		t.Error("the panel stays")
	}
}

// TestShareVideoCards lights the line asked in the sticker of the cover
// ground, and leaves the mark off when the setting does.
func TestShareVideoCards(t *testing.T) {
	s := newTestShell(t)
	v := &shareVideo{track: testTracks[0], ly: syncedKites(), texts: []string{"Paper kites", "Over the river"}}
	card := s.shareVideoCards(v, "cover", false)(nil, 1)
	if card.Style != sharecard.StyleSticker || card.Lit != 1 || card.Mark != nil {
		t.Errorf("card %+v", card)
	}
	// The lines, then the song's title and where the lyrics come from.
	if len(card.Lines) < 4 || card.Lines[0].Text != "Paper kites" || card.Lines[2].Text != testTracks[0].Title {
		t.Errorf("lines %+v", card.Lines)
	}
}

// TestShareVideoOnlyOfTimedLyricsOnComputers offers a video of synced
// lyrics shown with their times, on computers.
func TestShareVideoOnlyOfTimedLyricsOnComputers(t *testing.T) {
	s := newTestShell(t)
	ly := syncedKites()
	if !s.canShareVideo(ly) {
		t.Error("no video of synced lyrics")
	}
	s.set.LyricsPlain = true
	if s.canShareVideo(ly) {
		t.Error("a video of lyrics shown plain")
	}
	s.set.LyricsPlain = false
	ly.Synced = false
	if s.canShareVideo(ly) {
		t.Error("a video of lyrics without times")
	}
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	if s.canShareVideo(syncedKites()) {
		t.Error("a video on a phone")
	}
}

// TestShareVideoSaysWhyNoLine tells, in the panel, why lines too short
// for a video make none.
func TestShareVideoSaysWhyNoLine(t *testing.T) {
	s := newTestShell(t)
	ly := syncedKites()
	ly.Lines[1].TimeMs = 3900 // a glitch of 100 ms
	s.lyricPick = lyricsPick{on: true, track: testTracks[0].ID, lines: map[int]string{1: "Over the river"}}
	s.openShareVideo(testTracks[0], ly)
	if s.shareVideo.failed != errorText(sharevideo.ErrNoLines) || !errors.Is(sharevideo.ErrNoLines, sharevideo.ErrNoLines) {
		t.Errorf("failed %q", s.shareVideo.failed)
	}
}
