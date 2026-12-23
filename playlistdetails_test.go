package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
)

// detailAsks records what the window asks the services of a playlist's
// details and deletion, and answers each ask with err.
type detailAsks struct {
	mu   sync.Mutex
	got  []string
	fail error
}

func (a *detailAsks) add(s string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.got = append(a.got, s)
	return a.fail
}

func (a *detailAsks) asked() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.got)
}

// answerDetails answers for the services what the window asks of them to
// rename, describe and delete playlists.
func answerDetails(t *testing.T) *detailAsks {
	t.Helper()
	a := &detailAsks{}
	edit, del := editDetailsOn, deleteOnSpotify
	t.Cleanup(func() { editDetailsOn, deleteOnSpotify = edit, del })
	show := func(p *string) string {
		if p == nil {
			return "-"
		}
		return *p
	}
	editDetailsOn = func(_ *shell, _ context.Context, id string, title, about *string) error {
		return a.add("edit " + id + " name " + show(title) + " about " + show(about))
	}
	deleteOnSpotify = func(_ *shell, _ context.Context, id string) error { return a.add("delete " + id) }
	return a
}

// TestEditPlaylistItems offers to rename, describe and delete the
// playlists of the user's on a service, on their pages and their tiles,
// signed in, and nowhere else.
func TestEditPlaylistItems(t *testing.T) {
	const rename, details, deleteSpotify, deleteYouTube = "Rename…", "Edit details…", "Delete from Spotify…", "Delete from YouTube Music…"
	has := func(items []string, want ...string) bool {
		for _, w := range want {
			if !slices.Contains(items, w) {
				return false
			}
		}
		return true
	}

	// Spotify: the page and the tile of a playlist of theirs; none for one
	// they collaborate on, or follow.
	s, tt := collabShell(t, signedInTo(false, true), roadList, roadList, bandPractice, followedList)
	items := pageMenu(t, tt)
	if !has(items, rename, details) || items[len(items)-1] != deleteSpotify || items[len(items)-2] != "-" {
		t.Errorf("the page of their Spotify playlist has the menu %q", items)
	}
	s.loads["spotify:albums"] = &loaded[[]media.Album]{done: true}
	s.loads["spotify:artists"] = &loaded[[]media.Artist]{done: true}
	s.loads["spotify:liked"] = &loaded[app.TrackPage]{done: true}
	tt2 := testerOf(t, s, 1280, 1400)
	show(s, tt2, "/library/spotify")
	for _, tc := range []struct {
		title string
		own   bool
	}{{roadList.Title, true}, {bandPractice.Title, false}, {followedList.Title, false}} {
		items := menuOf(t, tt2, tc.title)
		if tc.own != has(items, rename, details, deleteSpotify) || (!tc.own && (slices.Contains(items, rename) || slices.Contains(items, details) || slices.Contains(items, deleteSpotify))) {
			t.Errorf("the tile of %s has the menu %q", tc.title, items)
		}
	}
	show(s, tt2, playlistPath(bandPractice.ID))
	s.loads["playlist:"+bandPractice.ID] = &loaded[media.Playlist]{done: true, value: bandPractice}
	redraw(s)
	if items := pageMenu(t, tt2); slices.Contains(items, rename) || slices.Contains(items, deleteSpotify) {
		t.Errorf("the page of a playlist they collaborate on has the menu %q", items)
	}

	// YouTube Music: rename and describe, and its own delete last.
	s, tt = collabShell(t, signedInTo(true, false), lanternList)
	items = pageMenu(t, tt)
	if !has(items, rename, details) || items[len(items)-1] != deleteYouTube || slices.Contains(items, deleteSpotify) {
		t.Errorf("the page of their YouTube Music playlist has the menu %q", items)
	}

	// Signed out of the service: none.
	s.loads["accounts"] = signedInTo(false, false)
	redraw(s)
	if items := pageMenu(t, tt); slices.Contains(items, rename) || slices.Contains(items, details) {
		t.Errorf("signed out, the page has the menu %q", items)
	}
}

