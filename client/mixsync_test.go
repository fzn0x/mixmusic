package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
)

// mixSyncAsks are what the window asked of the links of mixes, and the
// links it holds, by the mixes' IDs.
type mixSyncAsks struct {
	mu      sync.Mutex
	asked   []string
	links   map[string]app.MixLink
	changes int
	// gate holds the answers to links until released.
	gate sync.RWMutex
}

func (a *mixSyncAsks) add(ask string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, ask)
}

func (a *mixSyncAsks) got() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.asked)
}

// linked are the asks but the bring-backs, which a page of a mix kept in
// step asks once it shows it is.
func (a *mixSyncAsks) linked() []string {
	return slices.DeleteFunc(a.got(), func(q string) bool { return strings.HasPrefix(q, "bring back ") })
}

func (a *mixSyncAsks) link(id string, l app.MixLink) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.links[id] = l
}

// answerMixSync answers for YouTube Music as the window links mixes,
// unlinks them and brings back their edits: a link makes PLkept, and the
// first changes bring-backs change the mix.
func answerMixSync(t *testing.T) *mixSyncAsks {
	t.Helper()
	a := &mixSyncAsks{links: map[string]app.MixLink{}}
	link, back, of, unlink := linkOnYouTube, bringBackFromYouTube, mixLinkOf, unlinkOnYouTube
	t.Cleanup(func() { linkOnYouTube, bringBackFromYouTube, mixLinkOf, unlinkOnYouTube = link, back, of, unlink })
	linkOnYouTube = func(_ *shell, _ context.Context, id, title string, o app.SaveOptions) (app.Saved, error) {
		a.gate.RLock()
		defer a.gate.RUnlock()
		a.add(fmt.Sprintf("link %s %s %s", id, title, o.Privacy))
		if o.Finding != nil {
			o.Finding(1, 1)
		}
		a.link(id, app.MixLink{Playlist: "yt:PLkept", URL: "https://music.youtube.com/playlist?list=PLkept"})
		return app.Saved{Asked: 2, Added: 2, Playlist: media.Playlist{ID: "yt:PLkept", Source: media.SourceYouTube, Title: title,
			URL: "https://music.youtube.com/playlist?list=PLkept", Editable: true, Mine: true}}, nil
	}
	bringBackFromYouTube = func(_ *shell, _ context.Context, id string) (bool, error) {
		a.add("bring back " + id)
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.changes > 0 {
			a.changes--
			return true, nil
		}
		return false, nil
	}
	mixLinkOf = func(_ *shell, id string) (app.MixLink, bool) {
		a.mu.Lock()
		defer a.mu.Unlock()
		l, ok := a.links[id]
		return l, ok
	}
	unlinkOnYouTube = func(_ *shell, id string) error {
		a.add("unlink " + id)
		a.mu.Lock()
		defer a.mu.Unlock()
		delete(a.links, id)
		return nil
	}
	return a
}

// mixSyncShell is a window signed in to YouTube Music that shows the page
// of a mix, Night walk, of laneTracks, and whose library knows PLkept.
func mixSyncShell(t *testing.T) (*shell, *ui.Tester, media.Playlist) {
	t.Helper()
	s := newTestShell(t)
	s.loads["accounts"] = signedInTo(true, false)
	mix, err := s.svc.Collection.CreatePlaylist("Night walk", "", laneTracks)
	if err != nil {
		t.Fatal(err)
	}
	s.loads["playlist:yt:PLkept"] = &loaded[media.Playlist]{done: true, value: media.Playlist{ID: "yt:PLkept", Source: media.SourceYouTube,
		Title: "Night walk", Tracks: laneTracks, TrackCount: 2, Editable: true, Deletable: true, Mine: true}}
	tt := tester(t, s)
	show(s, tt, playlistPath(mix.ID))
	until(t, s, tt, "the mix's page", func() bool { return tt.HasText(laneTracks[1].Title) })
	return s, tt, mix
}

// mixMoreMenu returns the items of the More menu of the page shown.
func mixMoreMenu(t *testing.T, tt *ui.Tester) []string {
	t.Helper()
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	defer tt.CloseMenu()
	return tt.Menu()
}

