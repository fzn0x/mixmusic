package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
)

// ownShell is a copiesShell whose search of "kites" lists a YouTube Music
// track of Paper Kites, three minutes long, and a Spotify track of Low
// Water, as long as its file.
func ownShell(t *testing.T) (*shell, media.Track, media.Track) {
	t.Helper()
	s, _ := copiesShell(t)
	yt := media.Track{ID: media.ID(media.SourceYouTube, "dQw4w9WgXcQ"), Source: media.SourceYouTube, Title: "Paper Kites (single)",
		Artists: []media.Ref{{Name: "Ada Field"}}, DurationMs: 180000}
	sp := media.Track{ID: media.ID(media.SourceSpotify, "4uLU6hMCjMI75M1A2tKUQC"), Source: media.SourceSpotify, Title: "Low Water",
		Artists: []media.Ref{{Name: "The Harbour Lights"}}, DurationMs: 200}
	s.loads["search:kites"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{
		YouTube: media.SearchResults{Tracks: []media.Track{yt}}, Spotify: media.SearchResults{Tracks: []media.Track{sp}}, SpotifySignedIn: true}}
	return s, yt, sp
}

// TestOwnFileChoose chooses a file for a YouTube Music track from its
// menu, warns of a length that differs, and plays the file from then on;
// the menu says when the file is gone, and takes the choice back.
func TestOwnFileChoose(t *testing.T) {
	s, yt, _ := ownShell(t)
	tt := testerOf(t, s, 1280, 1800)
	show(s, tt, searchPath("kites"))
	until(t, s, tt, "the search", func() bool { return tt.HasText("Paper Kites (single)") })
	if err := tt.RightClick("Paper Kites (single)"); err != nil {
		t.Fatal(err)
	}
	if menu := tt.Menu(); !slices.Contains(menu, "Play my own file…") || slices.Contains(menu, "Use the stream again") {
		t.Fatalf("the track's menu holds %q", tt.Menu())
	}
	if err := tt.ChooseMenuItem("Play my own file…"); err != nil {
		t.Fatal(err)
	}
	drain(s)
	tt.Frame()
	until(t, s, tt, "the dialog", func() bool {
		return s.ownFileSubject().Peek() != nil && tt.HasText("your own file of Paper Kites (single)")
	})
	s.ownFileSubject().Peek().query.Set("kites")
	until(t, s, tt, "the search", func() bool { return tt.HasText("Play Paper Kites, Ada Field for this song") })
	if !hasAll(t, tt, "0:01, but the song lasts 3:00") {
		t.Errorf("a file of another length shows %q", tt.Texts())
	}
	click(t, s, tt, "Play Paper Kites, Ada Field for this song")
	until(t, s, tt, "the choice", func() bool { return s.ownFileSubject().Peek() == nil })
	o := s.svc.LocalFiles.OwnFile(yt.ID)
	if o.Status != localfiles.OwnReady || o.Path == "" {
		t.Fatalf("the choice is %+v", o)
	}
	src, err := s.svc.Player.Prepare(t.Context(), yt)
	if err != nil || !src.File || src.Track.ID != yt.ID {
		t.Errorf("the track plays %+v, %v", src, err)
	}
	// The file goes: the menu says so, and the stream plays meanwhile.
	if err := os.Remove(o.Path); err != nil {
		t.Fatal(err)
	}
	if err := tt.RightClick("Paper Kites (single)"); err != nil {
		t.Fatal(err)
	}
	if menu := tt.Menu(); !slices.Contains(menu, "Your file changed or is gone: use the stream again") || slices.Contains(menu, "Use the stream again") {
		t.Fatalf("the menu of a file that is gone holds %q", menu)
	}
	if err := tt.ChooseMenuItem("Your file changed or is gone: use the stream again"); err != nil {
		t.Fatal(err)
	}
	until(t, s, tt, "the stream again", func() bool { return s.svc.LocalFiles.OwnFile(yt.ID).Status == localfiles.OwnNone })
}

// TestOwnFileLength shows no warning for a file as long as the song.
func TestOwnFileLength(t *testing.T) {
	s, _, sp := ownShell(t)
	tt := testerOf(t, s, 1280, 1800)
	s.ownFileSubject().Set(&ownFileView{track: sp, query: ui.NewSignal("water"), busy: ui.NewSignal(false), problem: ui.NewSignal("")})
	show(s, tt, "/")
	until(t, s, tt, "the search", func() bool { return tt.HasText("Play Low Water, The Harbour Lights for this song") })
	if tt.HasText("but the song lasts") {
		t.Errorf("a file as long as the song warns: %q", tt.Texts())
	}
}

// TestOwnFileMenuLeftOut offers it for no track of this computer.
func TestOwnFileMenuLeftOut(t *testing.T) {
	for _, tr := range []media.Track{
		{ID: localfiles.TrackID(t.TempDir() + "/a.mp3"), Source: media.SourceFile},
		{ID: "yt:ep1", Source: media.SourceYouTube, Episode: &media.Episode{}},
		{ID: "srv:1", Source: media.SourceServer},
	} {
		if canOwnFile(tr) {
			t.Errorf("%+v can play a file of its own", tr)
		}
	}
}

// TestOwnFilesSwitch turns Use my own files when a stream fails off in
// Settings › Playback › Music on this computer, where it is on at first.
func TestOwnFilesSwitch(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3600)
	show(s, tt, "/settings/playback")
	if !hasAll(t, tt, "Use my own files when a stream fails") {
		t.Fatalf("the settings show %q", tt.Texts())
	}
	if !s.svc.Preferences.Get().OwnFiles {
		t.Fatal("off at first")
	}
	const label = "Use my own files when a stream fails"
	const description = "When the stream of a YouTube Music or Spotify track fails, or the network is gone and the track isn't downloaded, a file of this computer plays instead, but only when exactly one file is that song: the same title and artists, a length within 0.5%, and the same album when both name one. Nothing is sent to any service."
	focused := func() bool { return tt.Focused(label) && !tt.Focused(description) }
	for i := 0; i < 200 && !focused(); i++ {
		tt.Key(0, ui.KeyTab)
	}
	if !focused() {
		t.Fatalf("Tab doesn't reach the switch: %q", tt.Texts())
	}
	tt.Key(0, ui.KeySpace)
	drain(s)
	tt.Frame()
	if s.svc.Preferences.Get().OwnFiles {
		t.Error("the switch left it on")
	}
}

// TestTrackInfoOwnFile says in Track info which file plays for a track of
// a service, and where it is.
func TestTrackInfoOwnFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Kites", "01.flac")
	withTrackInfo(t, app.TrackInfo{Plays: app.PlaysEngine, File: &app.TrackFile{Kind: app.FileOwn, Path: path}})
	s := newTestShell(t)
	tt := tester(t, s)
	s.showTrackInfo(media.Track{ID: "yt:dQw4w9WgXcQ", Source: media.SourceYouTube, Title: "Teardrop"})
	until(t, s, tt, "the dialog", func() bool { return tt.HasText("Plays your file") })
	if !hasAll(t, tt, "Plays your file", path) {
		t.Errorf("Track info shows %q", tt.Texts())
	}
}
