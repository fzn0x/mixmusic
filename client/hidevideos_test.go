package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The videos and playlists here are made up: harbourVideo is an official
// music video, and shortsList a playlist of YouTube Shorts.
var (
	harbourVideo = media.Track{ID: "yt:harbourvid", Source: media.SourceYouTube, Title: "Harbour Lights (Official Video)",
		Artists: gullArtists, DurationMs: 200000, Video: true, VideoType: media.VideoOfficial}
	shortsList = media.Playlist{ID: "yt:SSharbour", Source: media.SourceYouTube, Title: "Harbour Shorts"}
	quayList   = media.Playlist{ID: "yt:PLquay", Source: media.SourceYouTube, Title: "Quay Songs"}
)

// hidingVideos has the window hide music videos and the playlists of
// Shorts, as the switches do, and the player, as the app tells it.
func hidingVideos(t *testing.T, s *shell) {
	t.Helper()
	s.setPref(func(st *settings.Settings) { st.HideMusicVideos, st.HideShortsPlaylists = true, true })
	s.save()
	if got := s.svc.Preferences.Get(); !got.HideMusicVideos || !got.HideShortsPlaylists {
		t.Fatal("hiding music videos and Shorts playlists wasn't saved")
	}
	s.p.SettingsChanged(s.svc.Preferences.Get())
}

// TestHideVideosLists leaves the music videos out of what a search found
// and of Home's shelves, and the playlists of Shorts too; turned off, they
// come back without a reload.
func TestHideVideosLists(t *testing.T) {
	s := newTestShell(t)
	s.loads["search:harbour"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{YouTube: media.SearchResults{
		Tracks: []media.Track{paperBoats}, Videos: []media.Track{harbourVideo, pierVideo},
		Playlists: []media.Playlist{shortsList, quayList}}}}
	tt := testerOf(t, s, 1280, 2400)
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{
		{Title: "Quick picks", Source: media.SourceYouTube, Items: []media.Item{
			{Kind: media.ItemTrack, Track: &harbourVideo}, {Kind: media.ItemTrack, Track: &lowWater}}},
		{Title: "Shorts to watch", Source: media.SourceYouTube, Items: []media.Item{{Kind: media.ItemPlaylist, Playlist: &shortsList}}},
	}}
	show(s, tt, searchPath("harbour"))
	for _, title := range []string{"Harbour Lights (Official Video)", "Harbour Shorts", "Quay Songs"} {
		if !showsExactly(tt, title) {
			t.Fatalf("not hiding, the search lacks %q: %q", title, tt.Texts())
		}
	}

	hidingVideos(t, s)
	show(s, tt, searchPath("harbour"))
	for _, hidden := range []string{"Harbour Lights (Official Video)", "A Walk on the Pier", "Harbour Shorts"} {
		if showsExactly(tt, hidden) {
			t.Errorf("hiding, the search shows %q", hidden)
		}
	}
	if !showsExactly(tt, "Paper Boats") || !showsExactly(tt, "Quay Songs") {
		t.Errorf("hiding, the search lacks its songs and playlists: %q", tt.Texts())
	}
	show(s, tt, "/")
	until(t, s, tt, "Home's shelves", func() bool { return tt.HasText("Quick picks") })
	for _, hidden := range []string{"Harbour Lights (Official Video)", "Shorts to watch", "Harbour Shorts"} {
		if tt.HasText(hidden) {
			t.Errorf("hiding, Home shows %q", hidden)
		}
	}
	if !tt.HasText("Low Water") {
		t.Errorf("hiding, Home lacks Low Water: %q", tt.Texts())
	}

	s.setPref(func(st *settings.Settings) { st.HideMusicVideos, st.HideShortsPlaylists = false, false })
	s.save()
	show(s, tt, "/")
	if !tt.HasText("Harbour Lights (Official Video)") || !tt.HasText("Harbour Shorts") {
		t.Errorf("shown again, Home lacks them: %q", tt.Texts())
	}
}

