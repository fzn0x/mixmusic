package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// TestQueueToSave takes every entry of the queue in its order, the
// current one even when the queue would pass over it, and leaves out the
// others it passes over and a track's second entry.
func TestQueueToSave(t *testing.T) {
	q := []player.Item{
		{UID: "1", Track: testTracks[0]},
		{UID: "2", Track: testTracks[1], Skip: player.SkipDisliked},
		{UID: "3", Track: testTracks[2], Skip: player.SkipExplicit},
		{UID: "4", Track: testTracks[3], Radio: true},
		{UID: "5", Track: testTracks[0]},
		{UID: "6", Track: testTracks[4], Skip: player.SkipMadeWithAI},
	}
	var got []string
	for _, tr := range queueToSave(q, 2) {
		got = append(got, tr.ID)
	}
	if want := []string{"yt:1", "yt:3", "yt:4"}; !slices.Equal(got, want) {
		t.Errorf("saves %q, want %q", got, want)
	}
}

// savingShell is a window whose queue holds testTracks, the third
// playing, with Up next shown, on 13 November.
func savingShell(t *testing.T) (*shell, *ui.Tester) {
	t.Helper()
	was := saveNow
	saveNow = func() time.Time { return time.Date(2026, 11, 13, 20, 0, 0, 0, time.Local) }
	t.Cleanup(func() { saveNow = was })
	s := newTestShell(t)
	s.panel.Set("queue")
	s.p.PlayTracks(testTracks, 2)
	s.settle(t, func(st player.State) bool { return st.Playing && len(st.Queue) == len(testTracks) })
	tt := tester(t, s)
	until(t, s, tt, "Up next", func() bool { return tt.HasText(testTracks[5].Title) })
	return s, tt
}

// openSave opens the queue's Save menu.
func openSave(t *testing.T, s *shell, tt *ui.Tester) []string {
	t.Helper()
	click(t, s, tt, "Save the queue as a mix or a playlist")
	return tt.Menu()
}

// TestSaveQueueAsNewMix saves the whole queue, the tracks played too, as a
// new mix named from today's date, which its menu's first line tells of,
// and the toast tells of with Open.
func TestSaveQueueAsNewMix(t *testing.T) {
	s, tt := savingShell(t)
	menu := openSave(t, s, tt)
	if len(menu) == 0 || menu[0] != "The whole queue: 6 tracks" || !slices.Contains(menu, "New mix…") {
		t.Fatalf("the menu holds %q", menu)
	}
	if err := tt.ChooseMenuItem("New mix…"); err != nil {
		t.Fatal(err)
	}
	redraw(s)
	if s.naming.Peek() == nil || s.naming.Peek().value.Peek() != "Queue, November 13" && s.naming.Peek().value.Peek() != "Queue, 13 November" {
		t.Fatalf("the name asked starts as %+v", s.naming)
	}
	click(t, s, tt, "create")
	eventually(t, s, "the new mix", func() bool {
		drain(s)
		return len(s.svc.Collection.Playlists()) == 1
	})
	mix, err := s.svc.Catalog.Playlist(context.Background(), s.svc.Collection.Playlists()[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, tr := range mix.Tracks {
		ids = append(ids, tr.ID)
	}
	var want []string
	for _, tr := range testTracks {
		want = append(want, tr.ID)
	}
	if !slices.Equal(ids, want) {
		t.Errorf("the mix holds %q, want %q", ids, want)
	}
	toast := "Created " + mix.Title + " with 6 tracks"
	until(t, s, tt, "the toast", func() bool { return slices.Equal(dialogTexts(tt, toast), []string{toast, "open"}) })
	click(t, s, tt, "open")
	if path := s.router.Path(); path != playlistPath(mix.ID) {
		t.Errorf("Open shows %q", path)
	}
}

// TestSaveQueueCommand saves the queue as a mix from the palette.
func TestSaveQueueCommand(t *testing.T) {
	s, _ := savingShell(t)
	i := slices.IndexFunc(s.commands(), func(c command) bool { return c.id == "queue.saveAsMix" })
	if i < 0 {
		t.Fatal("the palette has no Save the queue as a mix")
	}
	if cmd := s.commands()[i]; cmd.title != "Save the queue as a mix" {
		t.Errorf("the command is %q", cmd.title)
	}
	s.commands()[i].run()
	if s.naming.Peek() == nil || !strings.HasPrefix(s.naming.Peek().value.Peek(), "Queue, ") {
		t.Fatalf("the command asks %+v", s.naming)
	}
}

// saveAsks records the saves to services the window asks for, and answers
// them with answer, once gate lets them.
type saveAsks struct {
	mu     sync.Mutex
	asked  []string
	answer func(to saveTarget, tracks []media.Track, o app.SaveOptions) (app.Saved, error)
	gate   sync.RWMutex
}

// hold keeps the answers until release.
func (a *saveAsks) hold()    { a.gate.Lock() }
func (a *saveAsks) release() { a.gate.Unlock() }

func (a *saveAsks) all() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.asked)
}