// TestShareKeepsInStep has Share › As a YouTube Music playlist… ask with
// Keep it in step, on at first: the playlist made follows the mix, and
// its link is copied.
func TestShareKeepsInStep(t *testing.T) {
	asks := answerMixSync(t)
	copied := copies(t)
	s, tt, mix := mixSyncShell(t)
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Share", "As a YouTube Music playlist…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if s.naming.Peek() == nil || s.naming.Peek().check == nil || !s.naming.Peek().check.on.Peek() || !tt.HasText("Keep it in step") {
		t.Fatalf("sharing asks %+v", s.naming)
	}
	asks.gate.Lock()
	click(t, s, tt, "share")
	asks.gate.Unlock()
	heard(t, s, "Night walk keeps in step with YouTube Music now, with 2 tracks", false)
	heard(t, s, "Made Night walk on YouTube Music: copied its link, which anyone can open", false)
	if got := asks.linked(); !slices.Equal(got, []string{"link " + mix.ID + " Night walk unlisted"}) {
		t.Errorf("asked %q", got)
	}
	if got := copied(); !slices.Equal(got, []string{"https://music.youtube.com/playlist?list=PLkept"}) {
		t.Errorf("copied %q", got)
	}
	redraw(s)
	if got := s.router.Path(); got != playlistPath("yt:PLkept") {
		t.Errorf("linked, the window shows %q", got)
	}
}

