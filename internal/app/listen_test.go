package app

import (
	"math"
	"os"
	"testing"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/player"
)

// TestListenerFollows hears MixMusic's own process tree, whose webview
// plays Spotify, while Spotify plays in MixMusic, the Spotify app while it
// plays on Spotify Connect, and nothing otherwise, and has the analyser
// read the tap while the track plays outside the engine.
func TestListenerFollows(t *testing.T) {
	for _, c := range []struct {
		name    string
		st      player.State
		want    hearing
		outside bool
	}{
		{"spotify in mixmusic", player.State{Playing: true, Source: &player.Source{Mode: player.ModeSpotify}}, hearMixMusic, true},
		{"spotify connect", player.State{Playing: true, Source: &player.Source{Mode: player.ModeConnect}}, hearSpotifyApp, true},
		{"paused", player.State{Source: &player.Source{Mode: player.ModeSpotify}}, hearNothing, true},
		{"the engine", player.State{Playing: true, Source: &player.Source{Mode: player.ModeStream}}, hearNothing, false},
		{"not prepared yet", player.State{Playing: true}, hearNothing, false},
	} {
		// No goroutine: the listener only decides what to hear.
		l := &listener{tap: audio.NewTap(), wake: make(chan struct{}, 1)}
		l.follow(c.st)
		if l.want != c.want || l.outside.Load() != c.outside {
			t.Errorf("%s: hears %d, outside %v; want %d, %v", c.name, l.want, l.outside.Load(), c.want, c.outside)
		}
	}
}

// TestChildNamed finds the browser process of MixMusic's webview: its
// child, whose own children play, as WebView2's audio service.
func TestChildNamed(t *testing.T) {
	own := uint32(os.Getpid())
	procs := []proc{
		{pid: 50, parent: 7, name: "msedgewebview2.exe"}, // another app's
		{pid: 60, parent: own, name: "msedgewebview2.exe"},
		{pid: 61, parent: 60, name: "msedgewebview2.exe"}, // its audio service
	}
	if got := childNamed(procs, own, "msedgewebview2.exe"); got != 60 {
		t.Errorf("MixMusic's webview is process %d, want 60", got)
	}
	if got := childNamed(procs[:1], own, "msedgewebview2.exe"); got != 0 {
		t.Errorf("without a webview of MixMusic's, found process %d", got)
	}
}

// TestRootNamed finds the process of an app whose parent isn't the app,
// whose tree holds the app's other processes.
func TestRootNamed(t *testing.T) {
	procs := []proc{
		{pid: 4, parent: 0, name: "System"},
		{pid: 30, parent: 20, name: "Spotify.exe"},
		{pid: 20, parent: 10, name: "Spotify.exe"},
		{pid: 10, parent: 4, name: "explorer.exe"},
		{pid: 31, parent: 20, name: "spotify.exe"},
	}
	if got := rootNamed(procs, "Spotify.exe"); got != 20 {
		t.Errorf("the Spotify app is process %d, want 20", got)
	}
	if got := rootNamed(procs[:1], "Spotify.exe"); got != 0 {
		t.Errorf("without the Spotify app, found process %d", got)
	}
	// On macOS, an app opened is the process macOS holds responsible for
	// it, its parent in Core Audio's list, and its helpers are its own.
	mac := []proc{
		{pid: 51, parent: 50, name: "com.spotify.client.helper"},
		{pid: 50, parent: 50, name: "com.spotify.client"},
		{pid: 60, parent: 60, name: "com.apple.Music"},
	}
	if got := rootNamed(mac, "com.spotify.client"); got != 50 {
		t.Errorf("the Spotify app that is its own parent is process %d, want 50", got)
	}
	if tree := treeOf(mac, 50); !tree[51] || tree[60] {
		t.Errorf("the Spotify app's tree: %v", tree)
	}
}

// TestBeatOfOutside finds the beats of the listener's tap while the track
// plays outside the engine, which has it hear, and of the engine otherwise.
func TestBeatOfOutside(t *testing.T) {
	a := &App{}
	l := &listener{tap: audio.NewTap()}
	a.listen.Store(l)
	// A tenth of a second of a low note, from silence.
	frames := make([]float32, 2*audio.Rate/10)
	for i := range len(frames) / 2 {
		v := float32(0.5 * math.Sin(2*math.Pi*60*float64(i)/audio.Rate))
		frames[2*i], frames[2*i+1] = v, v
	}
	l.tap.Write(frames)
	p := &Player{a: a}
	if p.Beat(&audio.Beats{}) || l.reading() {
		t.Error("in the engine, which plays nothing, a beat hits, or the listener is asked for one")
	}
	l.outside.Store(true)
	var b audio.Beats
	if !p.Beat(&b) || !l.reading() {
		t.Error("outside the engine, no beat hits, or the listener isn't asked to hear")
	}
	if p.Beat(&b) {
		t.Error("the same beat hits again")
	}
	if e := a.native; e != nil {
		e.Close()
	}
}

// TestNativeAnalyserOfOutside reads the listener's tap while the track
// plays outside the engine, and the engine's analyser otherwise.
func TestNativeAnalyserOfOutside(t *testing.T) {
	a := &App{}
	l := &listener{tap: audio.NewTap()}
	a.listen.Store(l)
	frames := make([]float32, 2*audio.FFTSize)
	for i := range audio.FFTSize {
		v := float32(0.01 * math.Sin(2*math.Pi*8*float64(i)/audio.FFTSize))
		frames[2*i], frames[2*i+1] = v, v
	}
	for range 20 {
		l.tap.Write(frames)
	}
	p := &Player{a: a}
	loud := func(bytes []int) bool {
		for _, b := range bytes {
			if b > 0 {
				return true
			}
		}
		return false
	}
	l.outside.Store(true)
	if got := p.NativeAnalyser(false, false); !loud(got.Bytes) {
		t.Errorf("outside the engine, the analyser hears nothing of the tap: %v", got.Bytes)
	}
	l.outside.Store(false)
	if got := p.NativeAnalyser(false, false); loud(got.Bytes) {
		t.Errorf("in the engine, the analyser hears the tap: %v", got.Bytes)
	}
	if e := a.native; e != nil {
		e.Close()
	}
}
