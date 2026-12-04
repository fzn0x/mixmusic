package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/sharecard"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// sheets records what the share sheet is opened with, as a phone opens it.
func sheets(t *testing.T) chan mygo.ShareOptions {
	t.Helper()
	got := make(chan mygo.ShareOptions, 4)
	was := shareSheet
	shareSheet = func(o mygo.ShareOptions) error { got <- o; return nil }
	t.Cleanup(func() { shareSheet = was })
	return got
}

func sheet(t *testing.T, got chan mygo.ShareOptions) mygo.ShareOptions {
	t.Helper()
	select {
	case o := <-got:
		return o
	case <-time.After(10 * time.Second):
		t.Fatal("the share sheet didn't open")
	}
	return mygo.ShareOptions{}
}

// TestPhoneShare shares a song's link and its image through the system's
// share sheet on a phone (#911), in place of copying the link and of the
// dialog that saves the image: the sheet gets the link, and the image's
// PNG, of a card's size.
func TestPhoneShare(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	got := sheets(t)
	var copied []string
	was := copyText
	copyText = func(text string) { copied = append(copied, text) }
	t.Cleanup(func() { copyText = was })
	s := newTestShell(t)
	tr := testTracks[0]
	tr.URL = "https://music.youtube.com/watch?v=glassharbor"
	album := media.Album{ID: "al-x", Title: "Paper Lanterns", Source: media.SourceYouTube, Artists: []media.Ref{{Name: "North Pier"}},
		URL: "https://music.youtube.com/browse/MPREb_lanterns", Tracks: []media.Track{tr}}
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: album}
	tt := testerOf(t, s, 1280, 1800)
	show(s, tt, "/album/al-x")
	if err := tt.RightClick(tr.Title); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.ShareMenu(), locales.ShareCopyLink()); err == nil {
		t.Error("a phone offers to copy the link")
	}
	if err := tt.ChooseMenuItem(locales.ShareMenu(), locales.ShareSendLink()); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	if o := sheet(t, got); o.URL != tr.URL || len(o.Files) != 0 {
		t.Errorf("the sheet shares %+v", o)
	}
	if len(copied) != 0 {
		t.Errorf("the link went to the clipboard too: %q", copied)
	}

	if err := tt.RightClick(tr.Title); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.ShareMenu(), locales.ShareSendStory()); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	o := sheet(t, got)
	if len(o.Files) != 1 || !strings.HasSuffix(o.Files[0], ".png") || o.URL != "" {
		t.Fatalf("the sheet shares %+v", o)
	}
	f, err := os.Open(o.Files[0])
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != sharecard.Story.W || b.Dy() != sharecard.Story.H {
		t.Errorf("the story's image is %v", b)
	}
	if dir := filepath.Dir(o.Files[0]); filepath.Base(dir) != "mixmusic-share" {
		t.Errorf("the image is in %s", dir)
	}
	_ = os.Remove(o.Files[0])
}

// TestComputerShareCopies keeps a computer's Share as it was: it copies
// the link, with no item of the share sheet.
func TestComputerShareCopies(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = false
	sheets(t)
	s := newTestShell(t)
	tr := testTracks[0]
	tr.URL = "https://music.youtube.com/watch?v=glassharbor"
	album := media.Album{ID: "al-x", Title: "Paper Lanterns", Source: media.SourceYouTube, URL: "https://music.youtube.com/browse/MPREb_lanterns", Tracks: []media.Track{tr}}
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: album}
	tt := testerOf(t, s, 1280, 1800)
	show(s, tt, "/album/al-x")
	for _, label := range []string{locales.ShareSendLink(), locales.ShareSendImage(), locales.ShareSendStory()} {
		if err := tt.RightClick(tr.Title); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(locales.ShareMenu(), label); err == nil {
			t.Errorf("a computer offers %q", label)
		}
		tt.CloseMenu()
	}
}

// TestPhoneLyricsShare says to tap the lines on a phone, and shares their
// image through the share sheet (#911).
func TestPhoneLyricsShare(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	got := sheets(t)
	s := newTestShell(t)
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Source: "LRCLIB",
		Lines: []lyrics.Line{{Text: "Paper kites"}, {Text: "Over the river"}}}}
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 900)
	s.open("/lyrics")
	tt.Frame()
	click(t, s, tt, locales.LyricsShareLines())
	if !tt.HasText(locales.LyricsShareHintTap()) || tt.HasText(locales.LyricsShareHint()) {
		t.Fatalf("texts: %q", tt.Texts())
	}
	click(t, s, tt, "Paper kites")
	if tt.HasText(locales.LyricsShareSave()) {
		t.Error("a phone offers to save the image")
	}
	click(t, s, tt, locales.LyricsShareSend())
	if o := sheet(t, got); len(o.Files) != 1 || !strings.HasSuffix(o.Files[0], ".png") {
		t.Errorf("the sheet shares %+v", o)
	} else {
		_ = os.Remove(o.Files[0])
	}
}
