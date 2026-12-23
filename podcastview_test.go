package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// TestShownEpisodes lists a show's episodes the newest first, or the
// oldest first, without those played while Hide played is on, and those
// whose title and description hold every word searched (#647).
func TestShownEpisodes(t *testing.T) {
	episodes := slices.Clone(testShow.Episodes)
	episodes[1].Episode = &media.Episode{Show: episodes[1].Episode.Show, Released: "2026-10-26", Description: "Dreams, memory and REM sleep."}
	played := func(t media.Track) bool { return t.ID == "yt:ep3" }
	view := func(oldest bool, query string) *episodeView {
		return &episodeView{oldest: ui.NewSignal(oldest), query: ui.NewSignal(query)}
	}
	for _, c := range []struct {
		view *episodeView
		hide bool
		want []string
	}{
		{view(false, ""), false, []string{"yt:ep1", "yt:ep2", "yt:ep3"}},
		{view(true, ""), false, []string{"yt:ep3", "yt:ep2", "yt:ep1"}},
		{view(false, ""), true, []string{"yt:ep1", "yt:ep2"}},
		{view(false, "sleep"), false, []string{"yt:ep1", "yt:ep2"}},
		{view(false, "REM dream"), false, []string{"yt:ep2"}},
		{view(false, "rem night"), false, []string{}},
		{view(true, "  "), true, []string{"yt:ep2", "yt:ep1"}},
	} {
		var got []string
		for _, e := range shownEpisodes(episodes, c.view, c.hide, played) {
			got = append(got, e.ID)
		}
		if !slices.Equal(got, c.want) && len(got)+len(c.want) > 0 {
			t.Errorf("oldest %v, query %q, hide %v: %v, want %v", c.view.oldest.Peek(), c.view.query.Peek(), c.hide, got, c.want)
		}
	}
	if view(false, "").wantsAll() || !view(true, "").wantsAll() || !view(false, "x").wantsAll() {
		t.Error("only the oldest first and a search read every page")
	}
}

// TestPodcastPageTools turns a show's page round, hides the episodes
// played, remembered across shows, and searches its episodes, whose queue
// still goes on from the show (#647).
func TestPodcastPageTools(t *testing.T) {
	s := newPodcastShell(t)
	all := testShow
	all.More = ""
	s.loads["podcast:"+all.ID] = &loaded[media.Podcast]{done: true, value: all}
	tt := testerOf(t, s, 1280, 1000)
	show(s, tt, podcastPath(all.ID))
	above := func(a, b string) bool {
		ra, oka := tt.Find(a)
		rb, okb := tt.Find(b)
		return oka && okb && ra.Y < rb.Y
	}
	if !above("Sleep and the brain", "Light at night") || !tt.HasText("Newest first") {
		t.Fatalf("the page doesn't list the newest first: %q", tt.Texts())
	}
	click(t, s, tt, "Newest first")
	tt.Frame()
	if !above("Light at night", "Sleep and the brain") || !tt.HasText("Oldest first") {
		t.Errorf("Oldest first doesn't turn the list round: %q", tt.Texts())
	}
	focusOnRole(t, tt, ui.RoleSwitch, "Hide played")
	tt.Key(0, ui.KeySpace)
	drain(s)
	tt.Frame()
	if tt.HasText("Light at night") || !s.svc.Preferences.Get().HidePlayedEpisodes {
		t.Errorf("Hide played shows the episode played, or isn't kept: %q", tt.Texts())
	}
	tt.Click("Search episodes")
	tt.Type("dream")
	drain(s)
	tt.Frame()
	if tt.HasText("Sleep and the brain") || !tt.HasText("Why we dream") {
		t.Errorf("the search of dream: %q", tt.Texts())
	}
	click(t, s, tt, "Play Why we dream")
	s.settle(t, func(st player.State) bool { cur, ok := st.Current(); return ok && cur.Track.ID == "yt:ep2" })
	// Found by a search, it goes on to the show's next newer episode.
	if st := s.p.State(); len(st.Queue) != 2 || st.Queue[1].Track.ID != "yt:ep1" {
		t.Errorf("queued %d episodes", len(st.Queue))
	}
}
