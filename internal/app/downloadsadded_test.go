package app

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// likeApp is an app with a library, settings and downloads that never
// start, so that what joins them stays waiting.
func likeApp(t *testing.T, fn ...func(*settings.Settings)) *App {
	t.Helper()
	lib, err := library.Open(filepath.Join(t.TempDir(), "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := &App{library: lib, settings: testSettings(t, fn...), youtube: youtube.New(), spotify: spotify.NewClient(spotify.NewAuth("client"))}
	a.downloads = downloads.Open(filepath.Join(t.TempDir(), "downloads"), downloads.Options{})
	t.Cleanup(a.downloads.Close)
	return a
}

// kind is where the download of the track id is.
func (a *App) kind(id string) downloads.Kind { return a.downloads.Snapshot().State(id).Kind }

// likedHolds is the tracks the download of the liked songs holds.
func likedHolds(a *App) []string {
	v, _ := a.downloads.Snapshot().Collection(likedDownloadID)
	return v.Tracks
}

func likeDownloaded(a *App, tracks ...media.Track) {
	a.downloads.AddCollection(downloads.Collection{ID: likedDownloadID, Kind: "liked", Title: "Liked songs", Source: media.SourceLocal}, tracks, "best")
}

// TestLikeDownloadsAtOnce adds a song liked to the download of the liked
// songs without a page, YouTube Music and Spotify tracks alike, leaves out
// a song on this computer, a track of a music server and a live stream,
// and leaves a song unliked, a song that failed and one removed as they
// are.
func TestLikeDownloadsAtOnce(t *testing.T) {
	a := likeApp(t)
	c := &Collection{a}
	ctx := context.Background()
	old, gone := ytTrack("ooooooooooo"), ytTrack("ggggggggggg")
	for _, tr := range []media.Track{old, gone} {
		if err := c.SetLiked(ctx, tr, true); err != nil {
			t.Fatal(err)
		}
	}
	likeDownloaded(a, old, gone)
	a.downloads.Remove(gone.ID)

	fresh := ytTrack("fffffffffff")
	spotify := media.Track{ID: "sp:abc", Source: media.SourceSpotify, Title: "Strobe"}
	file := media.Track{ID: "file:/music/a.mp3", Source: media.SourceFile, Title: "Mine"}
	served := media.Track{ID: "jellyfin:1", Source: media.SourceServer, Title: "Served"}
	for _, tr := range []media.Track{fresh, spotify, file, served} {
		if err := c.SetLiked(ctx, tr, true); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{fresh.ID, spotify.ID} {
		if k := a.kind(id); k != downloads.Waiting {
			t.Errorf("the liked %s is %v, not waiting", id, k)
		}
	}
	for _, id := range []string{file.ID, served.ID, gone.ID} {
		if k := a.kind(id); k != downloads.None {
			t.Errorf("the liked %s is %v, but doesn't download", id, k)
		}
	}
	if got, want := likedHolds(a), []string{spotify.ID, fresh.ID, gone.ID, old.ID}; !slices.Equal(got, want) {
		t.Errorf("the liked songs download holds %v, not %v", got, want)
	}

	// An unlike leaves the download as it is.
	if err := c.SetLiked(ctx, fresh, false); err != nil {
		t.Fatal(err)
	}
	if a.kind(fresh.ID) != downloads.Waiting || !slices.Contains(likedHolds(a), fresh.ID) {
		t.Error("an unlike took the song out of the download")
	}
}

// TestLikeDownloadsRules leaves a like alone when the liked songs aren't
// downloaded or Download songs added later is off, and downloads it on
// its own when Download songs as you like them is on.
func TestLikeDownloadsRules(t *testing.T) {
	ctx := context.Background()
	song := ytTrack("sssssssssss")

	a := likeApp(t)
	if err := (&Collection{a}).SetLiked(ctx, song, true); err != nil || a.kind(song.ID) != downloads.None {
		t.Errorf("a like with the liked songs not downloaded is %v: %v", a.kind(song.ID), err)
	}

	a = likeApp(t, func(s *settings.Settings) { s.DownloadAdded = false })
	likeDownloaded(a, ytTrack("ooooooooooo"))
	if err := (&Collection{a}).SetLiked(ctx, song, true); err != nil || a.kind(song.ID) != downloads.None {
		t.Errorf("a like with Download songs added later off is %v: %v", a.kind(song.ID), err)
	}

	a = likeApp(t, func(s *settings.Settings) { s.DownloadLiked = true })
	c := &Collection{a}
	file := media.Track{ID: "file:/music/a.mp3", Source: media.SourceFile, Title: "Mine"}
	for _, tr := range []media.Track{song, file} {
		if err := c.SetLiked(ctx, tr, true); err != nil {
			t.Fatal(err)
		}
	}
	if a.kind(song.ID) != downloads.Waiting || a.kind(file.ID) != downloads.None {
		t.Errorf("liked on its own, the song is %v and the file %v", a.kind(song.ID), a.kind(file.ID))
	}
	if _, held := a.downloads.Snapshot().Collection(likedDownloadID); held {
		t.Error("liking a song downloaded the liked songs")
	}

	a = likeApp(t, func(s *settings.Settings) { s.DownloadLiked, s.DownloadAdded = true, false })
	likeDownloaded(a)
	if err := (&Collection{a}).SetLiked(ctx, song, true); err != nil || a.kind(song.ID) != downloads.Waiting {
		t.Errorf("with Download songs added later off, the song liked is %v: %v", a.kind(song.ID), err)
	}
}

// TestLikeDownloadsBacklog leaves to the liked songs' page, which asks
// first, a backlog of more than a hundred songs the download never held.
func TestLikeDownloadsBacklog(t *testing.T) {
	a := likeApp(t)
	likeDownloaded(a, ytTrack("ooooooooooo"))
	var many []media.Track
	for i := range downloads.BigCount + 1 {
		many = append(many, ytTrack(fmt.Sprintf("m%010d", i)))
	}
	if _, err := a.library.LikeAll(many); err != nil {
		t.Fatal(err)
	}
	song := ytTrack("sssssssssss")
	if err := (&Collection{a}).SetLiked(context.Background(), song, true); err != nil {
		t.Fatal(err)
	}
	if a.kind(song.ID) != downloads.None || a.kind(many[0].ID) != downloads.None {
		t.Error("a backlog of a hundred and one songs downloaded without a question")
	}
}

// TestMixDownloadsAtOnce adds a song added to a downloaded mix to its
// download from any add, and leaves a mix not downloaded alone.
func TestMixDownloadsAtOnce(t *testing.T) {
	a := likeApp(t)
	c := &Collection{a}
	first := ytTrack("aaaaaaaaaaa")
	mix, err := c.CreatePlaylist("Road trip", "", []media.Track{first})
	if err != nil {
		t.Fatal(err)
	}
	other, err := c.CreatePlaylist("Other", "", []media.Track{first})
	if err != nil {
		t.Fatal(err)
	}
	a.downloads.AddCollection(downloads.Collection{ID: mixDownloadID(mix.ID), Kind: "mix", Title: "Road trip", Source: media.SourceLocal},
		[]media.Track{first}, "best")

	b, d, e := ytTrack("bbbbbbbbbbb"), ytTrack("ddddddddddd"), ytTrack("eeeeeeeeeee")
	file := media.Track{ID: "file:/music/a.mp3", Source: media.SourceFile, Title: "Mine"}
	if _, err := c.AddToMix(mix.ID, []media.Track{b, file}); err != nil {
		t.Fatal(err)
	}
	if err := c.AddToPlaylist(context.Background(), mix.ID, []media.Track{d}); err != nil {
		t.Fatal(err)
	}
	if err := c.AddToMixAnyway(mix.ID, []media.Track{e}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{b.ID, d.ID, e.ID} {
		if a.kind(id) != downloads.Waiting {
			t.Errorf("the song %s added to the mix is %v, not waiting", id, a.kind(id))
		}
	}
	if a.kind(file.ID) != downloads.None {
		t.Error("a song on this computer downloads with the mix")
	}
	if _, err := c.AddToMix(other.ID, []media.Track{ytTrack("zzzzzzzzzzz")}); err != nil || a.kind("yt:zzzzzzzzzzz") != downloads.None {
		t.Errorf("a song added to a mix not downloaded is %v: %v", a.kind("yt:zzzzzzzzzzz"), err)
	}

	// Taking a song out of the mix, or its download out, keeps the rule: a
	// song whose download was removed isn't downloaded again.
	a.downloads.Remove(b.ID)
	if _, err := c.AddToMix(mix.ID, []media.Track{ytTrack("ccccccccccc")}); err != nil {
		t.Fatal(err)
	}
	if a.kind(b.ID) != downloads.None || a.kind("yt:ccccccccccc") != downloads.Waiting {
		t.Errorf("after a removal, b is %v and c %v", a.kind(b.ID), a.kind("yt:ccccccccccc"))
	}
}
