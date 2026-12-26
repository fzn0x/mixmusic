package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// queueTitles are the titles of the entries of the queue selected, in its
// order.
func queueTitles(s *shell) []string {
	var out []string
	for _, it := range s.queueSelected() {
		out = append(out, it.Track.Title)
	}
	return out
}

// titles are the titles of testTracks at is.
func titles(is ...int) []string {
	var out []string
	for _, i := range is {
		out = append(out, testTracks[i].Title)
	}
	return out
}

// clickEntry clicks the entry of Up next titled title, with mods held.
func clickEntry(t *testing.T, s *shell, tt *ui.Tester, mods ui.Modifiers, title string) {
	t.Helper()
	clickRow(t, s, tt, mods, title)
}

// TestSelectQueueEntries selects entries of Up next with Ctrl or ⌘, a
// plain click once some are, and Shift, which the bar counts; Select all
// takes the whole queue in one click, and Escape lets them go.
func TestSelectQueueEntries(t *testing.T) {
	s, tt := savingShell(t)
	clickEntry(t, s, tt, 0, testTracks[4].Title)
	if s.queuePicking() || tt.HasText("1 selected") {
		t.Fatalf("a plain click selected %q", queueTitles(s))
	}
	clickEntry(t, s, tt, ui.Cmd, testTracks[4].Title)
	if got := queueTitles(s); !slices.Equal(got, titles(4)) || !tt.HasText("1 selected") {
		t.Fatalf("selected %q; the window shows %q", got, tt.Texts())
	}
	// Each shows its check box now, which screen readers name.
	if _, ok := tt.AccessNamed(locales.TrackSelectRow(testTracks[5].Title)); !ok {
		t.Error("an entry shows no check box")
	}
	clickEntry(t, s, tt, 0, testTracks[5].Title)
	clickEntry(t, s, tt, ui.Shift, testTracks[3].Title)
	if got := queueTitles(s); !slices.Equal(got, titles(3, 4, 5)) || !tt.HasText("3 selected") {
		t.Fatalf("selected %q; the window shows %q", got, tt.Texts())
	}
	clickEntry(t, s, tt, 0, testTracks[4].Title)
	if got := queueTitles(s); !slices.Equal(got, titles(3, 5)) {
		t.Fatalf("a plain click let go of %q", got)
	}
	click(t, s, tt, "select all")
	if got := queueTitles(s); len(got) != len(testTracks) {
		t.Fatalf("Select all selected %q", got)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if s.queuePicking() || tt.HasText(locales.TrackSelectCount(len(testTracks))) {
		t.Errorf("Escape left %q selected", queueTitles(s))
	}
}

// TestSelectQueueEntryOfTwo selects one entry of a track queued twice,
// which the selection follows, and removes it from the queue, the other
// staying. Both are to come: Up next lists the played ones too (#1256).
func TestSelectQueueEntryOfTwo(t *testing.T) {
	s := newTestShell(t)
	s.panel.Set("queue")
	s.p.PlayTracks([]media.Track{testTracks[1], testTracks[0], testTracks[2], testTracks[0]}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	until(t, s, tt, "Up next", func() bool { return tt.HasText(testTracks[2].Title) })
	clickEntry(t, s, tt, ui.Cmd, testTracks[0].Title)
	q := s.p.State().Queue
	if sel := s.queuePickSet(); !sel.Has(q[1].UID) || sel.Has(q[3].UID) {
		t.Fatalf("selected %q, of entries %v", queueTitles(s), q)
	}
	// The entry moves; the selection follows it, not the other.
	s.p.Move(1, 3)
	s.settle(t, func(st player.State) bool { return st.Queue[3].UID == q[1].UID })
	tt.Frame()
	click(t, s, tt, "remove")
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 3 })
	var ids []string
	for _, it := range s.p.State().Queue {
		ids = append(ids, it.Track.ID)
	}
	if want := []string{"spotify:2", "yt:3", "yt:1"}; !slices.Equal(ids, want) || s.queuePicking() {
		t.Errorf("the queue is %q, %q still selected", ids, queueTitles(s))
	}
}

// TestQueueSelectionMenu selects an entry from its menu, the way without
// keys, and lets it go the same way; the bar adds those selected to a new
// mix, and takes them out of the queue, but the track playing.
func TestQueueSelectionMenu(t *testing.T) {
	s, tt := savingShell(t)
	if err := tt.RightClick(testTracks[3].Title); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.TrackSelectItem()); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	tt.Frame()
	clickEntry(t, s, tt, 0, testTracks[5].Title)
	if got := queueTitles(s); !slices.Equal(got, titles(3, 5)) {
		t.Fatalf("selected %q", got)
	}
	tt.Advance(time.Second)
	if err := tt.RightClick(testTracks[3].Title); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(tt.Menu(), locales.TrackSelectDeselect()) {
		t.Errorf("a selected entry's menu holds %q", tt.Menu())
	}
	tt.CloseMenu()

	click(t, s, tt, "add to mix")
	if err := tt.ChooseMenuItem("New mix…"); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	tt.Frame()
	click(t, s, tt, "create")
	mixes := s.svc.Collection.Playlists()
	if len(mixes) != 1 || mixes[0].TrackCount != 2 {
		t.Fatalf("made %+v", mixes)
	}

	click(t, s, tt, "remove")
	s.settle(t, func(st player.State) bool { return len(st.Queue) == len(testTracks)-2 })

	// Of all of them, the track playing stays.
	clickEntry(t, s, tt, ui.Cmd, testTracks[4].Title)
	click(t, s, tt, "select all")
	click(t, s, tt, "remove")
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 1 })
	if cur, _ := s.p.State().Current(); cur.Track.ID != testTracks[2].ID {
		t.Errorf("the track playing went: %v", cur.Track.ID)
	}
}

