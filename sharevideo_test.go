package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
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

	keepShareVideoHooks(t)
	shareVideoEncoder = func(context.Context, string) (string, error) { return "libx264", nil }
	// No ffmpeg until it is downloaded.
	installed := make(chan bool, 1)
	installed <- false
	shareVideoFFmpeg = func(*shell) (string, bool, error) {
		ok := <-installed
		installed <- ok
		if !ok {
			return "", false, tools.ErrNoFFmpeg
		}
		return "ffmpeg", true, nil
	}
	ffmpegDownload = func(*shell) (string, int64, bool) { return "example.com", 50 << 20, true }
	installFFmpeg = func(_ *shell, _ context.Context, progress func(done, total int64)) error {
		progress(50, 100)
		<-installed
		installed <- true
		return nil
	}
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
	v := s.shareVideoSubject().Peek()
	if got := []int{v.tl.Lit[0].Line, v.tl.Lit[1].Line}; !slices.Equal(got, []int{0, 1}) || v.tl.Length() != 4*time.Second {
		t.Fatalf("the timeline is %+v", v.tl)
	}
	// The preview is drawn once the cover is known.
	for deadline := time.Now().Add(30 * time.Second); len(v.frames) == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("no preview; failed %q", v.failed.Peek())
		}
		drain(s)
		tt.Frame()
	}

	click(t, s, tt, "theme")
	if s.set.LyricsVideoGround != "theme" {
		t.Errorf("the ground is %q", s.set.LyricsVideoGround)
	}
	// Without ffmpeg, the panel says so, and offers to download it, which
	// goes on to save the video.
	click(t, s, tt, "save video")
	if !v.needFFmpeg.Peek() || !tt.HasText("MixMusic makes videos with ffmpeg, a free program it hasn't found on this computer.") ||
		!tt.HasText("ffmpeg is free software by the FFmpeg developers, under the GNU GPL. MixMusic downloads a build of it from example.com, 50 MB, into its own folder.") {
		t.Fatalf("no word of ffmpeg: %q", tt.Texts())
	}
	click(t, s, tt, "download ffmpeg")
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
	if w.ffmpeg != "ffmpeg" || w.enc != "libx264" || w.track.ID != testTracks[0].ID || len(w.tl.Lit) != 2 {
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
	if v.making.Peek() || v.failed.Peek() != "" {
		t.Errorf("making %v, failed %q", v.making.Peek(), v.failed.Peek())
	}
	if _, err := os.Stat(out); err != nil {
		t.Error(err)
	}

	// Closing the panel lets its cards go.
	click(t, s, tt, "close")
	tt.Frame()
	if s.shareVideoSubject().Peek() != nil {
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
	s.setPref(func(st *settings.Settings) { st.LyricsPlain = true })
	if s.canShareVideo(ly) {
		t.Error("a video of lyrics shown plain")
	}
	s.setPref(func(st *settings.Settings) { st.LyricsPlain = false })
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
	if s.shareVideoSubject().Peek().failed.Peek() != errorText(sharevideo.ErrNoLines) {
		t.Errorf("failed %q", s.shareVideoSubject().Peek().failed.Peek())
	}
}

// keepShareVideoHooks puts back what a test of the video replaces.
func keepShareVideoHooks(t *testing.T) {
	t.Helper()
	was, wasFF, wasEnc, wasGet, wasDL := shareVideoMaker, shareVideoFFmpeg, shareVideoEncoder, installFFmpeg, ffmpegDownload
	t.Cleanup(func() {
		shareVideoMaker, shareVideoFFmpeg, shareVideoEncoder, installFFmpeg, ffmpegDownload = was, wasFF, wasEnc, wasGet, wasDL
	})
}

// openedKites opens the panel of a video of the first two lines of
// syncedKites, its cover known.
func openedKites(t *testing.T, s *shell) *shareVideo {
	t.Helper()
	s.lyricPick = lyricsPick{on: true, track: testTracks[0].ID, lines: map[int]string{0: "Paper kites", 1: "Over the river"}}
	s.openShareVideo(testTracks[0], syncedKites())
	v := s.shareVideoSubject().Peek()
	for deadline := time.Now().Add(10 * time.Second); !v.covered.Peek(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the cover never came")
		}
		drain(s)
	}
	return v
}

// TestShareVideoKeepsTheSongsOwnTiming times the video by the song's own
// timing of its lyrics, not by Settings' timing of every song, which is a
// delay of this computer's output.
func TestShareVideoKeepsTheSongsOwnTiming(t *testing.T) {
	s := newTestShell(t)
	s.setPref(func(st *settings.Settings) { st.LyricsOffset = -300 })
	v := openedKites(t, s)
	if got := v.tl.Stretches[0].From; got != 0 {
		t.Errorf("the video starts at %v of the song, want its first line's 0s", got)
	}
}

// TestShareVideoWaitsForTheCover offers Save video only once the cover is
// known, so that the video is the preview.
func TestShareVideoWaitsForTheCover(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 900)
	v := openedKites(t, s)
	tt.Frame()
	if !tt.HasText("save video") {
		t.Fatalf("no save once the cover is known: %q", tt.Texts())
	}
	v.covered.Set(false)
	tt.Frame()
	if tt.HasText("save video") {
		t.Error("save video offered before the cover is known")
	}
}

// TestShareVideoOwnFFmpegMissing says the user's own ffmpeg isn't where
// they said, and offers no download, which wouldn't run while their path
// is set.
func TestShareVideoOwnFFmpegMissing(t *testing.T) {
	s := newTestShell(t)
	keepShareVideoHooks(t)
	s.setPref(func(st *settings.Settings) { st.FFmpegPath = `C:\gone\ffmpeg.exe` })
	shareVideoFFmpeg = func(*shell) (string, bool, error) {
		return "", false, fmt.Errorf("ffmpeg not found at C:\\gone\\ffmpeg.exe: %w", tools.ErrNoFFmpeg)
	}
	v := openedKites(t, s)
	s.makeShareVideo(v)
	if v.needFFmpeg.Peek() || !strings.Contains(v.failed.Peek(), "ffmpeg not found at") {
		t.Errorf("need %v, failed %q", v.needFFmpeg.Peek(), v.failed.Peek())
	}
}

// TestShareVideoOffersOursForAnFFmpegWithoutH264 offers MixMusic's ffmpeg
// when the system's can't make H.264, before asking where to save.
func TestShareVideoOffersOursForAnFFmpegWithoutH264(t *testing.T) {
	s := newTestShell(t)
	keepShareVideoHooks(t)
	shareVideoFFmpeg = func(*shell) (string, bool, error) { return "/usr/bin/ffmpeg", false, nil }
	shareVideoEncoder = func(context.Context, string) (string, error) { return "", sharevideo.ErrNoEncoder }
	asked := savesTo(t, filepath.Join(t.TempDir(), "v.mp4"))
	v := openedKites(t, s)
	s.makeShareVideo(v)
	for deadline := time.Now().Add(10 * time.Second); v.making.Peek(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("still checking the encoder")
		}
		drain(s)
	}
	if !v.needFFmpeg.Peek() || !v.noH264.Peek() || v.failed.Peek() != "" {
		t.Errorf("need %v, no H.264 %v, failed %q", v.needFFmpeg.Peek(), v.noH264.Peek(), v.failed.Peek())
	}
	select {
	case <-asked:
		t.Error("asked where to save a video it can't make")
	default:
	}
}