// answerSaves answers for the services the saves the window asks for.
func answerSaves(t *testing.T, answer func(to saveTarget, tracks []media.Track, o app.SaveOptions) (app.Saved, error)) *saveAsks {
	t.Helper()
	a := &saveAsks{answer: answer}
	was := saveOn
	saveOn = func(_ *shell, _ context.Context, to saveTarget, tracks []media.Track, o app.SaveOptions) (app.Saved, error) {
		var ids []string
		for _, tr := range tracks {
			ids = append(ids, tr.ID)
		}
		where := to.playlist.ID
		if to.create != "" {
			where = "new " + string(to.create) + " " + to.title
		}
		a.gate.RLock()
		defer a.gate.RUnlock()
		a.mu.Lock()
		a.asked = append(a.asked, fmt.Sprintf("%s: %s anyway %v", where, strings.Join(ids, " "), o.Anyway))
		a.mu.Unlock()
		if o.Finding != nil {
			o.Finding(1, 2)
		}
		return a.answer(to, tracks, o)
	}
	t.Cleanup(func() { saveOn = was })
	return a
}

// roadTrip is a playlist of the user's on YouTube Music.
var roadTrip = media.Playlist{ID: "yt:PLroad", Source: media.SourceYouTube, Title: "Road trip", Editable: true, Mine: true}

// TestSaveQueueToYouTube saves the queue as a new playlist on YouTube
// Music, which opens once made, its toast telling how far the finding of
// the Spotify tracks is, then how many went in and why the others didn't;
// and to a playlist of the user's, whose tracks it held stay out, with
// Add anyway.
func TestSaveQueueToYouTube(t *testing.T) {
	asks := answerSaves(t, func(to saveTarget, tracks []media.Track, o app.SaveOptions) (app.Saved, error) {
		if to.create != "" {
			return app.Saved{Asked: len(tracks), Added: 4, NotFound: 2, Playlist: media.Playlist{ID: "yt:PLnew", Source: media.SourceYouTube,
				Title: to.title, Editable: true, Mine: true}}, nil
		}
		if o.Anyway {
			return app.Saved{Asked: len(tracks), Added: len(tracks)}, nil
		}
		return app.Saved{Asked: len(tracks), Added: 4, Held: tracks[:2]}, nil
	})
	s, tt := savingShell(t)
	s.loads["accounts"] = signedInTo(true, false)
	s.loads["youtube:playlists"] = &loaded[[]media.Playlist]{done: true, value: []media.Playlist{roadTrip}}
	s.loads["playlist:yt:PLnew"] = &loaded[media.Playlist]{done: true, value: media.Playlist{ID: "yt:PLnew", Source: media.SourceYouTube, Title: "Queue"}}
	redraw(s)
	openSave(t, s, tt)
	if err := tt.ChooseMenuItem("YouTube Music", "New playlist…"); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	redraw(s)
	if s.naming.Peek() == nil || s.naming.Peek().title != "New playlist on YouTube Music" {
		t.Fatalf("asks %+v", s.naming)
	}
	name := s.naming.Peek().value.Peek()
	// The answer waits for the click's frames, which would show its toast.
	asks.hold()
	click(t, s, tt, "create")
	asks.release()
	heard(t, s, "Finding the tracks on YouTube Music… 1 of 2", false)
	heard(t, s, "Created "+name+" with 4 of 6 tracks: 2 not found on YouTube Music", false)
	if got := asks.all(); len(got) != 1 || got[0] != "new youtube "+name+": yt:1 spotify:2 yt:3 yt:4 spotify:5 yt:6 anyway false" {
		t.Errorf("asked %q", got)
	}
	if path := s.router.Path(); path != playlistPath("yt:PLnew") {
		t.Errorf("made, the window shows %q", path)
	}
	if l := s.youtubePlaylists(); len(l.value) != 2 || l.value[0].ID != "yt:PLnew" {
		t.Errorf("the playlists of YouTube Music are %+v", l.value)
	}

	show(s, tt, "/")
	openSave(t, s, tt)
	asks.hold()
	if err := tt.ChooseMenuItem("YouTube Music", "Road trip"); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	asks.release()
	const held = "Added 4 of 6 tracks to Road trip: 2 in it already"
	heard(t, s, held, false)
	toasts := slices.Concat(keyedSeen[s], s.keyedToasts)
	i := slices.IndexFunc(toasts, func(toast ui.Toast) bool { return toast.Title == held })
	if toasts[i].Action != "add anyway" {
		t.Fatalf("the toast offers %q", toasts[i].Action)
	}
	toasts[i].OnAction()
	heard(t, s, "Added 2 tracks to Road trip", false)
	if got := asks.all(); got[len(got)-1] != "yt:PLroad: yt:1 spotify:2 anyway true" {
		t.Errorf("Add anyway asked %q", got)
	}
	if path := s.router.Path(); path != "/" {
		t.Errorf("a playlist that was there opened: %q", path)
	}
}