// TestSaveAsCopiesOnce has Save as a YouTube Music playlist copy the mix
// once, as before, with Keep it in step cleared; ticked, it links it,
// privately.
func TestSaveAsCopiesOnce(t *testing.T) {
	asks := answerMixSync(t)
	saves := answerSaves(t, func(to saveTarget, tracks []media.Track, _ app.SaveOptions) (app.Saved, error) {
		return app.Saved{Asked: 2, Added: 2, Playlist: media.Playlist{ID: "yt:PLkept", Source: media.SourceYouTube, Title: to.title}}, nil
	})
	s, tt, mix := mixSyncShell(t)
	save := func() {
		t.Helper()
		if err := tt.Click("More"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("Save as a YouTube Music playlist"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if s.naming.Peek() == nil || s.naming.Peek().check == nil || !s.naming.Peek().check.on.Peek() {
			t.Fatalf("saving asks %+v", s.naming)
		}
	}
	save()
	click(t, s, tt, "Keep it in step")
	click(t, s, tt, "create")
	// The copy ends as the playlist it made opens, after the save was asked:
	// the mix's page, shown before that, would give way to it.
	until(t, s, tt, "the copy", func() bool { return s.router.Path() == playlistPath("yt:PLkept") })
	if got := saves.all(); len(got) != 1 {
		t.Errorf("saved %q", got)
	}
	if got := asks.got(); len(got) != 0 {
		t.Errorf("copied once, it asked %q", got)
	}
	show(s, tt, playlistPath(mix.ID))
	save()
	click(t, s, tt, "create")
	until(t, s, tt, "the link", func() bool { return len(asks.linked()) == 1 })
	if got := asks.linked(); got[0] != "link "+mix.ID+" Night walk private" {
		t.Errorf("asked %q", got)
	}
}

// TestMixSyncMenu offers to keep a mix in step while it isn't, and tells
// it is on its page, with Open on YouTube Music and Stop keeping in step
// in its More menu.
func TestMixSyncMenu(t *testing.T) {
	asks := answerMixSync(t)
	s, tt, mix := mixSyncShell(t)
	if items := mixMoreMenu(t, tt); !slices.Contains(items, "Keep in step with YouTube Music") || slices.Contains(items, "Stop keeping in step") {
		t.Fatalf("the More menu of a mix not linked: %q", items)
	}
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	asks.gate.Lock()
	if err := tt.ChooseMenuItem("Keep in step with YouTube Music"); err != nil {
		t.Fatal(err)
	}
	asks.gate.Unlock()
	heard(t, s, "Night walk keeps in step with YouTube Music now, with 2 tracks", false)
	if got := asks.linked(); !slices.Equal(got, []string{"link " + mix.ID + " Night walk private"}) {
		t.Errorf("asked %q", got)
	}
	until(t, s, tt, "the fact", func() bool { return textHolds(tt, "linked to YouTube Music") })
	if got := s.router.Path(); got != playlistPath(mix.ID) {
		t.Errorf("linked from its page, the window shows %q", got)
	}
	asks.link(mix.ID, app.MixLink{Playlist: "yt:PLkept", Out: 1})
	redraw(s)
	until(t, s, tt, "the tracks that stay out", func() bool { return textHolds(tt, "linked to YouTube Music, 1 track stays out") })
	items := mixMoreMenu(t, tt)
	if !slices.Contains(items, "Open on YouTube Music") || !slices.Contains(items, "Stop keeping in step") || slices.Contains(items, "Keep in step with YouTube Music") {
		t.Fatalf("the More menu of a linked mix: %q", items)
	}
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Stop keeping in step"); err != nil {
		t.Fatal(err)
	}
	until(t, s, tt, "the toast", func() bool {
		return tt.HasText("Night walk no longer keeps in step with YouTube Music: its playlist stays as it is")
	})
	if got := asks.got(); got[len(got)-1] != "unlink "+mix.ID {
		t.Errorf("asked %q", got)
	}
}

// TestDeleteLinkedMix asks, as a mix kept in step is deleted, whether to
// delete its playlist on YouTube Music too, off at first.
func TestDeleteLinkedMix(t *testing.T) {
	asks := answerMixSync(t)
	deletes := answerFor(t, false, func() error { return nil })
	s, tt, mix := mixSyncShell(t)
	other, err := s.svc.Collection.CreatePlaylist("Day walk", "", laneTracks)
	if err != nil {
		t.Fatal(err)
	}
	asks.link(mix.ID, app.MixLink{Playlist: "yt:PLkept"})
	asks.link(other.ID, app.MixLink{Playlist: "yt:PLother"})
	remove := func(id string, too bool) {
		t.Helper()
		show(s, tt, playlistPath(id))
		until(t, s, tt, "the mix's page", func() bool { return tt.HasText(laneTracks[1].Title) })
		if err := tt.Click("More"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("Delete"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !tt.HasText("Also delete its playlist on YouTube Music") || tt.Checked("Also delete its playlist on YouTube Music") {
			t.Fatalf("the delete asks %q, ticked or not", tt.Texts())
		}
		if too {
			click(t, s, tt, "Also delete its playlist on YouTube Music")
		}
		click(t, s, tt, "delete")
	}
	remove(other.ID, false)
	remove(mix.ID, true)
	until(t, s, tt, "the toast", func() bool { return tt.HasText("Deleted Night walk from YouTube Music") })
	if got := deletes(); !slices.Equal(got, []string{"yt:PLkept"}) {
		t.Errorf("deleted on YouTube Music %q", got)
	}
	if left := s.svc.Collection.Playlists(); len(left) != 0 {
		t.Errorf("mixes left: %+v", left)
	}
}

// TestBringBackOnOpen brings back the edits made on YouTube Music as a
// linked mix's page opens, and reads the mix again once they changed it.
func TestBringBackOnOpen(t *testing.T) {
	asks := answerMixSync(t)
	asks.changes = 1
	s := newTestShell(t)
	s.loads["accounts"] = signedInTo(true, false)
	mix, err := s.svc.Collection.CreatePlaylist("Night walk", "", laneTracks)
	if err != nil {
		t.Fatal(err)
	}
	asks.link(mix.ID, app.MixLink{Playlist: "yt:PLkept"})
	tt := tester(t, s)
	show(s, tt, playlistPath(mix.ID))
	// Once for the page, and once as it reads the mix again.
	until(t, s, tt, "the bring-backs", func() bool { return len(asks.got()) == 2 })
	if got := asks.got(); got[0] != "bring back "+mix.ID {
		t.Errorf("asked %q", got)
	}
}
