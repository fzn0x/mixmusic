package app

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/tagwrite"
)

// ownApp is a localApp with one tagged song, and a Spotify track of the
// same song.
func ownApp(t *testing.T) (*App, media.Track, media.Track) {
	t.Helper()
	a, music := localApp(t)
	tagged(t, music, map[string]tagwrite.Tags{
		"Shore/01 Slow Tide.flac": {Title: "Slow Tide", Artists: []string{"The Harbour Lights"}, Album: "Shore", Track: 1},
	})
	scanned(t, a)
	song := trackNamed(t, &LocalFiles{a}, "Slow Tide")
	sp := media.Track{ID: media.ID(media.SourceSpotify, "4uLU6hMCjMI75M1A2tKUQC"), Source: media.SourceSpotify, Title: "Slow Tide",
		Artists: []media.Ref{{Name: "The Harbour Lights"}}, Album: &media.Ref{Name: "Shore"}, DurationMs: song.DurationMs}
	return a, song, sp
}

// TestOwnFilePlays plays the file chosen for a Spotify track in the
// engine, as the track itself, with no word to Spotify, and plays its
// stream again once the choice is taken back.
func TestOwnFilePlays(t *testing.T) {
	a, song, sp := ownApp(t)
	l := &LocalFiles{a}
	if err := l.ChooseOwnFile(sp.ID, song.ID); err != nil {
		t.Fatal(err)
	}
	for name, prepare := range map[string]func(context.Context, media.Track) (PlaybackSource, error){
		"Prepare": (&Player{a}).Prepare, "PrepareStream": (&Player{a}).PrepareStream} {
		src, err := prepare(context.Background(), sp)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		_, native, _ := media.ParseID(song.ID)
		if src.Mode != PlaybackStream || !src.File || src.Track.ID != sp.ID || !strings.HasSuffix(src.URL, "file/"+native) || !src.Cached {
			t.Errorf("%s: %+v", name, src)
		}
	}
	if !a.playsOffline(sp) {
		t.Error("a track with a file of its own waits for the network")
	}
	if info := l.OwnFile(sp.ID); info.Status != localfiles.OwnReady || !strings.HasSuffix(info.Path, "01 Slow Tide.flac") {
		t.Errorf("the choice is %+v", info)
	}
	if err := l.UseStreamAgain(sp.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.ownSource(context.Background(), sp); ok {
		t.Error("a choice taken back still plays")
	}
}

// TestOwnFileGone gives way to the stream for a file that is gone, and
// tells so once for each track, while the track plays now.
func TestOwnFileGone(t *testing.T) {
	a, song, sp := ownApp(t)
	l := &LocalFiles{a}
	if err := l.ChooseOwnFile(sp.ID, song.ID); err != nil {
		t.Fatal(err)
	}
	path, _ := a.localFiles.FileOf(song.ID)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.ownSource(context.Background(), sp); ok || a.ownTold.told[sp.ID] {
		t.Fatalf("ahead of the track playing, a file that is gone plays: %v, told %v", ok, a.ownTold.told)
	}
	if _, ok := a.ownSource(player.PlayingNow(context.Background()), sp); ok || !a.ownTold.told[sp.ID] {
		t.Errorf("a file that is gone plays: %v, told %v", ok, a.ownTold.told)
	}
	if got := l.OwnFile(sp.ID); got.Status != localfiles.OwnGone {
		t.Errorf("the choice is %+v", got)
	}
	// Chosen again, it is told again if it goes again.
	if err := l.UseStreamAgain(sp.ID); err != nil || a.ownTold.told[sp.ID] {
		t.Errorf("taken back: %v, told %v", err, a.ownTold.told)
	}
}

// TestOwnFileStandIn plays the one file that is the song when a stream
// fails, unless the setting is off, or the track is not a service's.
func TestOwnFileStandIn(t *testing.T) {
	a, song, sp := ownApp(t)
	s := playerServices{a}
	st := a.settings.Get()
	st.OwnFiles = true
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	src, ok := s.StandIn(sp)
	if !ok || !src.File || src.Track.ID != sp.ID || !strings.HasPrefix(src.URL, schemeURL(streamScheme)+"file/") {
		t.Errorf("the stand-in is %+v %v", src, ok)
	}
	if !a.playsOffline(sp) {
		t.Error("a track with one file of its song waits for the network")
	}
	if _, ok := s.StandIn(song); ok {
		t.Error("a file stood in for a file")
	}
	other := sp
	other.Artists = []media.Ref{{Name: "Ada Field"}}
	if _, ok := s.StandIn(other); ok || a.playsOffline(other) {
		t.Error("a file of another artist stood in")
	}
	st.OwnFiles = false
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.StandIn(sp); ok || a.playsOffline(sp) {
		t.Error("a file stood in with the setting off")
	}
}

// TestOwnFileTrackInfo tells in Track info which file plays for a Spotify
// track: the one chosen, and the one that stands in while it plays.
func TestOwnFileTrackInfo(t *testing.T) {
	a, song, sp := ownApp(t)
	l := &LocalFiles{a}
	if info := infoOf(t, a, sp, nil); info.File != nil {
		t.Fatalf("with no file, Track info has %+v", info.File)
	}
	if err := l.ChooseOwnFile(sp.ID, song.ID); err != nil {
		t.Fatal(err)
	}
	path, _ := a.localFiles.FileOf(song.ID)
	info := infoOf(t, a, sp, nil)
	if f := info.File; f == nil || f.Kind != FileOwn || f.Path != path || f.Problem != "" || f.Tags == nil || info.Plays != PlaysEngine {
		t.Errorf("a file chosen: %+v", info)
	}
	if err := l.UseStreamAgain(sp.ID); err != nil {
		t.Fatal(err)
	}
	st := a.settings.Get()
	st.OwnFiles = true
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	src, ok := playerServices{a}.StandIn(sp)
	if !ok {
		t.Fatal("no stand-in")
	}
	if f := infoOf(t, a, sp, &src).File; f == nil || f.Kind != FileOwn || f.Path != path {
		t.Errorf("a file standing in: %+v", f)
	}
}