// TestSaveQueueToSpotify tells, in the Spotify submenu, that only the
// Spotify tracks go there, and offers no new playlist without any.
func TestSaveQueueToSpotify(t *testing.T) {
	asks := answerSaves(t, func(to saveTarget, tracks []media.Track, _ app.SaveOptions) (app.Saved, error) {
		return app.Saved{Asked: len(tracks), Added: 2, Others: 4}, nil
	})
	s, tt := savingShell(t)
	s.loads["accounts"] = signedInTo(false, true)
	s.loads["spotify:playlists"] = &loaded[[]media.Playlist]{done: true, value: []media.Playlist{
		{ID: "sp:p1", Source: media.SourceSpotify, Title: "Night bus", Editable: true, Mine: true},
		{ID: "sp:p2", Source: media.SourceSpotify, Title: "Someone's", Owner: "Bo"},
	}}
	redraw(s)
	openSave(t, s, tt)
	// The first line tells, and isn't to choose; a playlist of another's
	// the user can't change isn't there.
	if err := tt.ChooseMenuItem("Spotify", "Only the Spotify tracks go here: 2 tracks"); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Errorf("the Spotify submenu's first line: %v", err)
	}
	if err := tt.ChooseMenuItem("Spotify", "Someone's"); err == nil || !strings.Contains(err.Error(), "no menu item") {
		t.Errorf("another's playlist: %v", err)
	}
	asks.hold()
	if err := tt.ChooseMenuItem("Spotify", "Night bus"); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	asks.release()
	heard(t, s, "Added 2 of 6 tracks to Night bus: 4 not on Spotify", false)
}

// TestSaveQueueToSeveral saves the queue to a mix and a playlist of
// YouTube Music at once, ticked in Choose playlists…, whose box searches
// them by name.
func TestSaveQueueToSeveral(t *testing.T) {
	asks := answerSaves(t, func(to saveTarget, tracks []media.Track, _ app.SaveOptions) (app.Saved, error) {
		return app.Saved{Asked: len(tracks), Added: len(tracks)}, nil
	})
	s, tt := savingShell(t)
	s.loads["accounts"] = signedInTo(true, false)
	s.loads["youtube:playlists"] = &loaded[[]media.Playlist]{done: true, value: []media.Playlist{roadTrip,
		{ID: "yt:PLsaved", Source: media.SourceYouTube, Title: "Someone's road songs"}}}
	mix, err := s.svc.Collection.CreatePlaylist("Rainy road", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.svc.Collection.CreatePlaylist("Gym", "", nil); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	openSave(t, s, tt)
	if err := tt.ChooseMenuItem("Choose playlists…"); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	tt.Frame()
	if got := dialogTexts(tt, "Save to several playlists"); !slices.Contains(got, "Gym") || !slices.Contains(got, "Road trip") ||
		slices.Contains(got, "Someone's road songs") {
		t.Fatalf("the dialog shows %q", got)
	}
	s.chooseSubject().Peek().query.Set("road")
	tt.Frame()
	if got := dialogTexts(tt, "Save to several playlists"); slices.Contains(got, "Gym") || !slices.Contains(got, "Rainy road") {
		t.Errorf("searching road, the dialog shows %q", got)
	}
	click(t, s, tt, "Rainy road")
	click(t, s, tt, "Road trip")
	click(t, s, tt, "save")
	eventually(t, s, "both saves", func() bool {
		drain(s)
		held, _ := s.svc.Catalog.Playlist(context.Background(), mix.ID)
		return len(asks.all()) == 1 && len(held.Tracks) == len(testTracks)
	})
	if got := asks.all(); got[0] != "yt:PLroad: yt:1 spotify:2 yt:3 yt:4 spotify:5 yt:6 anyway false" {
		t.Errorf("asked %q", got)
	}
	if s.chooseSubject().Peek() != nil {
		t.Error("the dialog stays")
	}
}

// TestSaveLongQueueAsMix saves a queue of 5,000 entries as a mix, beside
// the window.
func TestSaveLongQueueAsMix(t *testing.T) {
	s := newTestShell(t)
	tracks := make([]media.Track, 5000)
	for i := range tracks {
		tracks[i] = testTrack(fmt.Sprintf("yt:long%04d", i), fmt.Sprint("Song ", i), "Ola Brine", "Harbour Lights", media.SourceYouTube)
	}
	s.p.PlayTracks(tracks, 0)
	s.settle(t, func(st player.State) bool { return len(st.Queue) == len(tracks) })
	s.setPlay(s.p.State())
	s.saveTo(saveTarget{create: media.SourceLocal, title: "Long"}, queueToSave(s.st.Queue, s.st.Index))
	eventually(t, s, "the mix of 5,000", func() bool {
		drain(s)
		mixes := s.svc.Collection.Playlists()
		return len(mixes) == 1 && mixes[0].TrackCount == len(tracks)
	})
}

// dialogTexts are the texts of the window from the dialog titled title
// on, which shows over the rest.
func dialogTexts(tt *ui.Tester, title string) []string {
	texts := tt.Texts()
	if i := slices.Index(texts, title); i >= 0 {
		return texts[i:]
	}
	return nil
}
