package app

import (
	"errors"
	"slices"
	"testing"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestPhoneNewEpisodeNotice tells of a show's new episodes on a phone too
// (#1304), while New episodes is on, and not when it is off.
func TestPhoneNewEpisodeNotice(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	a := newQuietApp(t, nil)
	var shown []string
	wasShow := showNote
	showNote = func(n *mygo.Notification) error { shown = append(shown, n.ID()); return nil }
	t.Cleanup(func() { showNote = wasShow })

	show, found := media.Ref{ID: "yt:MPSPa", Name: "Show a"}, []media.Track{{ID: "yt:a1", Title: "Episode a1"}}
	a.tellNewEpisodes(show, found)
	if want := []string{"new-episodes:yt:MPSPa"}; !slices.Equal(shown, want) {
		t.Errorf("on a phone, notified %v, not %v", shown, want)
	}
	if err := a.settings.Update(func(s *settings.Settings) error { s.NewEpisodeNotices = false; return nil }); err != nil {
		t.Fatal(err)
	}
	a.tellNewEpisodes(show, found)
	if len(shown) != 1 {
		t.Errorf("notified %v with New episodes off", shown)
	}
}

// TestAllowNotifications shows a silent notification to have the system ask
// for leave, and takes it away again; a refusal comes back as the error.
func TestAllowNotifications(t *testing.T) {
	a := newQuietApp(t, nil)
	var shown, removed []string
	var refuse error
	wasShow, wasRemove := showNote, removeNote
	showNote = func(n *mygo.Notification) error { shown = append(shown, n.ID()); return refuse }
	removeNote = func(n *mygo.Notification) { removed = append(removed, n.ID()) }
	t.Cleanup(func() { showNote, removeNote = wasShow, wasRemove })

	if err := (&Preferences{a}).AllowNotifications(); err != nil {
		t.Fatal(err)
	}
	if want := []string{"allow-notifications"}; !slices.Equal(shown, want) || !slices.Equal(removed, want) {
		t.Errorf("shown %v and removed %v, want %v", shown, removed, want)
	}
	refuse, removed = errors.New("mygo: notifications are not allowed"), nil
	if err := (&Preferences{a}).AllowNotifications(); err == nil || len(removed) != 0 {
		t.Errorf("refused: error %v, removed %v", err, removed)
	}
}