// TestQueueSelectionPlaylists offers the playlists of YouTube Music in the
// bar while signed in there, which save the tracks selected, once each.
func TestQueueSelectionPlaylists(t *testing.T) {
	asks := answerSaves(t, func(to saveTarget, tracks []media.Track, _ app.SaveOptions) (app.Saved, error) {
		return app.Saved{Asked: len(tracks), Added: len(tracks)}, nil
	})
	s, tt := savingShell(t)
	if _, ok := tt.Find("add to playlist"); ok {
		t.Fatal("signed out, the bar shows before a selection")
	}
	clickEntry(t, s, tt, ui.Cmd, testTracks[3].Title)
	if _, ok := tt.Find("add to playlist"); ok {
		t.Error("signed out, the bar offers the services' playlists")
	}
	s.loads["accounts"] = signedInTo(true, false)
	s.loads["youtube:playlists"] = &loaded[[]media.Playlist]{done: true, value: []media.Playlist{roadTrip}}
	redraw(s)
	click(t, s, tt, "add to playlist")
	asks.hold()
	if err := tt.ChooseMenuItem("YouTube Music", "Road trip"); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	asks.release()
	heard(t, s, "Added 1 track to Road trip", false)
	if got := asks.all(); !slices.Equal(got, []string{"yt:PLroad: yt:4 anyway false"}) {
		t.Errorf("asked %q", got)
	}
}

// TestPhoneSelectQueueEntries selects entries of the phone's Up next with
// a finger: an entry's menu, from its button, as holding it drags it, has
// Select; then a tap selects another, and the bar shows over the foot of
// the sheet.
func TestPhoneSelectQueueEntries(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s, tt := sheetShell(t)
	tapOn(t, s, tt, s.lk.words(locales.PanelUpNext()))
	settle(tt)
	r, ok := sheetText(tt, locales.TracksMoreFor(testTracks[1].Title))
	if !ok {
		t.Fatalf("no menu button of %s: %q", testTracks[1].Title, tt.Texts())
	}
	tap(s, tt, r.X+r.W/2, r.Y+r.H/2)
	chooseDrawn(t, s, tt, locales.TrackSelectItem())
	redraw(s)
	// The next entry's row, which screen readers read as one (nameRow).
	third := testTracks[2]
	r, ok = sheetText(tt, rowSays(third.Title, names(third.Artists), rowLength(third), sourceName(third.Source)))
	if !ok {
		t.Fatalf("no row of %s: %q", third.Title, tt.Texts())
	}
	tap(s, tt, r.X+r.W/2, r.Y+r.H/2)
	if got := queueTitles(s); !slices.Equal(got, titles(1, 2)) {
		t.Fatalf("selected %q", got)
	}
	if !tt.HasText("2 selected") {
		t.Errorf("the sheet shows no bar: %q", tt.Texts())
	}
	if _, ok := tt.Find(locales.QueueSelectRemoveLabel()); !ok {
		t.Error("the bar has no Remove")
	}
}

// TestSaveQueueInMiniPlayer saves the queue from the head of the mini
// player's queue.
func TestSaveQueueInMiniPlayer(t *testing.T) {
	s := miniShell(t, nil)
	tt, f := miniAt(t, s, 100, 100, 420, 132)
	click(t, s, tt, "Queue")
	f.settle(t, s)
	click(t, s, tt, "Save the queue as a mix or a playlist")
	if menu := tt.Menu(); len(menu) == 0 || !slices.Contains(menu, "New mix…") {
		t.Errorf("Save's menu holds %q", menu)
	}
}

// sheetText is the box of the last element named name that shows: the
// now playing sheet's, over the page that names it too.
func sheetText(tt *ui.Tester, name string) (ui.Rect, bool) {
	var found ui.Rect
	ok := false
	for _, a := range tt.AccessAll() {
		if a.Name == name && a.Bounds.W > 0 && a.Bounds.H > 0 {
			found, ok = a.Bounds, true
		}
	}
	return found, ok
}

// TestSelectQueueEntriesByKeys selects entries of Up next from the
// keyboard: the menu key on an entry opens its menu, whose Select starts the
// selection; the arrows go to another entry and to its check box, which Space
// ticks, and Tab to the bar's buttons.
func TestSelectQueueEntriesByKeys(t *testing.T) {
	s, tt := savingShell(t)
	focusRow(t, s, tt, testTracks[3].Title)
	tt.Key(0, ui.KeyContextMenu)
	tt.Frame()
	if err := tt.ChooseMenuItem(locales.TrackSelectItem()); err != nil {
		t.Fatalf("%v: the menu key opened %q", err, tt.Menu())
	}
	tt.Frame()
	focusRow(t, s, tt, testTracks[5].Title)
	goInRow(t, s, tt, locales.TrackSelectRow(testTracks[5].Title))
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if got := queueTitles(s); !slices.Equal(got, titles(3, 5)) {
		t.Fatalf("selected %q", got)
	}
	tabTo(t, tt, locales.QueueSelectRemoveLabel(), "")
	tt.Key(0, ui.KeyEnter)
	s.settle(t, func(st player.State) bool { return len(st.Queue) == len(testTracks)-2 })
}
