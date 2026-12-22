package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// TestQueueTitles names a queue by what filled it, else by its track, else
// as untitled, and tells its place.
func TestQueueTitles(t *testing.T) {
	for _, c := range []struct {
		q     player.QueueInfo
		title string
		place string
	}{
		{player.QueueInfo{Name: "Road trip", Lead: "Song", Count: 240, Index: 11}, "Road trip", locales.MiniPanelPlace(12, 240)},
		{player.QueueInfo{Lead: "Song", Count: 3}, "Song", locales.MiniPanelPlace(1, 3)},
		{player.QueueInfo{Index: -1}, locales.QueuesUntitled(), locales.QueuesEmpty()},
	} {
		if got := queueTitle(c.q); got != c.title {
			t.Errorf("%+v titled %q, want %q", c.q, got, c.title)
		}
		if got := queuePlaceOf(c.q); got != c.place {
			t.Errorf("%+v placed %q, want %q", c.q, got, c.place)
		}
	}
}

// TestQueuesMenu switches between queues from the menu in Up next's head:
// New queue empties it, and the first comes back, paused where it was.
func TestQueuesMenu(t *testing.T) {
	s, tt := savingShell(t)
	click(t, s, tt, locales.QueuesButtonLabel())
	if menu := tt.Menu(); !slices.Contains(menu, locales.QueuesNew()) {
		t.Fatalf("the menu holds %q", menu)
	}
	if err := tt.ChooseMenuItem(locales.QueuesNew()); err != nil {
		t.Fatal(err)
	}
	s.settle(t, func(st player.State) bool { return len(st.Queues) == 2 && len(st.Queue) == 0 })
	tt.Frame()
	first := s.p.State().Queues[0]
	if first.Count != len(testTracks) || first.Index != 2 {
		t.Errorf("the queue left is %+v, want %d tracks at 2", first, len(testTracks))
	}
	click(t, s, tt, locales.QueuesButtonLabel())
	title := queueTitle(s.p.State().QueueList()[0])
	if err := tt.ChooseMenuItem(title); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	s.settle(t, func(st player.State) bool {
		return st.QueueID == first.ID && len(st.Queue) == len(testTracks) && st.Index == 2 && !st.Playing
	})
}

// TestQueuesCommands has the palette switch queues.
func TestQueuesCommands(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks[:2], 0)
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 2 })
	byID := func() map[string]command {
		out := map[string]command{}
		for _, c := range s.commands() {
			out[c.id] = c
		}
		return out
	}
	cmds := byID()
	if _, ok := cmds["queue.new"]; !ok {
		t.Fatal("no New queue command")
	}
	cmds["queue.new"].run()
	s.settle(t, func(st player.State) bool { return len(st.Queues) == 2 && len(st.Queue) == 0 })
	s.setPlay(s.p.State())
	var switchTo command
	for id, c := range byID() {
		if len(id) > 13 && id[:13] == "queue.switch." {
			switchTo = c
		}
	}
	if switchTo.run == nil {
		t.Fatal("no Switch queue command for the first queue")
	}
	switchTo.run()
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 2 })
}

// TestPlayInNewQueueFromMenus starts a new queue from an album's menu and
// from a track's, keeping the queue that played.
func TestPlayInNewQueueFromMenus(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks[:3], 0)
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 3 })
	menu := s.collectionMenu("Mezzanine", testTracks[3:5], "", media.SourceYouTube, "")
	tt := ui.NewTester(func(c *ui.Context) { ui.Button(c, "More").Menu(menu) }, 200, 100)
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.QueuesPlayInNew()); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	tt.Frame()
	s.settle(t, func(st player.State) bool { return len(st.Queues) == 2 && len(st.Queue) == 2 })
	if l := s.p.State().QueueList(); l[1].Name != "Mezzanine" || l[0].Count != 3 {
		t.Errorf("queues %+v", l)
	}
	one := testTracks[5]
	menu = func(m *ui.Menu) { s.trackMenu(m, one) }
	tt = ui.NewTester(func(c *ui.Context) { ui.Button(c, "More").Menu(menu) }, 200, 100)
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.QueuesPlayInNew()); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	tt.Frame()
	s.settle(t, func(st player.State) bool { return len(st.Queues) == 3 && len(st.Queue) == 1 })
}
