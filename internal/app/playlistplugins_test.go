package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/playlistio"
)

// friendsPlaylist is a playlist someone else made on Spotify, as its page
// shows it: Spotify told its name and count, not its tracks.
var friendsPlaylist = media.Playlist{ID: "sp:0friendsPlaylist000001", Source: media.SourceSpotify, Title: "Sea Songs",
	Owner: "Ola", TrackCount: 5}

// friendsSongs are the songs a plugin reads of friendsPlaylist: a Spotify
// track by its ID, a song YouTube Music has, one it hasn't, and one that
// nothing names.
func friendsSongs() []playlistio.Entry {
	return []playlistio.Entry{
		{Title: "Low Tide", Artists: []string{"Tam Reed"}, Duration: 198 * time.Second, SpotifyID: "0harbourLights00000001"},
		{Title: "Harbour Lights", Artists: []string{"Ola Brine"}, Duration: 215 * time.Second},
		{Title: "Salt Wind", Artists: []string{"Nobody Known"}},
		{Artists: []string{"Nobody Known"}},
	}
}

// TestCopyPlaylist asks the plugins' sources for a playlist someone else
// made, passing over those that can't read it or fail, and imports what
// the first reads: its Spotify tracks without a search, the rest as any
// import finds them, to a new mix named as the playlist, which the same
// playlist copied again adds only its new songs to.
func TestCopyPlaylist(t *testing.T) {
	dir := t.TempDir()
	yt := seaYT()
	a := importApp(t, dir, yt)
	im := (&Collection{a}).Imports()
	ctx := context.Background()
	q := PlaylistQueryOf(friendsPlaylist)
	if q.URL != "https://open.spotify.com/playlist/0friendsPlaylist000001" || q.Title != "Sea Songs" || q.TrackCount != 5 {
		t.Errorf("the query is %+v", q)
	}
	if _, err := im.CopyPlaylist(ctx, q); !errors.Is(err, errPlaylistUnread) || len(im.PlaylistPlugins()) != 0 {
		t.Fatalf("without a plugin: %v, %v", err, im.PlaylistPlugins())
	}

	var asked []PlaylistQuery
	songs := friendsSongs()
	a.AddPlaylistSource(PluginPlaylistSource{Plugin: "other", PluginName: "Other Service", ID: "lists",
		Read: func(context.Context, PlaylistQuery) (PluginPlaylist, error) { return PluginPlaylist{}, ErrNoPlaylist }})
	a.AddPlaylistSource(PluginPlaylistSource{Plugin: "down", PluginName: "Down Reader", ID: "lists",
		Read: func(context.Context, PlaylistQuery) (PluginPlaylist, error) {
			return PluginPlaylist{}, errors.New("its page changed")
		}})
	remove := a.AddPlaylistSource(PluginPlaylistSource{Plugin: "shore", PluginName: "Shore Reader", ID: "spotify",
		Read: func(_ context.Context, q PlaylistQuery) (PluginPlaylist, error) {
			asked = append(asked, q)
			return PluginPlaylist{Songs: songs}, nil
		}})
	// Another source of the same plugin.
	a.AddPlaylistSource(PluginPlaylistSource{Plugin: "shore", PluginName: "Shore Reader", ID: "more",
		Read: func(context.Context, PlaylistQuery) (PluginPlaylist, error) { return PluginPlaylist{}, ErrNoPlaylist }})
	if got := im.PlaylistPlugins(); strings.Join(got, ",") != "Other Service,Down Reader,Shore Reader" {
		t.Errorf("the plugins are %q", got)
	}

	read, err := im.CopyPlaylist(ctx, q)
	want := PlaylistCopy{Title: "Sea Songs", Plugin: "Shore Reader", Read: 3, Total: 5}
	if err != nil || read != want || len(asked) != 1 || asked[0] != q {
		t.Fatalf("copied %+v, %v, asked %+v", read, err, asked)
	}
	st := untilStep(t, im, ImportReview)
	if want := (ImportCounts{Found: 2, Missing: 1, Ticked: 2}); st.Counts != want || st.Read != 3 || st.Of != 5 {
		t.Errorf("counts %+v, read %d of %d", st.Counts, st.Read, st.Of)
	}
	rows := im.Lists()[0].Rows
	if r := rows[0]; r.State != ImportSure || r.Track.ID != "sp:0harbourLights00000001" || r.Track.Title != "Low Tide" {
		t.Errorf("the Spotify track is %+v", r)
	}
	for _, query := range yt.asked() {
		if strings.Contains(query, "Low Tide") {
			t.Errorf("the Spotify track was searched: %q", query)
		}
	}
	res, err := im.Finish(ctx, ImportTarget{})
	if err != nil || len(res.Mixes) != 1 || res.Mixes[0].Title != "Sea Songs" || res.Added != 2 {
		t.Fatalf("finished %+v, %v", res, err)
	}

	// Copied again, with a song more and its title from the plugin, it
	// goes to the same mix; read whole, the review says nothing of what
	// wasn't read.
	songs = append(songs, playlistio.Entry{Title: "Lantern", Artists: []string{"Tam Reed"}, SpotifyID: "0lanternLights00000001"})
	remove()
	a.AddPlaylistSource(PluginPlaylistSource{Plugin: "shore", PluginName: "Shore Reader", ID: "spotify",
		Read: func(context.Context, PlaylistQuery) (PluginPlaylist, error) {
			return PluginPlaylist{Title: "Songs of the Sea", Songs: songs, Total: 4}, nil
		}})
	if read, err = im.CopyPlaylist(ctx, q); err != nil || read.Title != "Songs of the Sea" || read.Read != 4 || read.Total != 4 {
		t.Fatalf("copied again %+v, %v", read, err)
	}
	if st := untilStep(t, im, ImportReview); st.Read != 0 || st.Of != 0 {
		t.Errorf("read whole, the import says %d of %d", st.Read, st.Of)
	}
	again, err := im.Finish(ctx, ImportTarget{})
	if err != nil || len(again.Mixes) != 1 || again.Mixes[0].ID != res.Mixes[0].ID || again.Added != 1 {
		t.Errorf("finished again %+v, %v", again, err)
	}
}

