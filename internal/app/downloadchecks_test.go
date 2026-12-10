package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// listCheckTest is an app whose downloads hold the playlists Road Trip and
// Night Drive and the mix Favourites, each with two tracks, whose checks
// read what lists holds, at the time now, which tests move. The collections
// come last first, as the downloads list them.
type listCheckTest struct {
	a   *App
	now time.Time

	mu     sync.Mutex
	lists  map[string][]media.Track
	errs   map[string]error
	reads  []string
	waits  []time.Duration
	told   []string
	online bool
	hold   string
}

var (
	roadTrip   = downloads.Collection{ID: "playlist:yt:PLroad", Kind: "playlist", Title: "Road Trip", Source: media.SourceYouTube}
	nightDrive = downloads.Collection{ID: "playlist:yt:PLnight", Kind: "playlist", Title: "Night Drive", Source: media.SourceYouTube}
	favourites = downloads.Collection{ID: "playlist:mix1", Kind: "mix", Title: "Favourites", Source: media.SourceLocal}
)

// newListCheckTest makes the app of listCheckTest, with the checks on, at
// 9:00 on a day, and, when last is set, its last full check that long
// before.
func newListCheckTest(t *testing.T, last time.Duration) *listCheckTest {
	t.Helper()
	l := &listCheckTest{now: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC), online: true,
		lists: map[string][]media.Track{}, errs: map[string]error{}}
	a := newQuietApp(t, nil)
	l.a = a
	// The downloads aren't started: they record the collections and what
	// is added to them, and fetch nothing.
	a.downloads = downloads.Open(filepath.Join(t.TempDir(), "downloads"), downloads.Options{})
	t.Cleanup(a.downloads.Close)
	for _, c := range []downloads.Collection{roadTrip, nightDrive, favourites} {
		pair := []media.Track{ytTrack("aaaaaaaaaaa"), ytTrack("bbbbbbbbbbb")}
		if c.ID == nightDrive.ID {
			pair = []media.Track{ytTrack("ccccccccccc"), ytTrack("ddddddddddd")}
		}
		a.downloads.AddCollection(c, pair, "best")
		l.lists[c.ID] = pair
	}
	if err := a.settings.Update(func(s *settings.Settings) error {
		s.CheckDownloadedLists, s.DownloadAdded = true, true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if last > 0 {
		data, _ := json.Marshal(listChecksFile{Last: l.now.Add(-last)})
		if err := os.MkdirAll(a.opts.DataDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(a.opts.DataDir, "listchecks.json"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b := &a.listChecks
	b.now = func() time.Time { return l.now }
	b.online = func(context.Context) bool { return l.online }
	b.hold = func() string { return l.hold }
	b.wait = func(_ context.Context, d time.Duration) error {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.waits = append(l.waits, d)
		return nil
	}
	b.read = func(_ context.Context, c downloads.Collection, pause func()) (downloads.Collection, []media.Track, bool, error) {
		l.mu.Lock()
		l.reads = append(l.reads, c.ID)
		err, tracks := l.errs[c.ID], slices.Clone(l.lists[c.ID])
		l.mu.Unlock()
		if len(tracks) > 100 {
			pause() // a page after the first
		}
		return c, tracks, c.Kind != "mix", err
	}
	b.tell = func(c downloads.Collection, got Synced) {
		l.told = append(l.told, fmt.Sprintf("%s: %d started, %d waiting", c.Title, got.Started, got.Waiting))
	}
	return l
}

// tick looks for a check that is due, as the watcher does, with the time
// moved by d first.
func (l *listCheckTest) tick(d time.Duration) {
	l.now = l.now.Add(d)
	l.a.listChecks.tick(context.Background(), l.a)
}

func (l *listCheckTest) file(t *testing.T) listChecksFile {
	t.Helper()
	f := l.a.listChecks.open(l.a)
	if f == nil {
		t.Fatal("no file of checks")
	}
	return f.Get()
}

// TestListChecksEveryTwelveHours checks at once when the setting is on and
// none ran, then not again until 12 hours after it started, whatever the
// looks in between, and then again (#677).
func TestListChecksEveryTwelveHours(t *testing.T) {
	l := newListCheckTest(t, 0)
	l.tick(0)
	if len(l.reads) != 3 || l.file(t).Last != l.now {
		t.Fatalf("the first check read %v, kept %v", l.reads, l.file(t))
	}
	for _, d := range []time.Duration{time.Minute, 5 * time.Hour, 6*time.Hour + 58*time.Minute} {
		l.tick(d)
	}
	if len(l.reads) != 3 {
		t.Fatalf("a check ran before 12 hours: %v", l.reads)
	}
	l.tick(59 * time.Second)
	if len(l.reads) != 3 {
		t.Fatalf("a check ran a second short of 12 hours: %v", l.reads)
	}
	l.tick(time.Second)
	if len(l.reads) != 6 {
		t.Fatalf("no check at 12 hours: %v", l.reads)
	}
	if l.file(t).Last != l.now {
		t.Errorf("the check kept %v, not %v", l.file(t).Last, l.now)
	}
}

// TestListChecksCatchUp checks at start when the last full check, as the
// file the last run kept tells, is 6 hours old or more, and not when it is
// newer; while MixMusic runs, it takes 12 hours. A time ahead of the clock,
// as a clock set back leaves, counts for none (#677).
func TestListChecksCatchUp(t *testing.T) {
	for _, tc := range []struct {
		name    string
		last    time.Duration
		running bool
		want    int
	}{{"13 hours old at start", 13 * time.Hour, false, 3}, {"exactly 6 hours old at start", 6 * time.Hour, false, 3},
		{"5 h 59 min 59 s old at start", 6*time.Hour - time.Second, false, 0}, {"2 hours old at start", 2 * time.Hour, false, 0},
		{"in the future at start", -3 * time.Hour, false, 3},
		{"7 hours old while running", 7 * time.Hour, true, 0}, {"11 h 59 min 59 s old while running", 12*time.Hour - time.Second, true, 0},
		{"exactly 12 hours old while running", 12 * time.Hour, true, 3}} {
		t.Run(tc.name, func(t *testing.T) {
			l := newListCheckTest(t, 0)
			data, _ := json.Marshal(listChecksFile{Last: l.now.Add(-tc.last)})
			if err := os.MkdirAll(l.a.opts.DataDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(l.a.opts.DataDir, "listchecks.json"), data, 0o644); err != nil {
				t.Fatal(err)
			}
			l.a.listChecks.open(l.a)
			if tc.running {
				l.a.listChecks.atStart.Store(false)
			}
			l.tick(0)
			if len(l.reads) != tc.want {
				t.Errorf("read %v, want %d reads", l.reads, tc.want)
			}
		})
	}
}

// TestListChecksCatchUpWaitsForNetwork keeps the catch-up for the network
// to come up, and then runs it (#677).
func TestListChecksCatchUpWaitsForNetwork(t *testing.T) {
	l := newListCheckTest(t, 7*time.Hour)
	l.online = false
	l.tick(0)
	l.tick(time.Minute)
	if len(l.reads) != 0 {
		t.Fatalf("read %v offline", l.reads)
	}
	l.online = true
	l.tick(time.Minute)
	if len(l.reads) != 3 {
		t.Errorf("read %v once online", l.reads)
	}
}

// TestListChecksOffByDefault asks nothing while the setting is off, and
// while Download songs added later is, as the check needs it (#677).
func TestListChecksOffByDefault(t *testing.T) {
	if settings.Default().CheckDownloadedLists {
		t.Fatal("the check is on in a new install")
	}
	for name, change := range map[string]func(s *settings.Settings){
		"off":                    func(s *settings.Settings) { s.CheckDownloadedLists = false },
		"added later turned off": func(s *settings.Settings) { s.DownloadAdded = false },
	} {
		t.Run(name, func(t *testing.T) {
			l := newListCheckTest(t, 0)
			if err := l.a.settings.Update(func(s *settings.Settings) error { change(s); return nil }); err != nil {
				t.Fatal(err)
			}
			l.tick(0)
			l.tick(13 * time.Hour)
			if len(l.reads) != 0 {
				t.Errorf("read %v", l.reads)
			}
		})
	}
}

// TestListChecksWait asks nothing while a private session is on, the
// connection is metered, the network is gone, YouTube turns requests down
// or the disk is full, and checks as soon as nothing keeps it (#677).
func TestListChecksWait(t *testing.T) {
	l := newListCheckTest(t, 13*time.Hour)
	set := func(f func(s *settings.Settings)) {
		if err := l.a.settings.Update(func(s *settings.Settings) error { f(s); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	set(func(s *settings.Settings) { s.Private.On = true })
	l.tick(0)
	set(func(s *settings.Settings) { s.Private.On = false })
	l.a.metered.Store(true)
	l.tick(time.Minute)
	l.a.metered.Store(false)
	l.online = false
	l.tick(time.Minute)
	l.online = true
	for _, kind := range []string{downloads.HoldThrottled, downloads.HoldDisk, downloads.HoldFolder, downloads.HoldOffline} {
		l.hold = kind
		l.tick(time.Minute)
	}
	l.hold = ""
	if len(l.reads) != 0 {
		t.Fatalf("read %v while something kept it", l.reads)
	}
	// A metered connection the settings allow downloads over doesn't.
	l.a.metered.Store(true)
	set(func(s *settings.Settings) { s.DownloadOnMetered = true })
	l.tick(time.Minute)
	if len(l.reads) != 3 {
		t.Errorf("read %v on an allowed metered connection", l.reads)
	}
}

// TestListChecksOneAtATime reads the collections one by one, keeps the
// collections that asked a service apart, and the mix, which asks none,
// after no wait; a long playlist's pages keep apart (#677).
func TestListChecksOneAtATime(t *testing.T) {
	l := newListCheckTest(t, 0)
	l.lists[roadTrip.ID] = nil
	for i := range 250 {
		l.lists[roadTrip.ID] = append(l.lists[roadTrip.ID], ytTrack(fmt.Sprintf("%011d", i)))
	}
	l.tick(0)
	want := []string{favourites.ID, nightDrive.ID, roadTrip.ID}
	if !slices.Equal(l.reads, want) {
		t.Fatalf("read %v, not %v", l.reads, want)
	}
	// The mix asks nothing, so the first playlist follows it at once; the
	// second waits a gap, as the first asked, and the pause between the
	// pages of its long list.
	if want := []time.Duration{listGap, listPause}; !slices.Equal(l.waits, want) {
		t.Errorf("waited %v, not %v", l.waits, want)
	}
}

// TestListChecksDownloadAdded downloads the tracks added to a collection,
// and only those: one it holds stays, and a collection a page of which
// read as before changes nothing (#677).
func TestListChecksDownloadAdded(t *testing.T) {
	l := newListCheckTest(t, 0)
	l.lists[roadTrip.ID] = append(l.lists[roadTrip.ID], ytTrack("eeeeeeeeeee"))
	l.tick(0)
	if l.told[0] != "Road Trip: 1 started, 0 waiting" || len(l.told) != 1 {
		t.Fatalf("told %v", l.told)
	}
	v, _ := l.a.downloads.Snapshot().Collection(roadTrip.ID)
	if !slices.Contains(v.Tracks, "yt:eeeeeeeeeee") || len(v.Tracks) != 3 {
		t.Errorf("Road Trip holds %v", v.Tracks)
	}
	if v, _ := l.a.downloads.Snapshot().Collection(nightDrive.ID); len(v.Tracks) != 2 {
		t.Errorf("Night Drive holds %v", v.Tracks)
	}
	// Taken out of the playlist, a track stays downloaded with it, and a
	// second check finds nothing.
	l.lists[roadTrip.ID] = l.lists[roadTrip.ID][1:]
	l.tick(12 * time.Hour)
	if len(l.told) != 1 {
		t.Errorf("told %v", l.told)
	}
	if v, _ := l.a.downloads.Snapshot().Collection(roadTrip.ID); len(v.Tracks) != 3 {
		t.Errorf("Road Trip holds %v", v.Tracks)
	}
}

// TestListChecksTooMany downloads none of the tracks added past a hundred,
// and tells of them (#677).
func TestListChecksTooMany(t *testing.T) {
	l := newListCheckTest(t, 0)
	for i := range 101 {
		l.lists[roadTrip.ID] = append(l.lists[roadTrip.ID], ytTrack(fmt.Sprintf("n%010d", i)))
	}
	l.tick(0)
	if len(l.told) != 1 || l.told[0] != "Road Trip: 0 started, 101 waiting" {
		t.Fatalf("told %v", l.told)
	}
	if v, _ := l.a.downloads.Snapshot().Collection(roadTrip.ID); len(v.Tracks) != 2 {
		t.Errorf("Road Trip holds %d tracks", len(v.Tracks))
	}
}

// TestListChecksStop stops at a service's answer of 429 and tries again an
// hour later, while the collections that failed to read otherwise leave
// the check going and are read at the next one (#677).
func TestListChecksStop(t *testing.T) {
	l := newListCheckTest(t, 0)
	l.errs[nightDrive.ID] = fmt.Errorf("reading it: %w", &youtube.APIError{Status: 429})
	l.tick(0)
	if len(l.reads) != 2 {
		t.Fatalf("read %v after a 429", l.reads)
	}
	if f := l.file(t); !f.Last.IsZero() || f.Stopped != l.now {
		t.Fatalf("kept %+v", f)
	}
	delete(l.errs, nightDrive.ID)
	l.tick(59 * time.Minute)
	if len(l.reads) != 2 {
		t.Fatalf("read %v before the hour", l.reads)
	}
	l.tick(time.Minute)
	if len(l.reads) != 5 {
		t.Fatalf("read %v an hour after", l.reads)
	}
	if f := l.file(t); f.Last != l.now || !f.Stopped.IsZero() {
		t.Errorf("kept %+v", f)
	}
	// A collection removed from its service fails alone.
	l.errs[roadTrip.ID] = fmt.Errorf("it's gone")
	l.tick(12 * time.Hour)
	if got := l.reads[5:]; len(got) != 3 || l.file(t).Last != l.now {
		t.Errorf("read %v, kept %+v", got, l.file(t))
	}
}

// TestListChecksTell tells the windows of what a check found, and a
// notification of the tracks that wait, unless a window is in front, which
// shows them (#677).
func TestListChecksTell(t *testing.T) {
	l := newListCheckTest(t, 0)
	a := l.a
	if err := a.settings.Update(func(s *settings.Settings) error { s.Notifications = true; return nil }); err != nil {
		t.Fatal(err)
	}
	var got []string
	cancel := (&Downloads{a}).OnListFound(func(c downloads.Collection, s Synced) {
		got = append(got, fmt.Sprintf("%s %d %d", ListPath(c), s.Started, s.Waiting))
	})
	var shown []string
	wasShow := showNote
	showNote = func(n *mygo.Notification) error { shown = append(shown, n.ID()); return nil }
	t.Cleanup(func() { showNote = wasShow })

	a.tellListFound(roadTrip, Synced{Started: 2})
	a.tellListFound(downloads.Collection{ID: "album:yt:MPREb", Kind: "album", Title: "Album"}, Synced{Waiting: 120, Size: 500 << 20})
	cancel()
	a.tellListFound(roadTrip, Synced{Waiting: 120})
	if want := []string{"/playlist/yt:PLroad 2 0", "/album/yt:MPREb 0 120"}; !slices.Equal(got, want) {
		t.Errorf("the windows were told %v, not %v", got, want)
	}
	// Tracks that downloaded need no notification, those that wait do, and
	// none comes with the setting off.
	if want := []string{"download-check:album:yt:MPREb", "download-check:playlist:yt:PLroad"}; !slices.Equal(shown, want) {
		t.Errorf("notified %v, not %v", shown, want)
	}
	if err := a.settings.Update(func(s *settings.Settings) error { s.Notifications = false; return nil }); err != nil {
		t.Fatal(err)
	}
	a.tellListFound(roadTrip, Synced{Waiting: 120})
	if len(shown) != 2 {
		t.Errorf("notified %v with notifications off", shown)
	}
}

// TestListChecksReadMix reads a mix from MixMusic's library, without any
// service, and a collection nothing reads fails alone (#677).
func TestListChecksReadMix(t *testing.T) {
	l := newListCheckTest(t, 0)
	a := l.a
	mix, err := a.library.CreatePlaylist("Favourites", "", []media.Track{ytTrack("aaaaaaaaaaa")})
	if err != nil {
		t.Fatal(err)
	}
	c, tracks, asked, err := a.readList(context.Background(), downloads.Collection{ID: "playlist:" + mix.ID, Kind: "mix", Title: "Old"}, func() { t.Error("paused") })
	if err != nil || asked || len(tracks) != 1 || c.Title != "Favourites" {
		t.Errorf("the mix read %v %v, asked %v, %v", c, tracks, asked, err)
	}
	if _, _, _, err := a.readList(context.Background(), downloads.Collection{ID: "liked", Kind: "liked"}, nil); err == nil {
		t.Error("the liked songs were read")
	}
}