// TestHideVideosOwnLists lists the music videos of the user's own mix
// dimmed, marked as music videos, and plays one picked; another's playlist
// leaves them out, and the queue marks those it passes over.
func TestHideVideosOwnLists(t *testing.T) {
	s := newTestShell(t)
	mix, err := s.svc.Collection.CreatePlaylist("Harbour", "", []media.Track{harbourVideo, paperBoats, lowWater})
	if err != nil {
		t.Fatal(err)
	}
	other := media.Playlist{ID: "yt:PLquay", Source: media.SourceYouTube, Title: "Quay Mix", Owner: "YouTube Music",
		Tracks: []media.Track{harbourVideo, paperBoats}}
	s.loads["playlist:"+other.ID] = &loaded[media.Playlist]{done: true, value: other}
	hidingVideos(t, s)
	tt := testerOf(t, s, 1280, 1200)

	show(s, tt, playlistPath(mix.ID))
	until(t, s, tt, "the mix", func() bool { return showsExactly(tt, "Paper Boats") })
	if !showsExactly(tt, "Harbour Lights (Official Video)") || textCount(tt, locales.VideosHiddenNote()) != 1 {
		t.Errorf("the mix doesn't mark the music video: %q", tt.Texts())
	}
	click(t, s, tt, "Play Harbour Lights (Official Video)")
	s.settle(t, playingTrack(harbourVideo))
	s.showPanel("queue")
	until(t, s, tt, "the queue", func() bool { return tt.HasText("Low Water") })
	s.p.PlayAll([]media.Track{paperBoats, harbourVideo, lowWater}, false)
	s.settle(t, playingTrack(paperBoats))
	tt.Frame()
	if !tt.HasText(locales.PanelMusicVideo("Ada Field")) {
		t.Errorf("the queue doesn't mark the music video it passes over: %q", tt.Texts())
	}

	click(t, s, tt, "Close up next")
	show(s, tt, playlistPath(other.ID))
	until(t, s, tt, "the playlist", func() bool { return tt.HasText("1 track") })
	if showsExactly(tt, "Harbour Lights (Official Video)") {
		t.Errorf("another's playlist shows the music video: %q", tt.Texts())
	}
}

// TestHideVideosSettings turns on Hide music videos and Hide YouTube
// Shorts playlists in Settings › Playback › Music videos, under Show the
// video of music videos.
func TestHideVideosSettings(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3600)
	show(s, tt, "/settings/playback")
	show := func(label string) ui.Rect {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %s: %q", label, tt.Texts())
		}
		return r
	}
	picture, videos, shorts := show(locales.VideosShow()), show(locales.VideosHideTitle()), show(locales.VideosHideShortsTitle())
	if !(picture.Y < videos.Y && videos.Y < shorts.Y) {
		t.Errorf("the rows come at %v, %v, %v", picture.Y, videos.Y, shorts.Y)
	}
	for _, label := range []string{locales.VideosHideTitle(), locales.VideosHideShortsTitle()} {
		if a, ok := tt.AccessByRole(ui.RoleSwitch, label); !ok || a.Checked {
			t.Fatalf("%s at first: %+v, %v", label, a, ok)
		}
		clickRole(t, s, tt, ui.RoleSwitch, label)
	}
	until(t, s, tt, "both saved", func() bool {
		got := s.svc.Preferences.Get()
		return got.HideMusicVideos && got.HideShortsPlaylists
	})
	// The app tells its player, which passes over music videos then.
	s.p.SettingsChanged(s.svc.Preferences.Get())
	s.p.PlayAll([]media.Track{harbourVideo, paperBoats}, false)
	s.settle(t, playingTrack(paperBoats))
	if q := s.p.State().Queue; len(q) != 2 || q[0].Skip != player.SkipMusicVideo {
		t.Errorf("the queue %+v", q)
	}
}
