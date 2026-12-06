package app

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// TestFloatingShows shows the floating lyrics while the setting is on,
// the main window is open and a track is loaded, and else not: they alone
// never keep MixMusic running.
func TestFloatingShows(t *testing.T) {
	loaded := player.State{Queue: []player.Item{{Track: media.Track{ID: "yt:1"}}}, Index: 0}
	for _, c := range []struct {
		name     string
		on, main bool
		st       player.State
		want     bool
	}{
		{"a track loaded", true, true, loaded, true},
		{"nothing to play", true, true, player.State{Index: -1}, false},
		{"turned off", false, true, loaded, false},
		{"the main window closed", true, false, loaded, false},
	} {
		if got := floatingShows(c.on, c.main, c.st); got != c.want {
			t.Errorf("%s: shows %v", c.name, got)
		}
	}
}

// TestFloatingFromOutside shows and hides the floating lyrics, and locks
// and unlocks them, from the global shortcuts and from the tray icon's
// menu: checks there, but on Linux, whose menu is made once and says no
// state.
func TestFloatingFromOutside(t *testing.T) {
	a := newQuietApp(t, nil)
	get := func() (on, locked bool) {
		s := (&Preferences{a}).Get()
		return s.FloatingLyrics, s.FloatingLyricsLocked
	}
	a.globalCommand("view.floatingLyrics")
	a.globalCommand("view.floatingLyricsLock")
	if on, locked := get(); !on || !locked {
		t.Fatalf("the global shortcuts left them on %v, locked %v", on, locked)
	}
	show, lock := "Floating lyrics", "Lock floating lyrics"
	if runtime.GOOS == "linux" {
		show, lock = "Show or hide floating lyrics", "Lock or unlock floating lyrics"
	}
	items := a.trayMenu()
	mini := -1
	for i, it := range items {
		if it.Label == "Mini player" {
			mini = i
		}
	}
	if mini < 0 || mini+2 >= len(items) || items[mini+1].Label != show || items[mini+2].Label != lock {
		t.Fatalf("the tray's menu doesn't have them after the mini player: %+v", items)
	}
	if runtime.GOOS != "linux" && (!items[mini+1].Checked || !items[mini+2].Checked) {
		t.Error("the tray's menu doesn't check them")
	}
	items[mini+1].Click(nil, nil)
	items[mini+2].Click(nil, nil)
	if on, locked := get(); on || locked {
		t.Errorf("the tray's menu left them on %v, locked %v", on, locked)
	}
}

// TestFloatingClosedByUser turns the floating lyrics off once their window
// closes otherwise than by the app, which would open it again at the
// player's next event; and leaves them on when the app closes it, as the
// main window closes or MixMusic quits.
func TestFloatingClosedByUser(t *testing.T) {
	a := newQuietApp(t, nil)
	on := func() bool { return (&Preferences{a}).Get().FloatingLyrics }
	a.toggleFloatingLyrics()
	mine, theirs := &mygo.Window{}, &mygo.Window{}
	a.floating.closing = mine
	a.floatingClosed(mine)
	if !on() || a.floating.closing != nil {
		t.Fatal("closed by the app, they turned off")
	}
	a.quitting.Store(true)
	a.floatingClosed(theirs)
	if !on() {
		t.Fatal("closed as MixMusic quits, they turned off")
	}
	a.quitting.Store(false)
	a.floating.win = theirs
	a.floatingClosed(theirs)
	if on() || a.floating.win != nil {
		t.Error("closed otherwise, they stay on")
	}
}
