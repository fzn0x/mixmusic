package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// fakeSteps is a YouTube Music of playlists in memory, as keeping mixes in
// step asks it.
type fakeSteps struct {
	t  *testing.T
	mu sync.Mutex
	// out is set while signed out; acct is the account signed in.
	out   bool
	acct  string
	lists map[string]*stepPlaylist
	// fail fails the next edit; readErr each read, and listedToo says
	// whether a playlist that fails to read is listed.
	fail      error
	readErr   error
	listedToo bool
	// noEntries has edits give no places of the videos added.
	noEntries bool
	edits     int
	made      []string
}

func (f *fakeSteps) signedIn() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.out
}

func (f *fakeSteps) account(context.Context) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.acct
}

func (f *fakeSteps) read(_ context.Context, playlist string) (media.Playlist, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.readErr != nil {
		return media.Playlist{}, f.readErr
	}
	p := f.lists[playlist]
	if p == nil {
		return media.Playlist{}, youtube.ErrNotFound
	}
	out := media.Playlist{ID: "yt:" + playlist, Source: media.SourceYouTube, Title: p.title, Editable: true, Tracks: []media.Track{}}
	for _, e := range p.entries {
		out.Tracks = append(out.Tracks, media.Track{ID: "yt:" + e.video, Source: media.SourceYouTube, Title: strings.ToUpper(e.video), EntryID: e.entry})
	}
	out.TrackCount = len(out.Tracks)
	return out, nil
}

func (f *fakeSteps) listed(_ context.Context, playlist string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lists[playlist] != nil || f.listedToo, nil
}

func (f *fakeSteps) create(_ context.Context, title string, videos []string, _ media.Privacy) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := fmt.Sprintf("PL%d", len(f.lists)+1)
	p := newStepPlaylist(videos...)
	p.title = title
	if f.lists == nil {
		f.lists = map[string]*stepPlaylist{}
	}
	f.lists[id] = p
	f.made = append(f.made, fmt.Sprintf("%s %d", title, len(videos)))
	return id, nil
}

func (f *fakeSteps) change(_ context.Context, playlist string, changes []youtube.PlaylistChange, _ youtube.ChangeOptions) ([]string, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.edits++
	if err := f.fail; err != nil {
		f.fail = nil
		return nil, 0, err
	}
	entries := f.lists[playlist].change(f.t, changes)
	if f.noEntries {
		entries = make([]string, len(entries))
	}
	return entries, len(changes), nil
}

// videosOf returns the videos of the playlist id, in order.
func (f *fakeSteps) videosOf(id string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.lists[id].videos(), " ")
}

// offlineSearch is a search of YouTube Music that finds nothing, and fails
// for a track named Offline, as when the network is down.
type offlineSearch struct{}

func (offlineSearch) Search(_ context.Context, query string, _ youtube.Filter) ([]media.Item, error) {
	if strings.HasPrefix(query, "Offline") {
		return nil, errors.New("the network is down")
	}
	return nil, nil
}

