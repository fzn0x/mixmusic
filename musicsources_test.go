package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
)

// seasideSource is a plugin's source of music of the tests, which finds a
// song and an album for any search but "broken".
func seasideSource() app.PluginMusicSource {
	source := media.PluginSource("seaside", "archive")
	return app.PluginMusicSource{Plugin: "seaside", PluginName: "Seaside", ID: "archive", Name: "Archive",
		Icon: `<svg viewBox="0 0 24 24"><path d="M2 12h20"/></svg>`,
		Search: func(_ context.Context, q string) (media.SearchResults, error) {
			if q == "broken" {
				return media.SearchResults{}, errors.New("the service answered 401")
			}
			return media.SearchResults{
				Tracks: []media.Track{{ID: media.ID(source, "t1"), Source: source, Title: "Low Tide", Artists: []media.Ref{{Name: "Tam Reed"}}}},
				Albums: []media.Album{{ID: media.ID(source, "al1"), Source: source, Title: "Harbour"}},
			}, nil
		},
		Album: func(context.Context, string) (media.Album, error) { return media.Album{}, nil },
	}
}

// TestMusicSourceSearch finds a plugin's source's songs and albums in a
// section of their own, with All music chosen, titled with its name; one
// that fails says why, naming it and its plugin.
func TestMusicSourceSearch(t *testing.T) {
	s := newTestShell(t)
	s.a.AddMusicSource(seasideSource())
	s.loads["search:tide"] = &loaded[app.SearchResponse]{done: true}
	s.loads["search:broken"] = &loaded[app.SearchResponse]{done: true}
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, searchPath("tide"))
	until(t, s, tt, "the source's section", func() bool { return tt.HasText("Low Tide") })
	if !hasAll(t, tt, "Low Tide", "Harbour") || !strings.Contains(strings.ToLower(strings.Join(tt.Texts(), " ")), "archive") {
		t.Errorf("the search: %q", tt.Texts())
	}
	show(s, tt, searchPath("broken"))
	until(t, s, tt, "the source's failure", func() bool {
		return tt.HasText("Archive (Seaside) couldn't answer: the service answered 401")
	})
}

// TestTrackInfoOfAPluginTrack names a plugin's source and its plugin, and
// tells the stream it gave.
func TestTrackInfoOfAPluginTrack(t *testing.T) {
	s := newTestShell(t)
	withTrackInfo(t, app.TrackInfo{Plays: app.PlaysEngine, Plugin: &app.TrackPlugin{Source: "Archive", Plugin: "Seaside", Found: true,
		Format: "flac", Bitrate: 900, SampleRate: 44100}})
	tt := tester(t, s)
	source := media.PluginSource("seaside", "archive")
	s.showTrackInfo(media.Track{ID: media.ID(source, "t1"), Source: source, Title: "Low Tide", DurationMs: 198000})
	until(t, s, tt, "the dialog", func() bool { return tt.HasText("Archive (Seaside)") })
	if !hasAll(t, tt, "FLAC", "900 kbit/s", "44.1 kHz") {
		t.Fatalf("the dialog shows %q", tt.Texts())
	}
}

// TestMusicSourceName names a plugin's source as its plugin does while it
// runs, else after its plugin.
func TestMusicSourceName(t *testing.T) {
	s := newTestShell(t)
	source := media.PluginSource("seaside", "archive")
	pluginHost(s.a, s.p)
	if got := sourceName(source); got != "seaside" {
		t.Errorf("the source of a plugin that doesn't run is named %q", got)
	}
	remove := s.a.AddMusicSource(seasideSource())
	defer remove()
	if got := sourceName(source); got != "Archive" {
		t.Errorf("the source is named %q", got)
	}
}

// TestMusicSourceArtistPlays gives the page of an artist of a plugin's
// source Play and Shuffle of all their songs, album after album, as a
// music server's artist has.
func TestMusicSourceArtistPlays(t *testing.T) {
	s := newTestShell(t)
	source := media.PluginSource("seaside", "archive")
	artist := media.Artist{ID: media.ID(source, "ar1"), Source: source, Name: "Tam Reed", TopTracks: testTracks[:2],
		Albums: []media.Album{{ID: media.ID(source, "al1"), Source: source, Title: "Harbour"}}}
	s.loads["artist:"+artist.ID] = &loaded[media.Artist]{done: true, value: artist}
	tt := tester(t, s)
	show(s, tt, artistPath(artist.ID))
	if tt.HasText("play top songs") || !tt.HasText("shuffle") {
		t.Errorf("the artist's page: %q", tt.Texts())
	}
}
