package app

// Giving way to other apps' sound (#670): the services the player reads it
// through (player.OtherSounds). Windows reads the audio sessions of the
// device MixMusic plays on and of the default communications device;
// macOS which processes run an output stream, and Linux which streams play
// on the sound server's device MixMusic plays on (#671), all through
// output.WatchOtherSound. The reading leaves out MixMusic's own sound: its
// process and everything it started, WebView2 and its audio process among
// them, and the WebKit GPU process macOS holds MixMusic responsible for,
// read again at each listing, and the Spotify app of this computer while a
// Spotify Connect device plays on it, which is MixMusic's too, or pausing
// would loop. Linux knows MixMusic's streams by their name, and the
// Spotify app's by its own.

import (
	"os"
	"runtime"
	"strings"

	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/spotify"
)

var _ player.OtherSounds = playerServices{}

// WatchOtherSound reads what other apps play, while the settings say so on
// a system that can.
func (s playerServices) WatchOtherSound(fn func(player.Heard)) (func(), error) {
	a := s.a
	if !settings.OtherAppsSupported || onPhone {
		return nil, output.ErrNoOtherSound
	}
	return output.WatchOtherSound(output.WatchOptions{
		Device:      func() string { return a.settings.Get().OutputDevice.ID },
		Exclude:     a.ownProcesses,
		ExcludeApps: a.ownApps,
		Changed:     func(o output.OtherSound) { fn(player.Heard{Sound: o.Sound, Call: o.Call}) },
	})
}

// PlaysHere reports whether what st plays comes out of this computer: not a
// cast device, a Spotify Connect device elsewhere, or the music of a room
// that others share, whose host's track a guest plays as it follows, and
// whose guests hear what the host plays. A Spotify Connect device counts
// while it is this computer's own Spotify app. Exclusive mode (#658)
// changes none of it: the device taken to itself has no other app's
// session, and the communications device is still read.
func (s playerServices) PlaysHere(st player.State) bool {
	switch {
	case st.Remote, s.a.sharesMusic():
		return false
	case st.Source != nil && st.Source.Mode == player.ModeConnect:
		return s.a.connectHere.Load()
	}
	return true
}

// sharesMusic reports whether the music is a room's: this computer follows
// a host, or hosts a room whose guests are in it.
func (a *App) sharesMusic() bool {
	if a.room.following.Load() {
		return true
	}
	h := a.hostedRoom()
	if h == nil {
		return false
	}
	for _, m := range membersOf(h.server.Members()) {
		if m.Here {
			return true
		}
	}
	return false
}

// spotifyApp is how the system names the Spotify app: its executable on
// Windows, its bundle's identifier on macOS, and the binary its sound
// server's streams name on Linux.
var spotifyApp = map[string]string{"windows": "Spotify.exe", "darwin": "com.spotify.client", "linux": "spotify"}[runtime.GOOS]

// ownProcesses returns the processes whose sound is MixMusic's: its own,
// and those it started or macOS holds it responsible for, its web views'
// audio among them.
func (a *App) ownProcesses() map[uint32]bool {
	procs := processes()
	roots := []uint32{uint32(os.Getpid())}
	if web := webViewAudio(procs); web != 0 {
		roots = append(roots, web)
	}
	if a.connectHere.Load() {
		if app := rootNamed(procs, spotifyApp); app != 0 {
			roots = append(roots, app)
		}
	}
	return treeOf(procs, roots...)
}

// ownApps returns the apps whose sound is MixMusic's, by name, where the
// system tells streams by app (Linux): the Spotify app, while Spotify
// Connect plays on it.
func (a *App) ownApps() []string {
	if a.connectHere.Load() {
		return []string{spotifyApp}
	}
	return nil
}

// treeOf returns the processes of roots and all that descend from them.
func treeOf(procs []proc, roots ...uint32) map[uint32]bool {
	tree := make(map[uint32]bool, len(roots))
	for _, r := range roots {
		tree[r] = true
	}
	for grew := true; grew; {
		grew = false
		for _, p := range procs {
			if !tree[p.pid] && tree[p.parent] && p.pid != 0 {
				tree[p.pid] = true
				grew = true
			}
		}
	}
	return tree
}

// isThisComputer reports whether the Spotify Connect device d is the
// Spotify app of this computer: a computer, of a name this one has, its
// host name or, on macOS, the name Sharing gives it, which the Spotify app
// takes there.
func isThisComputer(d spotify.Device) bool {
	if !strings.EqualFold(d.Type, "Computer") {
		return false
	}
	host, _ := os.Hostname()
	for _, name := range []string{host, strings.TrimSuffix(host, ".local"), sharingName()} {
		if name != "" && strings.EqualFold(d.Name, name) {
			return true
		}
	}
	return false
}