// TestCopyPlaylistFails says why a playlist wasn't copied: the first
// failure of a plugin, named, one that took too long, or no songs read.
func TestCopyPlaylistFails(t *testing.T) {
	a := importApp(t, t.TempDir(), seaYT())
	im := (&Collection{a}).Imports()
	ctx := context.Background()
	q := PlaylistQueryOf(friendsPlaylist)
	remove := a.AddPlaylistSource(PluginPlaylistSource{Plugin: "down", PluginName: "Down Reader", ID: "lists",
		Read: func(context.Context, PlaylistQuery) (PluginPlaylist, error) {
			return PluginPlaylist{}, errors.New("its page changed")
		}})
	_, err := im.CopyPlaylist(ctx, q)
	if err == nil || ErrorWords(err) != "Down Reader couldn't read it: its page changed" {
		t.Errorf("a plugin that fails: %v, said %q", err, ErrorWords(err))
	}
	remove()

	defer func(wait time.Duration) { pluginPlaylistWait = wait }(pluginPlaylistWait)
	pluginPlaylistWait = 20 * time.Millisecond
	remove = a.AddPlaylistSource(PluginPlaylistSource{Plugin: "slow", PluginName: "Slow Reader", ID: "lists",
		Read: func(ctx context.Context, _ PlaylistQuery) (PluginPlaylist, error) {
			<-ctx.Done()
			return PluginPlaylist{}, ctx.Err()
		}})
	if _, err := im.CopyPlaylist(ctx, q); err == nil || !strings.Contains(ErrorWords(err), "Slow Reader couldn't read it: no answer in") {
		t.Errorf("a plugin that takes too long: %v", err)
	}
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := im.CopyPlaylist(gone, q); !errors.Is(err, context.Canceled) {
		t.Errorf("given up: %v", err)
	}
	remove()

	a.AddPlaylistSource(PluginPlaylistSource{Plugin: "empty", PluginName: "Empty Reader", ID: "lists",
		Read: func(context.Context, PlaylistQuery) (PluginPlaylist, error) {
			return PluginPlaylist{Songs: []playlistio.Entry{{Album: "Nothing"}}}, nil
		}})
	if _, err := im.CopyPlaylist(ctx, q); !errors.Is(err, playlistio.ErrNoEntries) {
		t.Errorf("no songs read: %v", err)
	}
	if st := im.Status(); st.Step != ImportNone {
		t.Errorf("a copy that failed left the import at %q", st.Step)
	}
}
