package library

import (
	"errors"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// linkedMix makes a mix of tracks and links it to the playlist PLstep,
// and returns its ID and the edits told of it.
func linkedMix(t *testing.T, l *Library, tracks ...media.Track) (id string, told func() []string) {
	t.Helper()
	p, err := l.CreatePlaylist("Night walk", "", tracks)
	if err != nil {
		t.Fatal(err)
	}
	_, id, _ = media.ParseID(p.ID)
	was, err := l.Mix(id)
	if err != nil {
		t.Fatal(err)
	}
	var edits []string
	l.OnLinkedEdit(func(id string) { edits = append(edits, id) })
	if err := l.LinkMix(id, was, YouTubeLink{Playlist: "PLstep", Title: "Night walk", Sent: []string{"a"}}); err != nil {
		t.Fatal(err)
	}
	return id, func() []string { return slices.Clone(edits) }
}

// TestLinkedEdits marks a linked mix unsent, in the same write, as an edit
// changes its tracks or its name, and tells of the edit; an edit of its
// cover or its description, or of a mix that isn't linked, isn't told.
func TestLinkedEdits(t *testing.T) {
	l := open(t)
	a, b := tr("yt:a", media.SourceYouTube, "A"), tr("sp:b", media.SourceSpotify, "B")
	id, told := linkedMix(t, l, a)
	if link, ok := l.Link(id); !ok || link.Unsent || link.Playlist != "PLstep" || len(told()) != 0 {
		t.Fatalf("linked %+v, %v; told %q", link, ok, told())
	}
	unsent := func() bool {
		link, _ := l.Link(id)
		return link.Unsent
	}
	if _, err := l.SetPlaylistCover(id, "c.png"); err != nil {
		t.Fatal(err)
	}
	if err := l.UpdatePlaylist(id, "Night walk", "for late"); err != nil {
		t.Fatal(err)
	}
	if unsent() || len(told()) != 0 {
		t.Errorf("a cover and a description: unsent %v, told %q", unsent(), told())
	}
	if err := l.AddToPlaylist(id, []media.Track{b}); err != nil {
		t.Fatal(err)
	}
	if !unsent() || !slices.Equal(told(), []string{id}) {
		t.Errorf("an add: unsent %v, told %q", unsent(), told())
	}
	if err := l.UpdatePlaylist(id, "Night run", ""); err != nil {
		t.Fatal(err)
	}
	if len(told()) != 2 {
		t.Errorf("a rename: told %q", told())
	}
	// Another mix's edits aren't told.
	other, err := l.CreatePlaylist("Other", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, otherID, _ := media.ParseID(other.ID)
	if err := l.AddToPlaylist(otherID, []media.Track{a}); err != nil || len(told()) != 2 {
		t.Errorf("an edit of a mix not linked: told %q, %v", told(), err)
	}
	// The link stays as the library is opened again.
	again, err := Open(l.file.Path())
	if err != nil {
		t.Fatal(err)
	}
	if link, ok := again.Link(id); !ok || !link.Unsent || !slices.Equal(link.Sent, []string{"a"}) {
		t.Errorf("opened again: %+v, %v", link, ok)
	}
	if linked, waiting := again.LinkedMixes(); !slices.Equal(linked, []string{id}) || !slices.Equal(waiting, []string{id}) {
		t.Errorf("linked %q, waiting %q", linked, waiting)
	}
}

// TestLinkMixChanged has a mix that changed while its playlist was made
// wait to send the change, and tells of it.
func TestLinkMixChanged(t *testing.T) {
	l := open(t)
	p, err := l.CreatePlaylist("Night walk", "", []media.Track{tr("yt:a", media.SourceYouTube, "A")})
	if err != nil {
		t.Fatal(err)
	}
	_, id, _ := media.ParseID(p.ID)
	was, _ := l.Mix(id)
	if err := l.AddToPlaylist(id, []media.Track{tr("yt:b", media.SourceYouTube, "B")}); err != nil {
		t.Fatal(err)
	}
	var told []string
	l.OnLinkedEdit(func(id string) { told = append(told, id) })
	if err := l.LinkMix(id, was, YouTubeLink{Playlist: "PLstep"}); err != nil {
		t.Fatal(err)
	}
	if link, _ := l.Link(id); !link.Unsent || len(told) != 1 {
		t.Errorf("unsent %v, told %q", link.Unsent, told)
	}
	if err := l.LinkMix("none", was, YouTubeLink{Playlist: "PLx"}); !errors.Is(err, ErrNoPlaylist) {
		t.Errorf("a mix that isn't: %v", err)
	}
}

// TestSent records what a send sent, and leaves the edits made meanwhile
// waiting.
func TestSent(t *testing.T) {
	l := open(t)
	id, _ := linkedMix(t, l, tr("yt:a", media.SourceYouTube, "A"))
	if err := l.UpdatePlaylist(id, "Night run", ""); err != nil {
		t.Fatal(err)
	}
	was, _ := l.Mix(id)
	// An edit after the mix was read.
	if err := l.AddToPlaylist(id, []media.Track{tr("yt:b", media.SourceYouTube, "B")}); err != nil {
		t.Fatal(err)
	}
	if err := l.Sent(id, was, []string{"a"}, 1, 2, true); err != nil {
		t.Fatal(err)
	}
	link, _ := l.Link(id)
	if !link.Unsent || link.Title != "Night run" || link.Files != 1 || link.Missing != 2 {
		t.Errorf("sent the mix before an edit: %+v", link)
	}
	was, _ = l.Mix(id)
	if err := l.Sent(id, was, []string{"a", "b"}, 0, 0, false); err != nil {
		t.Fatal(err)
	}
	if link, _ := l.Link(id); !link.Unsent {
		t.Error("a send in part left nothing waiting")
	}
	if err := l.Sent(id, was, []string{"a", "b"}, 0, 0, true); err != nil {
		t.Fatal(err)
	}
	if link, _ := l.Link(id); link.Unsent || !slices.Equal(link.Sent, []string{"a", "b"}) {
		t.Errorf("sent whole: %+v", link)
	}
	// Linked to another playlist meanwhile, nothing is recorded.
	was.Link.Playlist = "PLother"
	if err := l.Sent(id, was, nil, 0, 0, true); !errors.Is(err, ErrNotLinked) {
		t.Errorf("another playlist's send: %v", err)
	}
}

// TestTakeBack gives a mix the tracks brought back from its playlist,
// unless it changed meanwhile, and tells no edit.
func TestTakeBack(t *testing.T) {
	l := open(t)
	a, b, c := tr("yt:a", media.SourceYouTube, "A"), tr("yt:b", media.SourceYouTube, "B"), tr("yt:c", media.SourceYouTube, "C")
	id, told := linkedMix(t, l, a, b)
	was, _ := l.Mix(id)
	if err := l.TakeBack(id, was, []media.Track{a, c}, []string{"a", "c"}); err != nil {
		t.Fatal(err)
	}
	now, _ := l.Mix(id)
	if !slices.Equal(trackIDs(now.Tracks), []string{"yt:a", "yt:c"}) || !slices.Equal(now.Link.Sent, []string{"a", "c"}) || now.Link.Unsent || len(told()) != 0 {
		t.Errorf("brought back: %q, %+v, told %q", trackIDs(now.Tracks), now.Link, told())
	}
	if err := l.TakeBack(id, was, []media.Track{b}, []string{"b"}); !errors.Is(err, ErrMixChanged) {
		t.Errorf("from a mix that changed: %v", err)
	}
	if err := l.Unlink(id); err != nil {
		t.Fatal(err)
	}
	if _, ok := l.Link(id); ok {
		t.Error("still linked")
	}
	if err := l.Unlink(id); !errors.Is(err, ErrNotLinked) {
		t.Errorf("unlinked twice: %v", err)
	}
	if err := l.TakeBack(id, now, nil, nil); !errors.Is(err, ErrNotLinked) {
		t.Errorf("brought back unlinked: %v", err)
	}
	// Deleting a mix takes its link with it.
	id, _ = linkedMix(t, l, a)
	if err := l.DeletePlaylist(id); err != nil {
		t.Fatal(err)
	}
	if linked, _ := l.LinkedMixes(); len(linked) != 0 {
		t.Errorf("linked after a delete: %q", linked)
	}
}
