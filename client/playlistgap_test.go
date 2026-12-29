package main

import (
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func TestGapText(t *testing.T) {
	for _, c := range []struct {
		left   media.Unplayable
		hidden []hiddenBy
		want   string
	}{
		{media.Unplayable{}, nil, ""},
		{media.Unplayable{Local: 30}, nil, "30 of this playlist's items can't play here: 30 local files."},
		{media.Unplayable{Local: 1, Episodes: 2, Gone: 3}, nil, "6 of this playlist's items can't play here: 1 local file, 2 episodes and 3 removed or unavailable items."},
		{media.Unplayable{}, []hiddenBy{{"Hide explicit content", 1}}, "1 hidden by “Hide explicit content” in Settings."},
		{media.Unplayable{Episodes: 1}, []hiddenBy{{"Hide explicit content", 4}, {"Hide music videos", 96}},
			"1 of this playlist's items can't play here: 1 episode. 4 hidden by “Hide explicit content” in Settings. 96 hidden by “Hide music videos” in Settings."},
	} {
		if got := gapText("playlist", c.left, c.hidden); got != c.want {
			t.Errorf("gapText(%+v, %v) = %q, want %q", c.left, c.hidden, got, c.want)
		}
	}
}

// TestPlaylistSaysWhatItLeavesOut tells, once a playlist is read, why its
// count is above its rows, and says nothing while it loads.
func TestPlaylistSaysWhatItLeavesOut(t *testing.T) {
	s := newTestShell(t)
	key := "playlist:" + longPlaylistID
	f := slowReading(t, s, key)
	head := longHead(longPlaylistID)
	head.value.Unplayable = media.Unplayable{Local: 2}
	s.loads[key] = head
	tt := tester(t, s)
	show(s, tt, playlistPath(longPlaylistID))
	if tt.HasText("can't play here") {
		t.Errorf("the line shows while the tracks load: %q", tt.Texts())
	}
	f.page(t, s, tt)
	f.page(t, s, tt)
	if !tt.HasText("2 of this playlist's items can't play here: 2 local files.") {
		t.Errorf("the read playlist shows %q", tt.Texts())
	}
}

// TestPlaylistSaysWhatSettingsHide counts the explicit songs that Hide
// explicit content leaves out of another's playlist, under their own
// name, and not those of a playlist that lists them dimmed.
func TestPlaylistSaysWhatSettingsHide(t *testing.T) {
	s := newTestShell(t)
	other := media.Playlist{ID: "yt:PLgaps", Source: media.SourceYouTube, Title: "Gull Mix", Owner: "YouTube Music",
		Tracks: []media.Track{saltWind, paperBoats, saltSpray, lowWater}}
	s.loads["playlist:"+other.ID] = &loaded[media.Playlist]{done: true, value: other}
	hidingExplicit(t, s)
	tt := testerOf(t, s, 1280, 1200)
	show(s, tt, playlistPath(other.ID))
	until(t, s, tt, "the playlist", func() bool { return showsExactly(tt, "Low Water") })
	hidden := len(other.Tracks) - len(media.WithoutExplicit(other.Tracks))
	if want := locales.PlaylistGapHiddenBy(hidden, locales.ExplicitHideTitle()); hidden < 2 || !tt.HasText(want) {
		t.Errorf("want %q, the page shows %q", want, tt.Texts())
	}
}

// TestPlaylistSaysWhichSettingHides names the setting that leaves out what isn't
// explicit, and counts by each: a chart of music videos, with Hide music videos
// on and Hide explicit content off, called them explicit songs (#1761).
func TestPlaylistSaysWhichSettingHides(t *testing.T) {
	s := newTestShellOf(t, labelsKnown("aiLabeled01"))
	video := func(id string) media.Track {
		v := testTrack("yt:"+id, "Video "+id, "Someone", "", media.SourceYouTube)
		v.Video, v.VideoType = true, media.VideoOfficial
		return v
	}
	chart := media.Playlist{ID: "yt:PLchart", Source: media.SourceYouTube, Title: "Daily Top Music Videos", Owner: "YouTube Music",
		Tracks: []media.Track{video("a"), video("b"), video("c"), saltWind, lowWater, madeByMachine}}
	s.loads["playlist:"+chart.ID] = &loaded[media.Playlist]{done: true, value: chart}
	hide := func(videos, explicit bool) {
		s.setPref(func(st *settings.Settings) { st.HideMusicVideos, st.HideExplicit = videos, explicit })
		s.save()
	}
	hide(true, false)
	tt := testerOf(t, s, 1280, 1200)
	show(s, tt, playlistPath(chart.ID))
	says := func(want ...string) {
		t.Helper()
		redraw(s)
		tt.Frame()
		got := ""
		for _, text := range tt.Texts() {
			if strings.Contains(text, "in Settings.") {
				got = text
			}
		}
		if got != strings.Join(want, " ") {
			t.Errorf("the page says %q, want %q", got, want)
		}
	}
	videos := locales.PlaylistGapHiddenBy(3, locales.VideosHideTitle())
	says(videos)
	kept := s.loads["playlist:"+chart.ID+" shown"].(*shownList)
	kept.why[media.HideMusicVideos.Name] = 4 // so are they, if counted once
	says(locales.PlaylistGapHiddenBy(4, locales.VideosHideTitle()))
	kept.why = nil
	if tt.HasText("explicit") {
		t.Errorf("it calls them explicit: %q", tt.Texts())
	}
	hide(true, true)
	says(locales.PlaylistGapHiddenBy(1, locales.ExplicitHideTitle()), videos)
	hide(false, false)
	says()
	ai := func(on bool) { s.setPref(func(st *settings.Settings) { st.SkipAI = on }); s.save() }
	ai(true)
	says(locales.PlaylistGapHiddenBy(1, locales.SkipAITitle()))
	ai(false)

	// The songs are theirs, but none of the videos.
	if _, err := s.svc.Collection.SetArtistBlocked(media.Artist{ID: gullArtists[0].ID, Name: gullArtists[0].Name, Source: media.SourceYouTube}, true); err != nil {
		t.Fatal(err)
	}
	says(locales.PlaylistGapHiddenBy(3, locales.BlockedTitle()))
}
