package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

const noWebKit = "Showing music videos needs WebKitGTK"

// webViewAsks counts the asks for the web view, which load it on Linux and
// answer problem, while a look for it without loading answers missing.
func webViewAsks(t *testing.T, missing, problem string) *int {
	t.Helper()
	wasProblem, wasMissing := webViewProblem, webViewMissing
	t.Cleanup(func() { webViewProblem, webViewMissing = wasProblem, wasMissing })
	asks := 0
	webViewProblem = func(*shell) string { asks++; return problem }
	webViewMissing = func(*shell) string { return missing }
	return &asks
}

// videoSwitches are the switches of the settings that show videos, by the
// page they are on.
var videoSwitches = map[string][]func() string{
	"/settings/playback": {locales.VideosShow, locales.VideosSongs},
	"/settings/desktop":  {locales.DesktopSettingsMiniVideoTitle},
}

// TestVideoRowsLoadNoWebView opens the settings that show videos, and
// searches for them, with the videos off: the web view isn't asked for, which
// would load WebKitGTK on Linux. Where it is missing each row says so and
// stays off (#1927).
func TestVideoRowsLoadNoWebView(t *testing.T) {
	for _, missing := range []string{"", noWebKit} {
		asks := webViewAsks(t, missing, missing)
		s := newTestShell(t)
		tt := testerOf(t, s, 1280, 6000)
		check := func(where string, titles []func() string) {
			t.Helper()
			for _, title := range titles {
				a, ok := tt.AccessByRole(ui.RoleSwitch, title())
				// The mini player's video waits for the music videos' switch.
				off := missing != "" || title() == locales.DesktopSettingsMiniVideoTitle()
				if !ok || a.Checked || a.Disabled != off {
					t.Errorf("%s, missing %q: the switch of %q is %+v (%v)", where, missing, title(), a, ok)
				}
			}
			if got := tt.HasText(noWebKit); got != (missing != "") {
				t.Errorf("%s, missing %q: says that it is missing: %v", where, missing, got)
			}
		}
		for page, titles := range videoSwitches {
			show(s, tt, page)
			check(page, titles)
			for _, title := range titles {
				show(s, tt, page+"?q="+title())
				check("searching "+page, []func() string{title})
			}
		}
		if *asks != 0 {
			t.Errorf("missing %q: the web view was asked for %d times", missing, *asks)
		}
	}
}

// TestVideoSwitchAsks turns on each of the switches that show videos, in a
// window of its own: the web view is asked for once. Where it doesn't load
// after all, the switch stays off, its row says why, and the setting wasn't
// saved on meanwhile, which would change what plays (#1927).
func TestVideoSwitchAsks(t *testing.T) {
	for _, c := range []struct {
		page, title string
		field       func(*settings.Settings) *bool
	}{
		{"/settings/playback", locales.VideosShow(), func(st *settings.Settings) *bool { return &st.MusicVideos }},
		{"/settings/playback", locales.VideosSongs(), func(st *settings.Settings) *bool { return &st.SongVideos }},
		{"/settings/desktop", locales.DesktopSettingsMiniVideoTitle(), func(st *settings.Settings) *bool { return &st.MiniVideo }},
	} {
		for _, problem := range []string{"", noWebKit} {
			asks := webViewAsks(t, "", problem)
			s := newTestShell(t)
			tt := testerOf(t, s, 1280, 6000)
			if c.page == "/settings/desktop" {
				// The mini player's video waits for the music videos' switch.
				s.setPref(func(st *settings.Settings) { st.MusicVideos = true })
			}
			show(s, tt, c.page)
			if *asks != 0 {
				t.Errorf("%s: the web view was asked for before the press", c.title)
			}
			ask := webViewProblem
			webViewProblem = func(s *shell) string {
				if set := s.svc.Preferences.Get(); *c.field(&set) {
					t.Errorf("%s: saved on before the web view was asked for", c.title)
				}
				return ask(s)
			}
			clickRole(t, s, tt, ui.RoleSwitch, c.title)
			a, _ := tt.AccessByRole(ui.RoleSwitch, c.title)
			set, works := s.svc.Preferences.Get(), problem == ""
			if a.Checked != works || a.Disabled == works || tt.HasText(noWebKit) == works || *c.field(&set) != works {
				t.Errorf("%s, with the problem %q: the switch is %+v, saved %v, says why %v", c.title, problem, a, *c.field(&set), tt.HasText(noWebKit))
			}
			if *asks != 1 {
				t.Errorf("%s, with the problem %q: the web view was asked for %d times", c.title, problem, *asks)
			}
		}
	}
}

// TestVideoButtonLoadsNoWebView shows the button of a music video with the
// videos off: pressing it asks for the web view, showing it doesn't (#1927).
func TestVideoButtonLoadsNoWebView(t *testing.T) {
	asks := webViewAsks(t, "", "")
	track := musicVideo()
	track.VideoType = media.VideoUser
	s, tt, _, _ := videoShell(t, track)
	showCover(s, tt)
	s.video.checked = false // as a window that never showed a picture
	*asks = 0
	show(s, tt, "/")
	show(s, tt, "/now-playing")
	if _, ok := tt.Find("Show the video"); !ok || *asks != 0 {
		t.Fatalf("the button shows: %v; the web view was asked for %d times", ok, *asks)
	}
	click(t, s, tt, "Show the video")
	if *asks != 1 || !s.svc.Preferences.Get().MusicVideos {
		t.Errorf("pressed, the web view was asked for %d times, the videos are on: %v", *asks, s.svc.Preferences.Get().MusicVideos)
	}

	// One that doesn't load leaves the videos off, and says why.
	webViewAsks(t, "", noWebKit)
	s, tt, _, _ = videoShell(t, track)
	showCover(s, tt)
	s.video.checked = false
	show(s, tt, "/")
	show(s, tt, "/now-playing")
	click(t, s, tt, "Show the video")
	tt.Frame()
	if _, ok := tt.Find("Show the video"); ok || s.svc.Preferences.Get().MusicVideos || !tt.HasText(noWebKit) {
		t.Errorf("with a web view that doesn't load: the button shows %v, the videos are on %v, says why %v", ok, s.svc.Preferences.Get().MusicVideos, tt.HasText(noWebKit))
	}
}