// stepApp is an App whose library holds a mix of tracks, signed in to the
// fake YouTube Music it returns, and the toasts it told. Of Spotify's,
// sp:one is the video s1 there, and the others have none.
func stepApp(t *testing.T, tracks ...media.Track) (*Collection, string, *fakeSteps, func() []string) {
	t.Helper()
	dir := t.TempDir()
	lib, err := library.Open(filepath.Join(dir, "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	known, err := store.Open(filepath.Join(dir, "matches.json"), map[string]media.Track{"sp:one": {ID: "yt:s1", Source: media.SourceYouTube}})
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSteps{t: t, acct: "youtube:0//@ada"}
	var (
		mu   sync.Mutex
		told []string
	)
	a := &App{library: lib, matcher: match.New(offlineSearch{}, known)}
	a.steps.remote = f
	a.steps.tell = func(n player.Notice) {
		mu.Lock()
		defer mu.Unlock()
		told = append(told, n.Message)
	}
	c := &Collection{a: a}
	mix, err := c.CreatePlaylist("Night walk", "", tracks)
	if err != nil {
		t.Fatal(err)
	}
	return c, mix.ID, f, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(told)
	}
}

func stepTrack(video string) media.Track {
	return media.Track{ID: "yt:" + video, Source: media.SourceYouTube, Title: strings.ToUpper(video)}
}

// TestLinkMix makes a playlist of a mix, in its order with its repeats,
// counting up as it finds the tracks, and links them: files and tracks of
// no recording stay out, and are counted.
func TestLinkMix(t *testing.T) {
	c, id, f, _ := stepApp(t, stepTrack("a"), stepTrack("b"), stepTrack("a"),
		media.Track{ID: "sp:one", Source: media.SourceSpotify, Title: "One"},
		media.Track{ID: "sp:none", Source: media.SourceSpotify, Title: "None"},
		media.Track{ID: "file:x", Source: media.SourceFile, Title: "X"})
	var (
		mu      sync.Mutex
		counted []int
	)
	got, err := c.LinkMix(context.Background(), id, "Walks", SaveOptions{Privacy: media.Unlisted, Finding: func(done, of int) {
		mu.Lock()
		defer mu.Unlock()
		if of != 2 {
			t.Errorf("finding of %d", of)
		}
		counted = append(counted, done)
	}})
	if err != nil {
		t.Fatal(err)
	}
	// The Spotify tracks are looked for, as a save looks for them.
	if !slices.Equal(counted, []int{1, 2}) {
		t.Errorf("counted %v", counted)
	}
	if got.Asked != 6 || got.Added != 4 || got.Files != 1 || got.NotFound != 1 || got.Playlist.ID != "yt:PL1" || got.Playlist.Privacy != media.Unlisted {
		t.Errorf("LinkMix = %+v", got)
	}
	// Made with the videos up to the first that comes again, then the
	// others added.
	if !slices.Equal(f.made, []string{"Walks 2"}) || f.videosOf("PL1") != "a b a s1" {
		t.Errorf("made %q, holding %q", f.made, f.videosOf("PL1"))
	}
	link, ok := c.MixLink(id)
	if !ok || link.Playlist != "yt:PL1" || link.Out != 2 || link.Waiting || link.URL != "https://music.youtube.com/playlist?list=PL1" {
		t.Errorf("MixLink = %+v, %v", link, ok)
	}
	if _, err := c.LinkMix(context.Background(), id, "Again", SaveOptions{}); !errors.Is(err, errAlreadyLinked) {
		t.Errorf("linked again: %v", err)
	}

	// A mix of 60 is made with 50, and 10 added after.
	var tracks []media.Track
	for i := range 60 {
		tracks = append(tracks, stepTrack(fmt.Sprintf("v%d", i)))
	}
	big, err := c.CreatePlaylist("Long", "", tracks)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := c.LinkMix(context.Background(), big.ID, "<Long>", SaveOptions{}); err != nil || got.Added != 60 || got.Playlist.Privacy != media.Private || got.Playlist.Title != "Long" {
		t.Fatalf("a long mix: %+v, %v", got, err)
	}
	if f.made[1] != "Long 50" || len(strings.Fields(f.videosOf("PL2"))) != 60 {
		t.Errorf("made %q, holding %q", f.made, f.videosOf("PL2"))
	}

	// Signed out, nothing is made.
	f.out = true
	other, _ := c.CreatePlaylist("Other", "", nil)
	if _, err := c.LinkMix(context.Background(), other.ID, "Other", SaveOptions{}); !errors.Is(err, errNotSignedIn) {
		t.Errorf("signed out: %v", err)
	}
}

// TestLinkMixAddsLater links a mix whose adds YouTube turned down after the
// playlist was made: they wait for a send.
func TestLinkMixAddsLater(t *testing.T) {
	was := stepSettle
	stepSettle = time.Hour
	t.Cleanup(func() { stepSettle = was })
	var tracks []media.Track
	for i := range 52 {
		tracks = append(tracks, stepTrack(fmt.Sprintf("v%d", i)))
	}
	c, id, f, _ := stepApp(t, tracks...)
	f.fail = errors.New("YouTube Music did not change the playlist")
	got, err := c.LinkMix(context.Background(), id, "Night walk", SaveOptions{})
	if err == nil || got.Added != 50 || got.Playlist.ID != "yt:PL1" {
		t.Fatalf("LinkMix = %+v, %v", got, err)
	}
	if want := "YouTube Music did not change the playlist; the others go in once YouTube Music takes them"; ErrorWords(err) != want {
		t.Errorf("the error says %q", ErrorWords(err))
	}
	if link, ok := c.MixLink(id); !ok || !link.Waiting {
		t.Errorf("MixLink = %+v, %v", link, ok)
	}
	if err := c.a.sendMix(context.Background(), nativeOf(t, id)); err != nil {
		t.Fatal(err)
	}
	if n := len(strings.Fields(f.videosOf("PL1"))); n != 52 {
		t.Errorf("the playlist holds %d", n)
	}
	c.a.steps.forget(nativeOf(t, id))
}

func nativeOf(t *testing.T, id string) string {
	t.Helper()
	native, err := localID(id)
	if err != nil {
		t.Fatal(err)
	}
	return native
}

// linkedStepApp is stepApp, with the mix linked.
func linkedStepApp(t *testing.T, tracks ...media.Track) (*Collection, string, *fakeSteps, func() []string) {
	t.Helper()
	c, id, f, told := stepApp(t, tracks...)
	if _, err := c.LinkMix(context.Background(), id, "Night walk", SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	return c, id, f, told
}

// TestSendMix sends the edits of a mix to its playlist: adds, removals,
// moves and a rename, leaving the songs added on YouTube Music, and only
// once edits wait.
func TestSendMix(t *testing.T) {
	c, id, f, _ := linkedStepApp(t, stepTrack("a"), stepTrack("b"), stepTrack("c"))
	native := nativeOf(t, id)
	ctx := context.Background()
	// Songs added on YouTube Music.
	f.lists["PL1"].add("x")
	edits := f.edits
	if err := c.a.sendMix(ctx, native); err != nil || f.edits != edits {
		t.Fatalf("nothing waiting, it sent %d edits: %v", f.edits-edits, err)
	}
	if err := c.RemoveFromPlaylist(id, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := c.AddToMix(id, []media.Track{stepTrack("d"), {ID: "sp:one", Source: media.SourceSpotify}}); err != nil {
		t.Fatal(err)
	}
	if err := c.AddToMixAnyway(id, []media.Track{stepTrack("a")}); err != nil {
		t.Fatal(err)
	}
	if err := c.MoveInPlaylist(id, 3, 0); err != nil {
		t.Fatal(err)
	}
	if err := c.UpdatePlaylist(id, "Night <run>", ""); err != nil {
		t.Fatal(err)
	}
	if link, _ := c.MixLink(id); !link.Waiting {
		t.Fatal("the edits don't wait")
	}
	if err := c.a.sendMix(ctx, native); err != nil {
		t.Fatal(err)
	}
	// The mix: s1 a c d a, s1 moved first; x keeps its place, the third.
	if got := f.videosOf("PL1"); got != "s1 a x c d a" {
		t.Errorf("the playlist holds %q", got)
	}
	if got := f.lists["PL1"].title; got != "Night run" {
		t.Errorf("named %q", got)
	}
	link, _ := c.a.library.Link(native)
	if link.Unsent || !slices.Equal(link.Sent, []string{"s1", "a", "c", "d", "a"}) || link.Title != "Night <run>" {
		t.Errorf("the link %+v", link)
	}
	// Renamed there, it stays so until the mix is renamed again.
	f.lists["PL1"].title = "Mine"
	if err := c.RemoveFromPlaylist(id, 0); err != nil {
		t.Fatal(err)
	}
	if err := c.a.sendMix(ctx, native); err != nil {
		t.Fatal(err)
	}
	if got, title := f.videosOf("PL1"), f.lists["PL1"].title; got != "a x c d a" || title != "Mine" {
		t.Errorf("the playlist holds %q, named %q", got, title)
	}
}

// TestSendMixMovesLater sends the moves of a send whose adds YouTube gave
// no places of with the next send.
func TestSendMixMovesLater(t *testing.T) {
	c, id, f, _ := linkedStepApp(t, stepTrack("a"), stepTrack("b"))
	native := nativeOf(t, id)
	f.noEntries = true
	if _, err := c.AddToMix(id, []media.Track{stepTrack("c")}); err != nil {
		t.Fatal(err)
	}
	if err := c.MoveInPlaylist(id, 2, 0); err != nil {
		t.Fatal(err)
	}
	if err := c.a.sendMix(context.Background(), native); !errors.Is(err, errStepMovesLater) {
		t.Fatalf("sendMix = %v", err)
	}
	if got := f.videosOf("PL1"); got != "a b c" {
		t.Errorf("the playlist holds %q", got)
	}
	if err := c.a.sendMix(context.Background(), native); err != nil {
		t.Fatal(err)
	}
	if got := f.videosOf("PL1"); got != "c a b" {
		t.Errorf("the playlist holds %q", got)
	}
}

// TestSendMixRefused tells a send that failed, once, keeps the mix
// linked, and sends again later; signed out or as another account, it
// says so, once, and waits.
func TestSendMixRefused(t *testing.T) {
	for _, v := range []*time.Duration{&stepWait, &stepAgain} {
		was := *v
		*v = 10 * time.Millisecond
		t.Cleanup(func() { *v = was })
	}
	c, id, f, told := linkedStepApp(t, stepTrack("a"))
	native := nativeOf(t, id)
	c.a.library.OnLinkedEdit(c.a.mixEdited)
	t.Cleanup(func() { c.a.steps.forget(native) })
	f.mu.Lock()
	f.fail = errors.New("youtube music: HTTP 500")
	f.mu.Unlock()
	if _, err := c.AddToMix(id, []media.Track{stepTrack("b")}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the send to go again", func() bool { return f.videosOf("PL1") == "a b" })
	if got := told(); len(got) != 1 || !strings.HasPrefix(got[0], "Couldn't send the edits of Night walk to YouTube Music: ") {
		t.Errorf("told %q", got)
	}

	f.mu.Lock()
	f.acct = "youtube:1//@bob"
	f.mu.Unlock()
	if _, err := c.AddToMix(id, []media.Track{stepTrack("c")}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the other account told", func() bool { return len(told()) == 2 })
	if got := told()[1]; got != "Night walk keeps in step with a playlist of another YouTube Music account or channel: its edits wait until you switch back to it" {
		t.Errorf("told %q", got)
	}
	// Told once.
	c.a.sendNow(native)
	if got := told(); len(got) != 2 {
		t.Errorf("told again: %q", got)
	}
	// The same account, as another index of the session, sends.
	f.mu.Lock()
	f.acct = "youtube:3//@ada"
	f.mu.Unlock()
	c.a.sendWaiting()
	waitFor(t, "the send as the account", func() bool { return f.videosOf("PL1") == "a b c" })

	f.mu.Lock()
	f.out = true
	f.mu.Unlock()
	if _, err := c.AddToMix(id, []media.Track{stepTrack("d")}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "signed out told", func() bool { return len(told()) == 3 })
	if got := told()[2]; got != "Night walk keeps in step with YouTube Music: sign in there to send its edits, which wait till then" {
		t.Errorf("told %q", got)
	}
	if link, _ := c.MixLink(id); !link.Waiting {
		t.Error("signed out, the edit doesn't wait")
	}
}

// waitFor waits for done, for up to 5 seconds.
func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !done(); {
		if time.Now().After(end) {
			t.Fatalf("waited for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestSendMixGone unlinks a mix whose playlist was deleted on YouTube
// Music, and says so; one that fails to read, but is still listed, stays
// linked.
func TestSendMixGone(t *testing.T) {
	c, id, f, told := linkedStepApp(t, stepTrack("a"))
	native := nativeOf(t, id)
	if _, err := c.AddToMix(id, []media.Track{stepTrack("b")}); err != nil {
		t.Fatal(err)
	}
	f.readErr, f.listedToo = youtube.ErrNotFound, true
	if err := c.a.sendMix(context.Background(), native); !errors.Is(err, youtube.ErrNotFound) {
		t.Errorf("not found, but listed: %v", err)
	}
	if _, ok := c.MixLink(id); !ok {
		t.Fatal("unlinked")
	}
	f.readErr, f.listedToo = nil, false
	delete(f.lists, "PL1")
	if err := c.a.sendMix(context.Background(), native); !errors.Is(err, errStepGone) {
		t.Errorf("gone: %v", err)
	}
	if _, ok := c.MixLink(id); ok {
		t.Error("still linked")
	}
	if got := told(); !slices.Equal(got, []string{"The playlist of Night walk is gone from YouTube Music: the mix no longer keeps in step with it"}) {
		t.Errorf("told %q", got)
	}
}

// TestBringBackMix takes in the songs added on YouTube Music, where they
// are, and takes out those it sent that went there, but not the songs
// added to the mix and not sent yet.
func TestBringBackMix(t *testing.T) {
	for _, v := range []*time.Duration{&stepSettle, &stepBackEvery} {
		was := *v
		*v = 0
		t.Cleanup(func() { *v = was })
	}
	c, id, f, _ := linkedStepApp(t, stepTrack("a"), stepTrack("b"), stepTrack("c"))
	native := nativeOf(t, id)
	ctx := context.Background()
	p := f.lists["PL1"]
	// On YouTube Music: x added after a, c taken out, y added at the end.
	p.change(t, []youtube.PlaylistChange{{Kind: youtube.ChangeAdd, VideoID: "x"}, {Kind: youtube.ChangeAdd, VideoID: "y"}})
	p.change(t, []youtube.PlaylistChange{{Kind: youtube.ChangeMove, Entry: p.entries[3].entry, Before: p.entries[1].entry},
		{Kind: youtube.ChangeRemove, VideoID: "c", Entry: p.entries[2].entry}})
	if got := f.videosOf("PL1"); got != "a x b y" {
		t.Fatalf("the playlist holds %q", got)
	}
	// In MixMusic, not sent yet: d added.
	if _, err := c.AddToMix(id, []media.Track{stepTrack("d")}); err != nil {
		t.Fatal(err)
	}
	changed, err := c.BringBackMix(ctx, id)
	if err != nil || !changed {
		t.Fatalf("BringBackMix = %v, %v", changed, err)
	}
	mix, _ := c.a.library.Mix(native)
	var got []string
	for _, t := range mix.Tracks {
		got = append(got, t.Title)
	}
	if strings.Join(got, " ") != "A X B Y D" || !mix.Link.Unsent || !slices.Equal(mix.Link.Sent, []string{"a", "x", "b", "y"}) {
		t.Errorf("the mix holds %q, linked %+v", got, mix.Link)
	}
	if mix.Tracks[1].EntryID != "" {
		t.Errorf("a song brought back keeps its place in the playlist, %q", mix.Tracks[1].EntryID)
	}
	// Nothing new, nothing changes.
	if changed, err := c.BringBackMix(ctx, id); changed || err != nil {
		t.Errorf("again: %v, %v", changed, err)
	}
	// The send that waited adds d, and takes out nothing.
	if err := c.a.sendMix(ctx, native); err != nil {
		t.Fatal(err)
	}
	if got := f.videosOf("PL1"); got != "a x b y d" {
		t.Errorf("the playlist holds %q", got)
	}

	// An empty answer takes nothing out.
	p.change(t, []youtube.PlaylistChange{{Kind: youtube.ChangeRemove, VideoID: "a", Entry: p.entries[0].entry}})
	for len(p.entries) > 0 {
		p.change(t, []youtube.PlaylistChange{{Kind: youtube.ChangeRemove, VideoID: p.entries[0].video, Entry: p.entries[0].entry}})
	}
	if changed, err := c.BringBackMix(ctx, id); changed || err != nil {
		t.Errorf("empty: %v, %v", changed, err)
	}
	if mix, _ := c.a.library.Mix(native); len(mix.Tracks) != 5 {
		t.Errorf("the mix holds %d", len(mix.Tracks))
	}

	// While a send waits, or signed out, nothing is read.
	c.a.sendLater(native, time.Hour)
	reads := f.edits
	if changed, err := c.BringBackMix(ctx, id); changed || err != nil || f.edits != reads {
		t.Errorf("a send waiting: %v, %v", changed, err)
	}
	c.a.steps.forget(native)
	f.out = true
	if changed, err := c.BringBackMix(ctx, id); changed || err != nil {
		t.Errorf("signed out: %v, %v", changed, err)
	}
}

// TestUnlinkMix stops keeping a mix in step: its edits no longer go.
func TestUnlinkMix(t *testing.T) {
	c, id, f, _ := linkedStepApp(t, stepTrack("a"))
	if err := c.UnlinkMix(id); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.MixLink(id); ok {
		t.Fatal("still linked")
	}
	if _, err := c.AddToMix(id, []media.Track{stepTrack("b")}); err != nil {
		t.Fatal(err)
	}
	if err := c.a.sendMix(context.Background(), nativeOf(t, id)); err != nil || f.videosOf("PL1") != "a" {
		t.Errorf("sent unlinked: %q, %v", f.videosOf("PL1"), err)
	}
	if err := c.UnlinkMix(id); !errors.Is(err, library.ErrNotLinked) {
		t.Errorf("unlinked twice: %v", err)
	}
}

// TestSendMixOffline fails a send whose tracks couldn't be looked for,
// rather than take out what it sent of them.
func TestSendMixOffline(t *testing.T) {
	c, id, f, _ := linkedStepApp(t, stepTrack("a"))
	if _, err := c.AddToMix(id, []media.Track{{ID: "sp:offline", Source: media.SourceSpotify, Title: "Offline"}}); err != nil {
		t.Fatal(err)
	}
	if err := c.a.sendMix(context.Background(), nativeOf(t, id)); err == nil || f.videosOf("PL1") != "a" {
		t.Errorf("sent %q: %v", f.videosOf("PL1"), err)
	}
	if got := accountPart("youtube:2/UCbrand/@ada"); got != "UCbrand/@ada" {
		t.Errorf("accountPart = %q", got)
	}
	if got := stepTitle(" a <b> "); got != "a b" {
		t.Errorf("stepTitle = %q", got)
	}
}
