package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// searchScreen opens Search with nothing to search, w by h, after the
// searches searched, the moods and genres of YouTube Music loaded.
func searchScreen(t *testing.T, w, h int, searched ...string) (*shell, *ui.Tester) {
	t.Helper()
	s := newTestShell(t)
	s.loads["moods"] = &loaded[[]youtube.MoodGroup]{done: true, value: []youtube.MoodGroup{
		{Title: "Moods and moments", Moods: []youtube.Mood{{Title: "Slow mornings", Params: "slow"}, {Title: "Night drive", Params: "night"}}},
		{Title: "Genres", Moods: []youtube.Mood{{Title: "Shoegaze", Params: "gaze"}}},
	}}
	// No service answers a search here, which then wouldn't be kept.
	s.setPref(func(st *settings.Settings) { st.YouTubeMusicOn = false })
	s.save()
	for _, q := range searched {
		if _, err := s.svc.Catalog.Search(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	s.setPref(func(st *settings.Settings) { st.YouTubeMusicOn = true })
	s.save()
	tt := testerOf(t, s, w, h)
	show(s, tt, "/search")
	settle(tt)
	return s, tt
}

// TestPhoneSearchScreen shows on a phone the recent searches right under
// the search box, then what there is to browse, without the banner that
// invited a search the box over it invites (#1233); a computer's page
// keeps it.
func TestPhoneSearchScreen(t *testing.T) {
	banner := []string{locales.SearchFindAnything(), locales.SearchIntro(), locales.SearchStartTyping()}
	s, tt := searchScreen(t, 390, 844, "low tide", "paper lanterns")
	for _, text := range banner {
		if tt.HasText(text) || tt.HasText(s.lk.words(text)) {
			t.Errorf("a phone's Search shows %q", text)
		}
	}
	// One under the other, all of them over the player bar and the tabs.
	box, _ := tt.Find(locales.TopbarSearch())
	foot := box.Y + box.H
	for _, text := range []string{locales.SearchRecent(), "low tide", locales.ExploreTitle(), locales.ExploreTabCharts(), "Moods and moments", "Night drive"} {
		r, ok := tt.Find(s.lk.words(text))
		if !ok || r.Y < foot || r.Y+r.H > 844-phoneBar-tabBarHeight() {
			t.Fatalf("%q is at %+v, %v, not under %v: %q", text, r, ok, foot, tt.Texts())
		}
		foot = r.Y + r.H
	}
	if r, _ := tt.Find(s.lk.words(locales.SearchRecent())); r.Y-box.Y-box.H > 40 {
		t.Errorf("Recent is at %v, far under the search box at %v", r, box)
	}
	recent, _ := tt.Find(s.lk.words(locales.SearchRecent()))
	if r, _ := tt.Find(locales.SearchClearRecent()); r.H < 40 || r.W < 40 || r.X < recent.X+recent.W-1 || r.Y > recent.Y+recent.H || r.Y+r.H < recent.Y {
		t.Errorf("clear is at %v, small for a finger or not beside Recent at %v", r, recent)
	}

	tapOn(t, s, tt, locales.ExploreMoodPlaylists("Night drive"))
	if got := s.router.Path(); got != moodPath("night") || s.phone.tab.Peek() != 1 {
		t.Errorf("a mood opens %q, in the tab %d", got, s.phone.tab.Peek())
	}
	show(s, tt, "/search")
	settle(tt)
	tapOn(t, s, tt, locales.ExploreTabCharts())
	if got := s.router.Path(); got != "/explore/charts" || s.phone.tab.Peek() != 1 {
		t.Errorf("Charts opens %q, in the tab %d", got, s.phone.tab.Peek())
	}
	show(s, tt, morePath)
	tapOn(t, s, tt, s.lk.words(locales.ExploreTitle()))
	if got := s.router.Path(); got != "/explore" || s.phone.tab.Peek() != 3 {
		t.Errorf("More's Explore opens %q, in the tab %d", got, s.phone.tab.Peek())
	}
	show(s, tt, "/search")
	settle(tt)
	tapOn(t, s, tt, locales.SearchClearRecent())
	settle(tt)
	if got := s.svc.Collection.Searches(); len(got) != 0 || tt.HasText(s.lk.words(locales.SearchRecent())) || !tt.HasText("night drive") {
		t.Errorf("cleared, Search has %q, and shows %q", got, tt.Texts())
	}

	s, tt = searchScreen(t, 1280, 820, "low tide")
	for _, text := range append(banner, locales.SearchRecent(), "low tide") {
		if !tt.HasText(text) && !tt.HasText(s.lk.words(text)) {
			t.Errorf("a computer's Search has no %q: %q", text, tt.Texts())
		}
	}
}

// TestPhoneSearchWithoutYouTube offers nothing of YouTube Music on a
// phone's Search while it's turned off (#951), and asks it for nothing:
// the recent searches show alone, or, with none, what Search does.
func TestPhoneSearchWithoutYouTube(t *testing.T) {
	s, tt := searchScreen(t, 390, 844, "low tide")
	s.setPref(func(st *settings.Settings) { st.YouTubeMusicOn = false })
	s.save()
	delete(s.loads, "moods")
	drain(s)
	settle(tt)
	if s.loads["moods"] != nil {
		t.Error("without YouTube Music, Search asks for the moods")
	}
	if texts := tt.Texts(); !slices.Contains(texts, "low tide") || slices.Contains(texts, "night drive") || slices.Contains(texts, locales.ExploreTabCharts()) {
		t.Errorf("without YouTube Music, Search shows %q", texts)
	}
	tapOn(t, s, tt, locales.SearchClearRecent())
	settle(tt)
	if !tt.HasText(s.lk.words(locales.SearchStartTyping())) {
		t.Errorf("with nothing to show, Search shows %q", tt.Texts())
	}
}

// TestPhoneSearchAsksAgain asks for moods that couldn't load again as
// Search opens again, rather than show the error until Try again.
func TestPhoneSearchAsksAgain(t *testing.T) {
	s, tt := searchScreen(t, 390, 844, "low tide")
	failed := &loaded[[]youtube.MoodGroup]{done: true, err: errors.New("no network")}
	s.loads["moods"] = failed
	show(s, tt, "/library")
	if s.loads["moods"] != failed {
		t.Fatal("Library asks for the moods")
	}
	show(s, tt, "/search")
	if s.loads["moods"] == nil || s.loads["moods"] == failed {
		t.Error("Search opened again doesn't ask for the moods again")
	}
}

// TestPhoneSearchLongAndRTL keeps a very long search in the window, and
// clear's word at the page's margin from right to left.
func TestPhoneSearchLongAndRTL(t *testing.T) {
	long := strings.Repeat("paper lanterns over the harbour ", 8)
	s, _ := searchScreen(t, 390, 844, long)
	tt := rtlTester(t, s, 390, 844, ui.RightToLeft)
	show(s, tt, "/search")
	settle(tt)
	if r, ok := tt.Find(strings.TrimSpace(long)); !ok || r.X < 0 || r.X+r.W > 390 {
		t.Errorf("a long search is at %v, %v, out of the window", r, ok)
	}
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleText && a.Name == locales.SearchClearRecent() && a.Bounds.X > 17 {
			t.Errorf("clear's word is at %v, not at the margin", a.Bounds)
		}
	}
}
