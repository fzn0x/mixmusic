package media

import (
	"slices"
	"testing"
)

// TestHiddenVideo hides YouTube Music's music videos, official or
// uploaded, and those kept before their kind was read, but not its songs,
// its podcasts' episodes, Spotify's tracks or files.
func TestHiddenVideo(t *testing.T) {
	for _, c := range []struct {
		track Track
		want  bool
	}{
		{Track{Source: SourceYouTube, Video: true, VideoType: VideoOfficial}, true},
		{Track{Source: SourceYouTube, Video: true, VideoType: VideoUser}, true},
		{Track{Source: SourceYouTube, Video: true}, true},
		{Track{Source: SourceYouTube}, false},
		{Track{Source: SourceYouTube, Video: true, VideoType: "MUSIC_VIDEO_TYPE_PODCAST_EPISODE"}, false},
		{Track{Source: SourceYouTube, Video: true, Episode: &Episode{}}, false},
		{Track{Source: SourceSpotify, Video: true}, false},
		{Track{Source: SourceFile, Video: true}, false},
	} {
		if got := c.track.HiddenVideo(); got != c.want {
			t.Errorf("%+v: HiddenVideo = %v", c.track, got)
		}
	}
}

// TestShorts tells YouTube Music's playlists of Shorts by their ID.
func TestShorts(t *testing.T) {
	for _, c := range []struct {
		p    Playlist
		want bool
	}{
		{Playlist{ID: "yt:SSmz3ozXPLv0Q", Source: SourceYouTube}, true},
		{Playlist{ID: "yt:PLSSorted", Source: SourceYouTube}, false},
		{Playlist{ID: "yt:RDCLAKSS", Source: SourceYouTube}, false},
		{Playlist{ID: "sp:SS12", Source: SourceSpotify}, false},
	} {
		if got := c.p.Shorts(); got != c.want {
			t.Errorf("%s: Shorts = %v", c.p.ID, got)
		}
	}
}

// TestFilter leaves out of each kind of list what any of its reasons
// hides, tells why it hides a track by the first reason that does, and
// keeps a list it hides nothing of as it is.
func TestFilter(t *testing.T) {
	song := Track{ID: "yt:song", Source: SourceYouTube}
	loud := Track{ID: "yt:loud", Source: SourceYouTube, Explicit: true}
	video := Track{ID: "yt:video", Source: SourceYouTube, Video: true, VideoType: VideoOfficial}
	loudVideo := Track{ID: "yt:loudvideo", Source: SourceYouTube, Video: true, VideoType: VideoUser, Explicit: true}
	tracks := []Track{song, loud, video, loudVideo}
	shorts := Playlist{ID: "yt:SSshorts", Source: SourceYouTube}
	mix := Playlist{ID: "yt:RDmix", Source: SourceYouTube}
	album := Album{ID: "yt:album"}
	loudAlbum := Album{ID: "yt:loudalbum", Explicit: true}

	var none Filter
	if none.Hides() || none.Track(loud) || &none.Tracks(tracks)[0] != &tracks[0] {
		t.Error("the zero filter hides something")
	}
	f := Hiding(HideExplicit).With(HideMusicVideos, HideShortsPlaylists)
	if !f.Hides() || !f.HidesFor("music video") || none.HidesFor("explicit") {
		t.Error("the filter doesn't tell its reasons")
	}
	if !f.Same(Hiding(HideExplicit, HideMusicVideos, HideShortsPlaylists)) || f.Same(none) || f.Same(Hiding(HideExplicit)) {
		t.Error("Same tells wrong")
	}
	for _, c := range []struct {
		track Track
		why   string
	}{{song, ""}, {loud, "explicit"}, {video, "music video"}, {loudVideo, "explicit"}} {
		if got := f.Why(c.track); got != c.why {
			t.Errorf("Why(%s) = %q, want %q", c.track.ID, got, c.why)
		}
	}
	if got := idsOf(Hiding(HideMusicVideos).Tracks(tracks)); !slices.Equal(got, []string{"yt:song", "yt:loud"}) {
		t.Errorf("music videos hidden, kept %v", got)
	}
	items := []Item{{Kind: ItemTrack, Track: &video}, {Kind: ItemPlaylist, Playlist: &shorts}, {Kind: ItemPlaylist, Playlist: &mix},
		{Kind: ItemAlbum, Album: &loudAlbum}, {Kind: ItemAlbum, Album: &album}}
	if got := f.Items(items); len(got) != 2 || got[0].Playlist != &mix || got[1].Album != &album {
		t.Errorf("items kept: %+v", got)
	}
	r := f.Results(SearchResults{Tracks: tracks, Videos: []Track{video, song}, Albums: []Album{loudAlbum, album},
		Playlists: []Playlist{shorts, mix}})
	if len(r.Tracks) != 1 || len(r.Videos) != 1 || len(r.Albums) != 1 || len(r.Playlists) != 1 || r.Playlists[0].ID != mix.ID {
		t.Errorf("search kept %+v", r)
	}
	a := f.Artist(Artist{TopTracks: tracks, Albums: []Album{album, loudAlbum}, Singles: []Album{loudAlbum}})
	if len(a.TopTracks) != 1 || len(a.Albums) != 1 || len(a.Singles) != 0 {
		t.Errorf("artist kept %+v", a)
	}
	if got := f.Of(Playlist{Source: SourceYouTube}, tracks); len(got) != 1 {
		t.Errorf("another's playlist kept %v", idsOf(got))
	}
	for _, own := range []Playlist{{Source: SourceLocal}, {Source: SourceYouTube, Editable: true}} {
		if got := f.Of(own, tracks); len(got) != len(tracks) {
			t.Errorf("the user's own %+v kept %v", own, idsOf(got))
		}
	}
}

// TestHideMadeWithAI hides the tracks its test says are labeled, by the
// reason's name, and leaves albums and playlists alone: it composes with
// the other reasons as one more, which Same tells apart.
func TestHideMadeWithAI(t *testing.T) {
	made := Track{ID: "yt:made", Source: SourceYouTube}
	song := Track{ID: "yt:song", Source: SourceYouTube}
	loud := Track{ID: "yt:loud", Source: SourceYouTube, Explicit: true}
	labeled := func(t Track) bool { return t.ID == "yt:made" }
	f := Hiding(HideExplicit).With(HideMadeWithAI(labeled))
	if got := f.Why(made); got != MadeWithAIName {
		t.Errorf("Why(made) = %q", got)
	}
	if got := f.Why(loud); got != HideExplicit.Name {
		t.Errorf("Why(loud) = %q", got)
	}
	if got := f.Tracks([]Track{made, song, loud}); len(got) != 1 || got[0].ID != song.ID {
		t.Errorf("Tracks = %v", got)
	}
	if f.Album(Album{ID: "yt:a"}) || f.Playlist(Playlist{ID: "yt:p"}) {
		t.Error("it hides an album or a playlist")
	}
	if !f.HidesFor(MadeWithAIName) || f.Same(Hiding(HideExplicit)) || !f.Same(Hiding(HideExplicit, HideMadeWithAI(nil))) {
		t.Error("Same and HidesFor don't tell it apart")
	}
	own := Playlist{ID: "yt:own", Source: SourceYouTube, Editable: true}
	if got := f.Of(own, []Track{made}); len(got) != 1 {
		t.Error("a playlist of the user's own loses a track")
	}
}