// TestEditPlaylistDetails renames a playlist, then describes it, sending
// only what changed, and shows the new name on its page and in the
// library's list at once; a refusal tells why and keeps the name.
func TestEditPlaylistDetails(t *testing.T) {
	asks := answerDetails(t)
	s, tt := collabShell(t, signedInTo(false, true), roadList, roadList)

	choosePage(t, s, tt, "Rename…")
	if !tt.HasText("rename playlist") || tt.HasText("Description") {
		t.Fatalf("renaming shows %q", tt.Texts())
	}
	typeInto(t, s, tt, " 2")
	click(t, s, tt, "rename")
	toastShown(t, s, tt, "Saved the changes to Road trip 2", false)
	if got := asks.asked(); !slices.Equal(got, []string{"edit sp:road name Road trip 2 about -"}) {
		t.Errorf("the services were asked %q", got)
	}
	if got := shownPlaylist(s, roadList.ID).Title; got != "Road trip 2" {
		t.Errorf("the page shows %q", got)
	}
	if l := s.loads["spotify:playlists"].(*loaded[[]media.Playlist]); l.value[0].Title != "Road trip 2" {
		t.Errorf("the library's list shows %q", l.value[0].Title)
	}

	// Edit details… shows both fields. The description goes on its own, and
	// what didn't change isn't sent.
	choosePage(t, s, tt, "Edit details…")
	if !tt.HasText("edit playlist details") || !tt.HasText("Description") {
		t.Fatalf("editing details shows %q", tt.Texts())
	}
	click(t, s, tt, "cancel")
	p := shownPlaylist(s, roadList.ID)
	s.changeDetails(p, p.Title, "  For the long way home ", true)
	for deadline := time.Now().Add(5 * time.Second); len(asks.asked()) < 2 && time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		drain(s)
	}
	drain(s)
	tt.Frame()
	if got := asks.asked(); len(got) != 2 || got[1] != "edit sp:road name - about For the long way home" {
		t.Errorf("the services were asked %q", got)
	}
	if got := shownPlaylist(s, roadList.ID).Description; got != "For the long way home" {
		t.Errorf("the page's description is %q", got)
	}
	p = shownPlaylist(s, roadList.ID)
	s.changeDetails(p, p.Title, p.Description, true)
	drain(s)
	if got := asks.asked(); len(got) != 2 {
		t.Errorf("an unchanged playlist asked %q", got)
	}

	// Refused: its reason, and the name stays.
	asks.fail = errors.New("spotify: Spotify refused to change the playlist")
	choosePage(t, s, tt, "Rename…")
	typeInto(t, s, tt, "!")
	click(t, s, tt, "rename")
	toastShown(t, s, tt, "Couldn't change Road trip 2: spotify: Spotify refused to change the playlist", true)
	if got := shownPlaylist(s, roadList.ID).Title; got != "Road trip 2" {
		t.Errorf("after a refusal the page shows %q", got)
	}
}

// typeInto types text into the field that has the focus.
func typeInto(t *testing.T, s *shell, tt *ui.Tester, text string) {
	t.Helper()
	tt.Type(text)
	drain(s)
	tt.Frame()
}

// TestDeleteSpotifyPlaylist asks before it deletes a playlist of the
// user's on Spotify, greys the item out until Spotify answers, and then
// shows the library without it, in place of its page; refused, it stays,
// and the library reads its playlists again.
func TestDeleteSpotifyPlaylist(t *testing.T) {
	asks := answerDetails(t)
	s, tt := collabShell(t, signedInTo(false, true), roadList, roadList, followedList)
	choosePage(t, s, tt, "Delete from Spotify…")
	if q := s.asking.Peek(); q == nil || q.title != "delete playlist" || q.ok != "delete" ||
		!strings.Contains(q.message, "Delete Road trip from Spotify?") || strings.Contains(q.message, "recover") {
		t.Fatalf("deleting asks %+v", q)
	}
	asks.fail = errors.New("sign in again")
	holdLoads(t)
	click(t, s, tt, "delete")
	toastShown(t, s, tt, "Couldn't delete Road trip: sign in again", true)
	if l := s.loads["spotify:playlists"].(*loaded[[]media.Playlist]); len(l.value) != 2 {
		t.Errorf("refused, the library holds %+v", l.value)
	}
	if s.router.Path() != playlistPath(roadList.ID) {
		t.Errorf("refused, the window shows %q", s.router.Path())
	}

	asks.fail = nil
	// The refusal had the library read its list again, from no service.
	s.loads["spotify:playlists"] = &loaded[[]media.Playlist]{done: true, value: []media.Playlist{roadList, followedList}}
	choosePage(t, s, tt, "Delete from Spotify…")
	click(t, s, tt, "delete")
	toastShown(t, s, tt, "Deleted Road trip from Spotify", false)
	if got := asks.asked(); !slices.Equal(got, []string{"delete sp:road", "delete sp:road"}) {
		t.Errorf("Spotify was asked %q", got)
	}
	l := s.loads["spotify:playlists"].(*loaded[[]media.Playlist])
	if len(l.value) != 1 || l.value[0].ID != followedList.ID {
		t.Errorf("the library holds %+v", l.value)
	}
	if got := s.router.Path(); got != "/library/spotify" {
		t.Errorf("once deleted, the window shows %q", got)
	}
}

// toastShown waits for a toast that says message, an error's if isError is
// set: told, or showing in the window already.
func toastShown(t *testing.T, s *shell, tt *ui.Tester, message string, isError bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !told(s, message, isError) && !tt.HasText(message); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("no toast says %q: %+v", message, s.notes)
		}
		drain(s)
		tt.Frame()
	}
}

// TestEditDetailsCap sends no more than 300 characters of a description to
// Spotify, and all of one to YouTube Music.
func TestEditDetailsCap(t *testing.T) {
	asks := answerDetails(t)
	long := strings.Repeat("a", 320)
	s := newTestShell(t)
	s.changeDetails(roadList, roadList.Title, long, true)
	s.changeDetails(lanternList, lanternList.Title, long, true)
	for deadline := time.Now().Add(5 * time.Second); len(asks.asked()) < 2 && time.Now().Before(deadline); time.Sleep(time.Millisecond) {
	}
	got := asks.asked()
	slices.Sort(got)
	if len(got) != 2 || got[0] != "edit sp:road name - about "+long[:300] || got[1] != "edit yt:PLlanterns name - about "+long {
		t.Errorf("the services were asked %q", got)
	}
}
