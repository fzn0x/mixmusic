package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/lyrics"
)

// tester is a window of the shell, without one.
func tester(t *testing.T, s *shell) *ui.Tester { return testerOf(t, s, 1280, 820) }

// testerOf is a window of the shell of a size.
func testerOf(t testing.TB, s *shell, w, h int) *ui.Tester {
	t.Helper()
	for _, key := range []string{"home:spotify", "home:youtube", "explore", "charts"} {
		s.loads[key] = &loaded[[]media.Shelf]{done: true}
	}
	// A phone's Search shows the moods too.
	if _, ok := s.loads["moods"]; !ok {
		s.loads["moods"] = &loaded[[]youtube.MoodGroup]{done: true}
	}
	// About asks GitHub for the newest release, unless the test tells it.
	if _, ok := s.loads["release"]; !ok {
		s.loads["release"] = &loaded[app.Release]{done: true}
	}
	tt := newTester(t, s, s.view, float32(w), float32(h))
	tt.Frame()
	return tt
}

// show shows the page at path, once its transition ends.
func show(s *shell, tt *ui.Tester, path string) {
	s.navigate(path)
	drain(s)
	tt.Frame()
	tt.Advance(time.Second)
}

// click clicks what shows or is labeled label, scrolling the page to it
// first when it's out of view (reveal), as a user would.
func click(t *testing.T, s *shell, tt *ui.Tester, label string) {
	t.Helper()
	err := tt.Click(label)
	if err != nil && reveal(tt, label) {
		err = tt.Click(label)
	}
	if err != nil {
		t.Fatalf("clicking %q: %v; the window shows %q", label, err, tt.Texts())
	}
	drain(s)
	tt.Frame()
}

func TestNavigation(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	for _, n := range []struct{ label, path string }{
		{"library", "/library"}, {"stats", "/stats"}, {"settings", "/settings"}, {"explore", "/explore"}, {"home", "/"},
	} {
		click(t, s, tt, n.label)
		if got := s.router.Path(); got != n.path {
			t.Errorf("clicking %s went to %q", n.label, got)
		}
	}
	click(t, s, tt, "Back")
	if got := s.router.Path(); got != "/explore" {
		t.Errorf("back went to %q", got)
	}
}

func TestTransportClicks(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	click(t, s, tt, "Pause")
	s.settle(t, func(st player.State) bool { return !st.Playing })
	tt.Frame()
	tt.Key(0, ui.KeySpace)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt.Frame()
	click(t, s, tt, "Next")
	s.settle(t, func(st player.State) bool { return st.Index == 1 })
	tt.Frame()
	click(t, s, tt, "Shuffle")
	s.settle(t, func(st player.State) bool { return st.Shuffle })
	tt.Frame()
	click(t, s, tt, "Repeat: off")
	s.settle(t, func(st player.State) bool { return st.Repeat == player.RepeatAll })
	tt.Frame()
	if !tt.HasText(testTracks[1].Title) {
		t.Errorf("the window doesn't show what plays: %q", tt.Texts())
	}
}

// TestLoadingControls can't pause or move a track that loads: the engine
// holds its stream, but its audio hasn't come yet. Once it sounds, they
// work again.
func TestLoadingControls(t *testing.T) {
	s := newTestShell(t)
	held := testTrack("yt:quiet1", "Held back", "M83", "Hurry Up, We're Dreaming", media.SourceYouTube)
	s.p.PlayTracks([]media.Track{held}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Loading })
	tt := tester(t, s)
	// The play button tells it loads; it and the position take no click,
	// in the middle of the track, and the keys do nothing either.
	click(t, s, tt, "Loading")
	click(t, s, tt, "Seek")
	tt.Key(0, ui.KeyRight)
	tt.Key(0, ui.KeySpace)
	drain(s)
	time.Sleep(20 * time.Millisecond)
	drain(s)
	if st := s.p.State(); !st.Playing || !st.Loading || st.Position != 0 {
		t.Errorf("the track that loads was paused or moved: playing %v, loading %v, at %v", st.Playing, st.Loading, st.Position)
	}
	s.p.Time(250*time.Millisecond, 200*time.Second)
	s.settle(t, func(st player.State) bool { return !st.Loading })
	tt.Frame()
	click(t, s, tt, "Pause")
	s.settle(t, func(st player.State) bool { return !st.Playing })
}

// TestArrowKeys changes the volume with up and down and seeks with left
// and right, without a shortcut set, but not while the search box has the
// keys for its caret, nor in the mini player (#38).
func TestArrowKeys(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.p.SetVolume(0.5)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Volume == 0.5 })
	tt := tester(t, s)
	press := func(key ui.Key, ok func(player.State) bool) {
		t.Helper()
		tt.Key(0, key)
		s.settle(t, ok)
		tt.Frame()
	}
	press(ui.KeyUp, func(st player.State) bool { return st.Volume > 0.54 })
	press(ui.KeyDown, func(st player.State) bool { return st.Volume < 0.51 })
	press(ui.KeyRight, func(st player.State) bool { return st.Position >= 10*time.Second })
	press(ui.KeyLeft, func(st player.State) bool { return st.Position < 10*time.Second })

	before := s.p.State()
	tt.Click("Search")
	for _, key := range []ui.Key{ui.KeyUp, ui.KeyDown, ui.KeyLeft, ui.KeyRight} {
		tt.Key(0, key)
	}
	drain(s)
	if st := s.p.State(); st.Volume != before.Volume || st.Position != before.Position {
		t.Errorf("the arrows in the search box changed the volume to %v and the position to %v", st.Volume, st.Position)
	}

	mini := newTester(t, s, s.miniView, 420, 132)
	mini.Frame()
	for _, key := range []ui.Key{ui.KeyUp, ui.KeyDown, ui.KeyLeft, ui.KeyRight} {
		mini.Key(0, key)
	}
	drain(s)
	if st := s.p.State(); st.Volume != before.Volume || st.Position != before.Position {
		t.Errorf("the arrows in the mini player changed the volume to %v and the position to %v", st.Volume, st.Position)
	}
}

func TestQueuePanel(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	// The queue lists what plays next.
	for _, tr := range testTracks[1:] {
		if !tt.HasText(tr.Title) {
			t.Fatalf("the queue doesn't list %s: %q", tr.Title, tt.Texts())
		}
	}
	click(t, s, tt, "Play "+testTracks[3].Title)
	s.settle(t, func(st player.State) bool { return st.Index == 3 })
	tt.Frame()
	click(t, s, tt, "Clear the queue")
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 4 })
	tt.Frame()
	click(t, s, tt, "Close up next")
	if s.panel.Peek() != "" {
		t.Error("the queue didn't close")
	}
}

// aiPlayer is testPlayer whose app knows the labels of YouTube: it labels
// the tracks of ai as made with AI, and its settings skip them.
type aiPlayer struct {
	testPlayer
	ai map[string]bool
}

func (p aiPlayer) Settings() settings.Settings {
	s := settings.Default()
	s.SkipAI = true
	return s
}

func (p aiPlayer) KnownLabel(t media.Track) player.Label {
	if p.ai[t.ID] {
		return player.LabelAI
	}
	return player.LabelNone
}

func (p aiPlayer) Label(_ context.Context, t media.Track, _ bool) player.Label {
	return p.KnownLabel(t)
}

// TestQueueMadeWithAI mutes the entries of the queue the player passes
// over, and says why after their artists: one YouTube labels as made with
// AI, one the user dislikes. It names the track that plays next; a click
// still plays one (#97).
func TestQueueMadeWithAI(t *testing.T) {
	s := newTestShellWith(t, nil, func(a *app.App) player.Services {
		return aiPlayer{testPlayer: testPlayer{a: a}, ai: map[string]bool{"yt:3": true}}
	}, player.Saved{Tracks: testTracks, Index: 1})
	s.settle(t, func(st player.State) bool { return len(st.Queue) > 2 && st.Queue[2].Skip == player.SkipMadeWithAI })
	s.p.Disliked(testTracks[4].ID, true)
	s.p.Play()
	s.settle(t, func(st player.State) bool {
		return st.Playing && st.Index == 1 && st.Queue[4].Skip == player.SkipDisliked
	})
	tt := tester(t, s)
	if !tt.HasText("deadmau5 · made with AI") || !tt.HasText("Burial · skipped") {
		t.Errorf("the queue doesn't say why it passes over Strobe and Archangel: %q", tt.Texts())
	}
	if tt.HasText("Aphex Twin · made with AI") || tt.HasText("Aphex Twin · skipped") {
		t.Error("a track it plays says it's passed over")
	}
	s.panel.Set("")
	tt.Frame()
	if !tt.HasText("next · Windowlicker - Aphex Twin") {
		t.Errorf("the player bar doesn't name what plays next: %q", tt.Texts())
	}
	s.panel.Set("queue")
	tt.Frame()
	click(t, s, tt, "Play "+testTracks[2].Title)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Index == 2 })
}

// TestAlbumPlayPastAI has an album's play button pass over its first
// track, which YouTube labels as made with AI, and its row play it (#97).
func TestAlbumPlayPastAI(t *testing.T) {
	s := newTestShellWith(t, nil, func(a *app.App) player.Services {
		return aiPlayer{testPlayer: testPlayer{a: a}, ai: map[string]bool{"yt:1": true}}
	}, player.Saved{})
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: media.Album{ID: "al-x", Title: "Mezzanine", Tracks: testTracks[:3]}}
	tt := tester(t, s)
	show(s, tt, "/album/al-x")
	click(t, s, tt, "play")
	s.settle(t, func(st player.State) bool { return st.Playing && st.Index == 1 })
	tt.Frame()
	click(t, s, tt, "Play "+testTracks[0].Title)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Index == 0 && st.Queue[0].Track.ID == "yt:1" })
}

// TestUpdateOffer offers what this copy can do with a new version, install
// it or download what replaces it, and what's new.
func TestUpdateOffer(t *testing.T) {
	s := newTestShell(t)
	s.setOffer(&app.Release{Version: "9.9.9", Newer: true, Page: "https://github.com/fzn0x/mixmusic/releases/tag/v9.9.9",
		Download: "https://github.com/fzn0x/mixmusic/releases/download/v9.9.9/mixmusic-9.9.9-linux-amd64.deb",
		File:     "mixmusic-9.9.9-linux-amd64.deb"})
	tt := tester(t, s)
	u := s.svc.System.Updates()
	act := downloadLabel(u.Kind)
	if u.Enabled {
		act = "install 9.9.9"
	}
	for _, text := range []string{"mixmusic 9.9.9 is out", "what's new", "later", "skip this version", act} {
		if !tt.HasText(text) {
			t.Errorf("the offer doesn't show %q: %q", text, tt.Texts())
		}
	}
	if !u.Enabled && tt.HasText("install 9.9.9") {
		t.Error("a copy that can't replace itself offers to install")
	}
}

func TestReplacing(t *testing.T) {
	if got := replacing("deb", "m.deb"); !strings.Contains(got, "sudo apt install ./m.deb") {
		t.Errorf("the .deb says %q", got)
	}
	if got := downloadLabel("appimage"); got != "download the AppImage" {
		t.Errorf("the AppImage's download is %q", got)
	}
	if got := downloadLabel("unknown"); got != "download it" {
		t.Errorf("an unknown kind's download is %q", got)
	}
	// A Flatpak installs the next bundle over itself, where the release
	// has one for its processor.
	if got := replacing("flatpak", "m.flatpak"); !strings.Contains(got, "flatpak install ./m.flatpak") {
		t.Errorf("the Flatpak says %q", got)
	}
	if got := replacing("flatpak", ""); got != "" {
		t.Errorf("a Flatpak without a bundle to install says %q", got)
	}
	// The AUR's package updates with the system, and offers no download.
	if got := replacing("pacman", ""); !strings.Contains(got, "yay -Syu") {
		t.Errorf("the AUR's package says %q", got)
	}
	if got := downloadLabel("flatpak"); got != "download the Flatpak" {
		t.Errorf("the Flatpak's download is %q", got)
	}
	if got, _ := buildName("flatpak"); got != "Flatpak" {
		t.Errorf("About calls a Flatpak %q", got)
	}
}

// A Flatpak's sandbox has Node.js for yt-dlp, and sees nothing of the
// system's: the tools' rows say so.
func TestToolsInFlatpak(t *testing.T) {
	none := tools.Tool{}
	if got := jsRuntimeHelp(none, false); !strings.Contains(got, "Install one") {
		t.Errorf("without a runtime: %q", got)
	}
	if got := jsRuntimeHelp(none, true); !strings.Contains(got, "choose Find one") || strings.Contains(got, "Install one") {
		t.Errorf("in a Flatpak, without the chosen runtime: %q", got)
	}
	node := tools.Tool{Found: true, Name: "node", Version: "v24.22.2"}
	if got := jsRuntimeHelp(node, true); !strings.HasPrefix(got, "node v24.22.2 · ") {
		t.Errorf("in a Flatpak, with its Node.js: %q", got)
	}
	if got := ownYTDLPHelp(true); !strings.Contains(got, "~/.var/app/io.github.fzn0x.mixmusic") {
		t.Errorf("in a Flatpak, Own yt-dlp says %q", got)
	}
	if got := ownYTDLPHelp(false); strings.Contains(got, "Flatpak") {
		t.Errorf("outside a Flatpak, Own yt-dlp says %q", got)
	}
}

// TestQueueMenu plays an entry of the queue from its menu, keeping the
// queue, as a double click does, and takes one out.
func TestQueueMenu(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	choose := func(title string, item ...string) {
		t.Helper()
		if err := tt.RightClick(title); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(item...); err != nil {
			t.Fatalf("%v: the menu holds %q", err, tt.Menu())
		}
		tt.Frame()
	}
	choose(testTracks[3].Title, "Play")
	s.settle(t, func(st player.State) bool { return st.Index == 3 })
	if n := len(s.p.State().Queue); n != len(testTracks) {
		t.Errorf("playing from the menu left %d tracks in the queue, of %d", n, len(testTracks))
	}
	tt.Frame()
	choose(testTracks[5].Title, "Remove from the queue")
	s.settle(t, func(st player.State) bool { return len(st.Queue) == len(testTracks)-1 })
}

// TestNowPlayingRelated shows what YouTube Music relates to the track
// under the player, and nothing for a track it relates nothing to.
func TestNowPlayingRelated(t *testing.T) {
	s := newTestShell(t)
	lua := testTrack("yt:9", "Lua", "Bright Eyes", "I'm Wide Awake, It's Morning", media.SourceYouTube)
	s.loads["related-"+testTracks[0].ID] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{
		{Title: "you might also like", Items: []media.Item{{Kind: media.ItemTrack, Track: &lua}}},
	}}
	s.panel.Set("")
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	// The shelf is below the fold of a window of the usual size.
	tt := testerOf(t, s, 1280, 1800)
	show(s, tt, "/now-playing")
	if !tt.HasText("you might also like") || !tt.HasText("Lua") {
		t.Fatalf("no related shelf: %q", tt.Texts())
	}
	s.p.Next()
	s.settle(t, func(st player.State) bool { return st.Index == 1 })
	tt.Frame()
	tt.Advance(time.Second)
	if tt.HasText("you might also like") {
		t.Error("the shelf of the track before stays")
	}
}

// TestLyricsTwice shows the lyrics on the now playing page and in the side
// panel at once, each in a list of its own.
func TestLyricsTwice(t *testing.T) {
	s := newTestShell(t)
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "LRCLIB",
		Lines: []lyrics.Line{{TimeMs: 0, Text: "Paper boats on the river"}, {TimeMs: 60000, Text: "Carry what the morning said"}}}}
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 1800)
	show(s, tt, "/now-playing")
	s.open("/lyrics")
	tt.Frame()
	tt.Advance(time.Second)
	n := 0
	for _, text := range tt.Texts() {
		if text == "Paper boats on the river" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("the lyrics show %d times, not on the page and in the panel", n)
	}
}

// TestLyricsCredit credits Unison's lyrics as Unison asks: Unison, linked
// to the song's page there, and who submitted them, linked to theirs.
// LRCLIB's lyrics are credited by name.
func TestLyricsCredit(t *testing.T) {
	s := newTestShell(t)
	key := "lyrics:" + testTracks[0].ID
	song, curator := "https://unison.betterlyrics.org/song/abcdefghijk", "https://unison.betterlyrics.org/curator/0f1e2d3c"
	s.loads[key] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "Unison", SourceURL: song,
		By: "Harbour Keeper", ByURL: curator, Lines: []lyrics.Line{{TimeMs: 0, Text: "Paper kites"}}}}
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 900)
	s.open("/lyrics")
	redraw(s)
	if !tt.HasText("lyrics from Unison · submitted by Harbour Keeper") {
		t.Errorf("Unison's credit: %q", tt.Texts())
	}
	for _, link := range []struct{ label, url string }{{"Unison", song}, {"Harbour Keeper", curator}} {
		if err := tt.Click(link.label); err != nil {
			t.Fatalf("the credit's link %q: %v", link.label, err)
		}
		tt.Frame()
		if got := tt.OpenedURLs(); !slices.Contains(got, link.url) {
			t.Errorf("%q opened %q, want %q", link.label, got, link.url)
		}
	}
	s.loads[key] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "LRCLIB", Lines: []lyrics.Line{{TimeMs: 0, Text: "Paper kites"}}}}
	redraw(s)
	if !tt.HasText("lyrics from LRCLIB") || tt.HasText("submitted by") {
		t.Errorf("LRCLIB's credit: %q", tt.Texts())
	}
}

// TestLyricsTryAgain asks for lyrics that failed to load again, and offers
// nothing to try again for a track without lyrics.
func TestLyricsTryAgain(t *testing.T) {
	s := newTestShell(t)
	key := "lyrics:" + testTracks[0].ID
	failed := &loaded[lyrics.Lyrics]{done: true, err: fmt.Errorf("Lyrics can't be loaded right now: %w", lyrics.ErrUnavailable)}
	s.loads[key] = failed
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 900)
	s.open("/lyrics")
	redraw(s)
	if !tt.HasText("Lyrics can't be loaded right now: lyrics: LRCLIB isn't answering") || !tt.HasText("try again") {
		t.Fatalf("the failure shows %q", tt.Texts())
	}
	click(t, s, tt, "try again")
	if s.loads[key] == failed {
		t.Error("try again didn't ask for the lyrics again")
	}

	s.loads[key] = &loaded[lyrics.Lyrics]{done: true, err: fmt.Errorf("No lyrics found for this track: %w", lyrics.ErrNotFound)}
	redraw(s)
	if !tt.HasText("No lyrics found for this track: lyrics: not found") || tt.HasText("try again") {
		t.Errorf("a track without lyrics shows %q", tt.Texts())
	}

	// LRCLIB was too busy to look everywhere: trying again may find some.
	s.loads[key] = &loaded[lyrics.Lyrics]{done: true, err: fmt.Errorf("No lyrics found for this track: %w", lyrics.ErrNotFoundYet)}
	redraw(s)
	if !tt.HasText("try again") {
		t.Errorf("a track LRCLIB was too busy for shows %q", tt.Texts())
	}
}

// TestAlbumArtistLinks opens the page of an album's artist from its head.
func TestAlbumArtistLinks(t *testing.T) {
	s := newTestShell(t)
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: media.Album{ID: "al-x", Title: "Mezzanine",
		Artists: []media.Ref{{ID: "yt:UCneil", Name: "Neil Davidge"}}, Tracks: testTracks[:2]}}
	tt := tester(t, s)
	show(s, tt, "/album/al-x")
	click(t, s, tt, "Neil Davidge")
	if got := s.router.Path(); got != artistPath("yt:UCneil") {
		t.Errorf("the artist's link went to %q", got)
	}
}

// TestTrackMoreButton opens a track's menu from its row's button.
func TestTrackMoreButton(t *testing.T) {
	s := newTestShell(t)
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: media.Album{ID: "al-x", Title: "Mezzanine", Tracks: testTracks[:2]}}
	tt := tester(t, s)
	show(s, tt, "/album/al-x")
	click(t, s, tt, "More for "+testTracks[1].Title)
	if !slices.Contains(tt.Menu(), "Play next") {
		t.Errorf("the button opened %q", tt.Menu())
	}
}

// TestNewMix asks for a new mix's name, and makes it; from a track's menu,
// the track's title is the name to start from.
func TestNewMix(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	click(t, s, tt, "New mix")
	if s.naming.Peek() == nil {
		t.Fatal("New mix asked for no name")
	}
	tt.Type("late night drive")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	drain(s)
	tt.Frame()
	mixes := s.svc.Collection.Playlists()
	if len(mixes) != 1 || mixes[0].Title != "late night drive" {
		t.Fatalf("the mixes are %+v", mixes)
	}
	if got := s.router.Path(); got != playlistPath(mixes[0].ID) {
		t.Errorf("the new mix didn't open: %q", got)
	}
	s.newMixOf(testTracks[:1])
	tt.Frame()
	if s.naming.Peek() == nil || s.naming.Peek().value.Peek() != testTracks[0].Title {
		t.Fatalf("a track's new mix starts from %+v", s.naming)
	}
	tt.Key(0, ui.KeyEnter)
	drain(s)
	tt.Frame()
	if mixes := s.svc.Collection.Playlists(); len(mixes) != 2 {
		t.Errorf("the track's mix wasn't made: %+v", mixes)
	}
}

// TestNewYouTubePlaylist asks for a new YouTube Music playlist's name,
// from a track's menu, its title to start from, and from the library.
func TestNewYouTubePlaylist(t *testing.T) {
	s := newTestShell(t)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{YouTube: app.YouTubeAccount{SignedIn: true}}}
	s.loads["youtube:playlists"] = &loaded[[]media.Playlist]{done: true}
	s.loads["youtube:albums"] = &loaded[[]media.Album]{done: true}
	s.loads["youtube:artists"] = &loaded[[]media.Artist]{done: true}
	s.loads["youtube:liked"] = &loaded[media.Playlist]{done: true}
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: media.Album{ID: "al-x", Title: "Mezzanine", Tracks: testTracks[:2]}}
	tt := tester(t, s)
	show(s, tt, "/album/al-x")
	if err := tt.RightClick(testTracks[0].Title); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Add to YouTube Music playlist", "New playlist…"); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	tt.Frame()
	if s.naming.Peek() == nil || s.naming.Peek().value.Peek() != testTracks[0].Title || !strings.Contains(s.naming.Peek().title, "YouTube Music") {
		t.Fatalf("the new playlist asks %+v", s.naming)
	}
	s.naming.Set(nil)
	show(s, tt, "/library/youtube")
	click(t, s, tt, "new playlist")
	if s.naming.Peek() == nil || s.naming.Peek().value.Peek() != "" {
		t.Errorf("the library's new playlist asks %+v", s.naming)
	}
}

// TestAddToYouTubePlaylistListsYours lists the user's playlists on YouTube
// Music in a track's menu, for the track to go into one, and not those
// they saved.
func TestAddToYouTubePlaylistListsYours(t *testing.T) {
	s := newTestShell(t)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{YouTube: app.YouTubeAccount{SignedIn: true}}}
	s.loads["youtube:playlists"] = &loaded[[]media.Playlist]{done: true, value: []media.Playlist{
		{ID: "yt:PLmine", Title: "Late night", Source: media.SourceYouTube, Editable: true},
		{ID: "yt:PLtheirs", Title: "Chill", Source: media.SourceYouTube, Saved: true},
	}}
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: media.Album{ID: "al-x", Title: "Mezzanine", Tracks: testTracks[:2]}}
	tt := tester(t, s)
	show(s, tt, "/album/al-x")
	open := func() {
		t.Helper()
		if err := tt.RightClick(testTracks[0].Title); err != nil {
			t.Fatal(err)
		}
	}
	open()
	if err := tt.ChooseMenuItem("Add to YouTube Music playlist", "Chill"); err == nil {
		t.Error("a playlist the user saved takes tracks")
	}
	tt.CloseMenu()
	open()
	if err := tt.ChooseMenuItem("Add to YouTube Music playlist", "No playlists of yours"); err == nil || !strings.Contains(err.Error(), "no menu item") {
		t.Errorf("the submenu says the user has no playlists: %v", err)
	}
	tt.CloseMenu()
	open()
	if err := tt.ChooseMenuItem("Add to YouTube Music playlist", "Late night"); err != nil {
		t.Errorf("%v: the menu holds %q", err, tt.Menu())
	}
}

// listFor has YouTube answer the lists of the user's playlists of the test
// with what answer gives, and returns how many times it was asked.
func listFor(t *testing.T, answer func() ([]media.Playlist, error)) func() int {
	var (
		mu    sync.Mutex
		asked int
	)
	was := listOnYouTube
	listOnYouTube = func(*shell, context.Context) ([]media.Playlist, error) {
		mu.Lock()
		asked++
		mu.Unlock()
		return answer()
	}
	t.Cleanup(func() { listOnYouTube = was })
	return func() int {
		mu.Lock()
		defer mu.Unlock()
		return asked
	}
}

// youtubeOwn returns the user's playlists on YouTube Music as the shell
// keeps them, or nil before it asked for them.
func youtubeOwn(s *shell) *loaded[[]media.Playlist] {
	l, _ := s.loads["youtube:playlists"].(*loaded[[]media.Playlist])
	return l
}

// trackMenuChoice opens the menu of the first track shown and chooses
// what path leads to.
func trackMenuChoice(t *testing.T, tt *ui.Tester, path ...string) error {
	t.Helper()
	if err := tt.RightClick(testTracks[0].Title); err != nil {
		t.Fatal(err)
	}
	defer tt.CloseMenu()
	return tt.ChooseMenuItem(path...)
}

// TestYouTubePlaylistsAhead lists the user's playlists on YouTube Music
// the first time a track's menu opens (#260), as the system's menus show
// what they held as they opened: the window asks for them once signed
// in, once however many frames come, again once forgotten, and never
// signed out.
func TestYouTubePlaylistsAhead(t *testing.T) {
	asked := listFor(t, func() ([]media.Playlist, error) { return []media.Playlist{ownPlaylist, savedPlaylist}, nil })
	s := newTestShell(t)
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: media.Album{ID: "al-x", Title: "Mezzanine", Tracks: testTracks[:2]}}
	tt := tester(t, s)
	show(s, tt, "/album/al-x")
	if items := menuOf(t, tt, testTracks[0].Title); slices.Contains(items, "Add to YouTube Music playlist") {
		t.Errorf("signed out, the menu is %q", items)
	}
	for range 3 {
		tt.Frame()
	}
	if n := asked(); n != 0 || youtubeOwn(s) != nil {
		t.Fatalf("signed out, YouTube was asked %d times", n)
	}

	signIn := func() {
		t.Helper()
		s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{YouTube: app.YouTubeAccount{SignedIn: true}}}
		redraw(s)
		if youtubeOwn(s) == nil {
			t.Fatal("signed in, the window didn't ask for the user's playlists")
		}
		s.settle(t, func(player.State) bool { return youtubeOwn(s).done })
	}
	signIn()
	if err := trackMenuChoice(t, tt, "Add to YouTube Music playlist", "Loading your playlists…"); err == nil || !strings.Contains(err.Error(), "no menu item") {
		t.Errorf("the first menu says they load: %v", err)
	}
	if err := trackMenuChoice(t, tt, "Add to YouTube Music playlist", ownPlaylist.Title); err != nil {
		t.Errorf("the first menu doesn't list the user's playlist: %v", err)
	}
	for range 5 {
		tt.Frame()
	}
	drain(s)
	if n := asked(); n != 1 {
		t.Errorf("YouTube was asked %d times, not once", n)
	}

	// Forgotten, as signing in again or choosing another channel leaves
	// them, they're asked for again; signed out, they aren't.
	s.forget("youtube:playlists")
	signIn()
	if n := asked(); n != 2 {
		t.Errorf("forgotten, YouTube was asked %d times, not twice", n)
	}
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true}
	s.forget("youtube:playlists")
	for range 3 {
		tt.Frame()
	}
	if n := asked(); n != 2 || youtubeOwn(s) != nil {
		t.Errorf("signed out again, YouTube was asked %d times", n)
	}
}

// TestYouTubePlaylistsLate says the user's playlists on YouTube Music
// load in a track's menu only while the answer the window asked for is
// still to come, and that they couldn't when YouTube failed, which a menu
// opened then asks again for, once however many open meanwhile.
func TestYouTubePlaylistsLate(t *testing.T) {
	answers := make(chan error)
	asked := listFor(t, func() ([]media.Playlist, error) {
		if err := <-answers; err != nil {
			return nil, err
		}
		return []media.Playlist{ownPlaylist}, nil
	})
	s := newTestShell(t)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{YouTube: app.YouTubeAccount{SignedIn: true}}}
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: media.Album{ID: "al-x", Title: "Mezzanine", Tracks: testTracks[:2]}}
	tt := tester(t, s)
	show(s, tt, "/album/al-x")
	if err := trackMenuChoice(t, tt, "Add to YouTube Music playlist", "Loading your playlists…"); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Errorf("before the answer, the menu: %v", err)
	}
	answers <- errors.New("YouTube Music is busy")
	s.settle(t, func(player.State) bool { return youtubeOwn(s).done })
	if err := trackMenuChoice(t, tt, "Add to YouTube Music playlist", "Couldn't load your playlists"); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Errorf("once YouTube failed, the menu: %v", err)
	}
	if err := trackMenuChoice(t, tt, "Add to YouTube Music playlist", "No playlists of yours"); err == nil || !strings.Contains(err.Error(), "no menu item") {
		t.Errorf("once YouTube failed, the menu says the user has none: %v", err)
	}
	for range 3 {
		tt.Frame()
	}
	answers <- nil
	s.settle(t, func(player.State) bool { return youtubeOwn(s).err == nil })
	if n := asked(); n != 2 {
		t.Errorf("YouTube was asked %d times, not twice", n)
	}
	if err := trackMenuChoice(t, tt, "Add to YouTube Music playlist", ownPlaylist.Title); err != nil {
		t.Errorf("asked again, the menu: %v", err)
	}
}

// Playlists of a library on YouTube Music: one the user made, one they
// saved, and one that's neither.
var (
	ownPlaylist = media.Playlist{ID: "yt:PLmine", Source: media.SourceYouTube, Title: "Late night", Owner: "Ada",
		Deletable: true, Editable: true, Tracks: testTracks[:2], URL: "https://music.youtube.com/playlist?list=PLmine"}
	savedPlaylist = media.Playlist{ID: "yt:PLsaved", Source: media.SourceYouTube, Title: "Chill", Owner: "Lofi Girl", Saved: true}
	plainPlaylist = media.Playlist{ID: "yt:PLplain", Source: media.SourceYouTube, Title: "Shoegaze", Owner: "Someone"}
)

// youtubeLibraryOf signs the shell in to YouTube Music, whose library
// holds playlists, and nothing else.
func youtubeLibraryOf(s *shell, playlists ...media.Playlist) *loaded[[]media.Playlist] {
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{YouTube: app.YouTubeAccount{SignedIn: true}}}
	l := &loaded[[]media.Playlist]{done: true, value: playlists}
	s.loads["youtube:playlists"] = l
	s.loads["youtube:albums"] = &loaded[[]media.Album]{done: true}
	s.loads["youtube:artists"] = &loaded[[]media.Artist]{done: true}
	s.loads["youtube:liked"] = &loaded[media.Playlist]{done: true}
	return l
}

// answerFor has YouTube answer the deletes (or the removals from the
// library, with unsave) of the test with what answer gives, and returns
// the IDs asked.
func answerFor(t *testing.T, unsave bool, answer func() error) func() []string {
	var (
		mu    sync.Mutex
		asked []string
	)
	seam := &deleteOnYouTube
	if unsave {
		seam = &unsaveOnYouTube
	}
	was := *seam
	*seam = func(_ *shell, _ context.Context, id string) error {
		mu.Lock()
		asked = append(asked, id)
		mu.Unlock()
		return answer()
	}
	t.Cleanup(func() { *seam = was })
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(asked)
	}
}

// menuOf returns the items of the menu a right click on label opens.
func menuOf(t *testing.T, tt *ui.Tester, label string) []string {
	t.Helper()
	if err := tt.RightClick(label); err != nil {
		t.Fatalf("%v: the window shows %q", err, tt.Texts())
	}
	defer tt.CloseMenu()
	return tt.Menu()
}

// told reports whether a toast says message, an error's if error is set.
func told(s *shell, message string, error bool) bool {
	sawNotes(s)
	for _, n := range notesSeen[s] {
		if n.Message == message {
			return n.Error == error
		}
	}
	if slices.ContainsFunc(slices.Concat(keyedSeen[s], s.keyedToasts), func(t ui.Toast) bool { return t.Title == message && (t.Type == "error") == error }) {
		return true
	}
	return slices.ContainsFunc(shownOf[s], func(tt *ui.Tester) bool { return tt.HasText(message) })
}

// TestYouTubePlaylistMenus offers to delete the playlists the user made on
// YouTube Music, and to take out of the library those they saved, from
// their tiles in the library, and the first from its page: only signed
// in, and nowhere else.
func TestYouTubePlaylistMenus(t *testing.T) {
	const deleteItem, removeItem = "Delete from YouTube Music…", "Remove from library"
	s := newTestShell(t)
	youtubeLibraryOf(s, ownPlaylist, savedPlaylist, plainPlaylist)
	s.loads["playlist:"+ownPlaylist.ID] = &loaded[media.Playlist]{done: true, value: ownPlaylist}
	s.loads["search:mine"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{YouTube: media.SearchResults{
		Playlists: []media.Playlist{ownPlaylist, savedPlaylist}}}}
	tt := testerOf(t, s, 1280, 1800)
	show(s, tt, "/library/youtube")
	for _, tc := range []struct {
		title          string
		delete, remove bool
	}{{ownPlaylist.Title, true, false}, {savedPlaylist.Title, false, true}, {plainPlaylist.Title, false, false}} {
		items := menuOf(t, tt, tc.title)
		if slices.Contains(items, deleteItem) != tc.delete || slices.Contains(items, removeItem) != tc.remove {
			t.Errorf("the tile of %s has the menu %q", tc.title, items)
		}
		if tc.delete || tc.remove {
			if len(items) < 2 || items[len(items)-2] != "-" {
				t.Errorf("no separator before the last item of %q", items)
			}
		}
	}
	more := func() []string {
		t.Helper()
		if err := tt.Click("More"); err != nil {
			t.Fatal(err)
		}
		defer tt.CloseMenu()
		return tt.Menu()
	}
	show(s, tt, playlistPath(ownPlaylist.ID))
	if items := more(); len(items) < 2 || items[len(items)-1] != deleteItem || items[len(items)-2] != "-" {
		t.Errorf("the page's More menu is %q", items)
	}
	show(s, tt, searchPath("mine"))
	for _, title := range []string{ownPlaylist.Title, savedPlaylist.Title} {
		if items := menuOf(t, tt, title); slices.Contains(items, deleteItem) || slices.Contains(items, removeItem) {
			t.Errorf("a search's tile of %s has the menu %q", title, items)
		}
	}
	// Signed out: neither.
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true}
	show(s, tt, playlistPath(ownPlaylist.ID))
	if items := more(); slices.Contains(items, deleteItem) {
		t.Errorf("signed out, the page's More menu is %q", items)
	}
}

// TestDeleteYouTubePlaylist asks before it deletes a playlist the user
// made on YouTube Music, greys the item out until YouTube answers, and
// then shows the library without it, in place of its page; refused, it
// stays, and the library reads its playlists again.
func TestDeleteYouTubePlaylist(t *testing.T) {
	answer := make(chan error)
	asked := answerFor(t, false, func() error { return <-answer })
	key := "delete:" + ownPlaylist.ID
	setUp := func() (*shell, *ui.Tester, *loaded[[]media.Playlist]) {
		s := newTestShell(t)
		lib := youtubeLibraryOf(s, ownPlaylist, plainPlaylist)
		s.loads["playlist:"+ownPlaylist.ID] = &loaded[media.Playlist]{done: true, value: ownPlaylist}
		tt := tester(t, s)
		show(s, tt, "/library/youtube")
		show(s, tt, playlistPath(ownPlaylist.ID))
		return s, tt, lib
	}
	more := func(tt *ui.Tester) error {
		t.Helper()
		if err := tt.Click("More"); err != nil {
			t.Fatal(err)
		}
		return tt.ChooseMenuItem("Delete from YouTube Music…")
	}

	s, tt, lib := setUp()
	if err := more(tt); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if q := s.asking.Peek(); q == nil || q.title != "delete playlist" || q.ok != "delete" ||
		!strings.Contains(q.message, "Delete Late night from YouTube Music?") || !strings.Contains(q.message, "can't undo") {
		t.Fatalf("deleting asks %+v", q)
	}
	if !tt.HasText("delete playlist") {
		t.Errorf("no dialog shows: %q", tt.Texts())
	}
	click(t, s, tt, "delete")
	if err := more(tt); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Errorf("while YouTube answers, the item: %v", err)
	}
	tt.CloseMenu()
	answer <- nil
	s.settle(t, func(player.State) bool { return !s.keeping[key] })
	if !told(s, "Deleted Late night from YouTube Music", false) {
		t.Errorf("the toasts say %+v", s.notes)
	}
	if _, kept := s.loads["playlist:"+ownPlaylist.ID]; kept || len(lib.value) != 1 || lib.value[0].ID != plainPlaylist.ID {
		t.Errorf("the page kept %v, the library holds %+v", kept, lib.value)
	}
	tt.Frame()
	tt.Advance(time.Second)
	if got := s.router.Path(); got != "/library/youtube" {
		t.Errorf("once deleted, the window shows %q", got)
	}
	if slices.Contains(tt.Texts(), ownPlaylist.Title) {
		t.Errorf("the library still shows it: %q", tt.Texts())
	}
	s.router.Back()
	redraw(s)
	if got := s.router.Path(); got == playlistPath(ownPlaylist.ID) {
		t.Error("Back leads to the playlist deleted")
	}

	// Refused, the page stays, and the library reads its list again.
	s, tt, lib = setUp()
	if err := more(tt); err != nil {
		t.Fatal(err)
	}
	redraw(s)
	holdLoads(t)
	click(t, s, tt, "delete")
	answer <- errors.New("YouTube Music refused")
	s.settle(t, func(player.State) bool { return !s.keeping[key] })
	if !told(s, "Couldn't delete Late night: YouTube Music refused", true) {
		t.Errorf("the toasts say %+v", s.notes)
	}
	if _, kept := s.loads["playlist:"+ownPlaylist.ID]; !kept || len(lib.value) != 2 || !readAgain(lib) {
		t.Errorf("refused: the page kept %v, the library holds %+v, asks again %v", kept, lib.value, readAgain(lib))
	}
	tt.Frame()
	tt.Advance(time.Second)
	if got := s.router.Path(); got != playlistPath(ownPlaylist.ID) {
		t.Errorf("refused, the window shows %q", got)
	}

	// From its tile, the library stays, without it.
	s, tt, lib = setUp()
	show(s, tt, "/library/youtube")
	if err := tt.RightClick(ownPlaylist.Title); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Delete from YouTube Music…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	click(t, s, tt, "delete")
	answer <- nil
	s.settle(t, func(player.State) bool { return !s.keeping[key] })
	tt.Frame()
	if got := s.router.Path(); got != "/library/youtube" || len(lib.value) != 1 || slices.Contains(tt.Texts(), ownPlaylist.Title) {
		t.Errorf("deleted from its tile: the window shows %q, the library %+v", got, lib.value)
	}
	if got := asked(); !slices.Equal(got, []string{ownPlaylist.ID, ownPlaylist.ID, ownPlaylist.ID}) {
		t.Errorf("deleted %q", got)
	}
}

// TestRemoveFromLibrary takes a playlist the user saved out of their
// library on YouTube Music from its tile, without asking.
func TestRemoveFromLibrary(t *testing.T) {
	asked := answerFor(t, true, func() error { return nil })
	s := newTestShell(t)
	lib := youtubeLibraryOf(s, ownPlaylist, savedPlaylist)
	tt := tester(t, s)
	show(s, tt, "/library/youtube")
	if err := tt.RightClick(savedPlaylist.Title); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Remove from library"); err != nil {
		t.Fatal(err)
	}
	if s.asking.Peek() != nil {
		t.Errorf("removing asks %+v", s.asking)
	}
	s.settle(t, func(player.State) bool { return !s.keeping["remove:"+savedPlaylist.ID] })
	if !told(s, "Chill: no longer saved", false) || len(lib.value) != 1 || lib.value[0].ID != ownPlaylist.ID {
		t.Errorf("the toasts say %+v, the library holds %+v", s.notes, lib.value)
	}
	if got := asked(); !slices.Equal(got, []string{savedPlaylist.ID}) {
		t.Errorf("took %q out of the library", got)
	}
	tt.Frame()
	if slices.Contains(tt.Texts(), savedPlaylist.Title) {
		t.Errorf("the library still shows it: %q", tt.Texts())
	}
}

// TestDropPlaylist takes a playlist out of a list fetched, in a copy, and
// has a list still on its way asked for again; a list never fetched stays
// so.
func TestDropPlaylist(t *testing.T) {
	s := newTestShell(t)
	s.dropPlaylist("youtube:playlists", ownPlaylist.ID)
	if _, ok := s.loads["youtube:playlists"]; ok {
		t.Error("a list never fetched was made")
	}
	shown := []media.Playlist{ownPlaylist, plainPlaylist}
	done := &loaded[[]media.Playlist]{done: true, value: shown}
	s.loads["youtube:playlists"] = done
	s.dropPlaylist("youtube:playlists", ownPlaylist.ID)
	if len(done.value) != 1 || done.value[0].ID != plainPlaylist.ID || shown[0].ID != ownPlaylist.ID || done.again {
		t.Errorf("the list holds %+v, the one shown before %+v, asks again %v", done.value, shown, done.again)
	}
	coming := &loaded[[]media.Playlist]{}
	s.loads["youtube:playlists"] = coming
	s.dropPlaylist("youtube:playlists", ownPlaylist.ID)
	if !coming.again {
		t.Error("a list on its way isn't asked for again")
	}
}

// TestKeepPlaylist puts a playlist the user made first in a list fetched,
// in a copy, for the next track menu to add to it, and has a list still
// on its way, or one that failed, asked for again; a list never fetched
// stays so.
func TestKeepPlaylist(t *testing.T) {
	s := newTestShell(t)
	made := media.Playlist{ID: "yt:PLnew", Source: media.SourceYouTube, Title: "Road trip", Editable: true, Deletable: true}
	s.keepPlaylist("youtube:playlists", made)
	if _, ok := s.loads["youtube:playlists"]; ok {
		t.Error("a list never fetched was made")
	}
	shown := []media.Playlist{ownPlaylist, savedPlaylist}
	done := &loaded[[]media.Playlist]{done: true, value: shown}
	s.loads["youtube:playlists"] = done
	s.keepPlaylist("youtube:playlists", made)
	if len(done.value) != 3 || done.value[0].ID != made.ID || done.value[1].ID != ownPlaylist.ID || len(shown) != 2 || done.again {
		t.Errorf("the list holds %+v, the one shown before %+v, asks again %v", done.value, shown, done.again)
	}
	for _, l := range []*loaded[[]media.Playlist]{{}, {done: true, err: errors.New("offline")}} {
		s.loads["youtube:playlists"] = l
		s.keepPlaylist("youtube:playlists", made)
		if !l.again || len(l.value) != 0 {
			t.Errorf("a list %+v isn't asked for again", l)
		}
	}

	// The next menu of a track lists it.
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{YouTube: app.YouTubeAccount{SignedIn: true}}}
	s.loads["youtube:playlists"] = done
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: media.Album{ID: "al-x", Title: "Mezzanine", Tracks: testTracks[:2]}}
	tt := tester(t, s)
	show(s, tt, "/album/al-x")
	if err := trackMenuChoice(t, tt, "Add to YouTube Music playlist", made.Title); err != nil {
		t.Errorf("the menu after it was made: %v", err)
	}
}

// TestSaveAsMix saves an album's tracks as a new mix, named after it to
// start with.
func TestSaveAsMix(t *testing.T) {
	s := newTestShell(t)
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: media.Album{ID: "al-x", Title: "Mezzanine", Tracks: testTracks[:2]}}
	tt := tester(t, s)
	show(s, tt, "/album/al-x")
	menu := s.collectionMenu("Mezzanine", testTracks[:2], "", media.SourceYouTube, "")
	tt2 := partTester(t, s, func() {
		ui.Button("More").Menu(menu)
	}, 200, 100)
	if err := tt2.Click("More"); err != nil {
		t.Fatal(err)
	}
	if err := tt2.ChooseMenuItem("Save as a new mix"); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt2.Menu())
	}
	tt2.Frame()
	if s.naming.Peek() == nil || s.naming.Peek().value.Peek() != "Mezzanine" {
		t.Fatalf("saving as a mix asks %+v", s.naming)
	}
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	drain(s)
	tt.Frame()
	mixes := s.svc.Collection.Playlists()
	if len(mixes) != 1 || mixes[0].Title != "Mezzanine" || max(mixes[0].TrackCount, len(mixes[0].Tracks)) != 2 {
		t.Errorf("the mixes are %+v", mixes)
	}
}

// TestCopyIntoMix offers to copy a service's playlist into a mix, and
// only that.
func TestCopyIntoMix(t *testing.T) {
	s := newTestShell(t)
	items := func(importID string) []string {
		menu := s.collectionMenu("Chill", testTracks[:2], "", media.SourceYouTube, importID)
		tt := newTester(t, nil, func() { ui.Button("More").Menu(menu) }, 200, 100)
		if err := tt.Click("More"); err != nil {
			t.Fatal(err)
		}
		return tt.Menu()
	}
	if got := items("yt:PLchill"); !slices.Contains(got, "Copy into a mix you can extend") {
		t.Errorf("a playlist's menu holds %q", got)
	}
	if got := items(""); slices.Contains(got, "Copy into a mix you can extend") {
		t.Errorf("an album's menu holds %q", got)
	}
}

// TestCopyLink copies the link of a track, an album, an artist and a
// playlist on their service, from the menus of their pages and tiles, and
// offers none for what has no link.
func TestCopyLink(t *testing.T) {
	var copied []string
	was := copyText
	copyText = func(text string) { copied = append(copied, text) }
	t.Cleanup(func() { copyText = was })
	s := newTestShell(t)
	tr := testTracks[0]
	tr.URL = "https://music.youtube.com/watch?v=midnight"
	album := media.Album{ID: "al-x", Title: "Hurry Up, We're Dreaming", Source: media.SourceYouTube,
		URL: "https://music.youtube.com/browse/MPREb_hurry", Tracks: []media.Track{tr}}
	artist := media.Artist{ID: "ar-x", Name: "M83", Source: media.SourceSpotify, URL: "https://open.spotify.com/artist/m83"}
	list := media.Playlist{ID: "pl-x", Title: "Shoegaze", Source: media.SourceYouTube,
		URL: "https://music.youtube.com/playlist?list=PLshoegaze"}
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: album}
	s.loads["artist:ar-x"] = &loaded[media.Artist]{done: true, value: artist}
	s.loads["search:m83"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{YouTube: media.SearchResults{
		Albums: []media.Album{album}, Artists: []media.Artist{artist}, Playlists: []media.Playlist{list, {ID: "pl-y", Title: "Mixtape"}}}}}
	// The search's shelves go below the fold of a window of the usual size.
	tt := testerOf(t, s, 1280, 1800)
	copyLink := func(open func() error, want string, path ...string) {
		t.Helper()
		if err := open(); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(append(path, "Copy link")...); err != nil {
			t.Fatalf("%v: the menu holds %q", err, tt.Menu())
		}
		tt.Frame()
		if len(copied) == 0 || copied[len(copied)-1] != want {
			t.Errorf("copied %q, not %q", copied, want)
		}
	}
	rightClick := func(label string) func() error { return func() error { return tt.RightClick(label) } }
	more := func() error { return tt.Click("More") }
	show(s, tt, "/album/al-x")
	copyLink(rightClick(tr.Title), tr.URL, "Copy")
	copyLink(more, album.URL)
	show(s, tt, artistPath(artist.ID))
	copyLink(more, artist.URL)
	show(s, tt, searchPath("m83"))
	copyLink(rightClick(album.Title), album.URL)
	copyLink(rightClick(artist.Name), artist.URL)
	copyLink(rightClick(list.Title), list.URL)
	if err := tt.RightClick("Mixtape"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Menu(); !slices.Contains(got, "Open") || slices.Contains(got, "Copy link") {
		t.Errorf("a playlist without a link has the menu %q", got)
	}
}

// TestPivotCounts counts what the pivots of a search show.
func TestPivotCounts(t *testing.T) {
	s := newTestShell(t)
	s.loads["search:lua"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{YouTube: media.SearchResults{
		Tracks: testTracks[:4], Albums: []media.Album{{ID: "al-1", Title: "Lifted"}, {ID: "al-2", Title: "Fevers"}}}}}
	tt := tester(t, s)
	show(s, tt, searchPath("lua"))
	texts := tt.Texts()
	counted := func(pivot, n string) bool {
		for i := range len(texts) - 1 {
			if texts[i] == pivot && texts[i+1] == n {
				return true
			}
		}
		return false
	}
	if !counted("songs", "4") || !counted("albums", "2") {
		t.Errorf("the pivots don't count the results: %q", texts)
	}
}

// TestArtistPivots has an artist's page pivot to the sections it shows.
func TestArtistPivots(t *testing.T) {
	s := newTestShell(t)
	s.loads["artist:ar-x"] = &loaded[media.Artist]{done: true, value: media.Artist{ID: "ar-x", Name: "Bonobo",
		TopTracks: testTracks[:3], Albums: []media.Album{{ID: "al-1", Title: "Migration"}},
		Related: []media.Ref{{ID: "ar-y", Name: "Tycho"}}}}
	tt := testerOf(t, s, 1280, 1800)
	show(s, tt, "/artist/ar-x")
	for _, p := range []string{"songs", "albums", "related"} {
		if !tt.HasText(p) {
			t.Errorf("no %s pivot: %q", p, tt.Texts())
		}
	}
	if tt.HasText("singles") {
		t.Error("a singles pivot for no singles")
	}
	click(t, s, tt, "related")
	if a, ok := tt.AccessNamed("related"); !ok || !a.Selected {
		t.Errorf("a click on the related pivot doesn't choose it: %+v", a)
	}
}

// TestShelfArrows scrolls a shelf on with its arrow.
func TestShelfArrows(t *testing.T) {
	s := newTestShell(t)
	var items []media.Item
	for i := range 20 {
		items = append(items, media.Item{Kind: media.ItemAlbum, Album: &media.Album{ID: "al-" + count(i), Title: "Album " + count(i)}})
	}
	// The shelf is below the fold of a window of the usual size.
	tt := testerOf(t, s, 1280, 1600)
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{{Title: "Albums for you", Source: media.SourceYouTube, Items: items}}}
	show(s, tt, "/")
	click(t, s, tt, "Scroll Albums for you on")
	tt.Advance(time.Second)
	tt.Frame()
	if st := s.shelfScroll["/ home:youtube-0"]; st == nil || st.X() <= 0 {
		t.Errorf("the shelf didn't scroll on: %+v", st)
	}
}

// TestActionToasts shows a toast with an action, which its button runs.
func TestActionToasts(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	ran := false
	s.tellAction(actionToast{message: "Installed Neon Nights", action: "use it", run: func() { ran = true }})
	tt.Frame()
	if !tt.HasText("Installed Neon Nights") {
		t.Fatalf("no toast: %q", tt.Texts())
	}
	click(t, s, tt, "use it")
	if !ran {
		t.Error("the toast's action didn't run")
	}
}

// TestPanelKept opens the side panel the user left, at the next start.
func TestPanelKept(t *testing.T) {
	s := newTestShell(t)
	if s.panel.Peek() != "queue" {
		t.Fatalf("the first panel is %q", s.panel)
	}
	s.togglePanel("lyrics")
	if again := newShell(s.a, s.p); again.panel.Peek() != "lyrics" {
		t.Errorf("the next start shows %q", again.panel)
	}
	s.togglePanel("lyrics")
	if again := newShell(s.a, s.p); again.panel.Peek() != "" {
		t.Errorf("the next start shows %q, not none", again.panel)
	}
}

// TestLyricsPlainKept shows lyrics as plain text at the next start, once
// the user chose it.
func TestLyricsPlainKept(t *testing.T) {
	s := newTestShell(t)
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "LRCLIB",
		Lines: []lyrics.Line{{TimeMs: 0, Text: "Paper boats on the river"}}}}
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	s.showPanel("lyrics")
	tt := tester(t, s)
	click(t, s, tt, "plain text")
	if !s.svc.Preferences.Get().LyricsPlain {
		t.Fatal("plain text wasn't kept")
	}
	if again := newShell(s.a, s.p); !again.set.LyricsPlain {
		t.Error("the next start shows the lyrics synced")
	}
}

// TestYTDLPNotNow puts off an outdated yt-dlp's release, past restarts.
func TestYTDLPNotNow(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	s.loads["tools"] = &loaded[tools.Status]{done: true, value: tools.Status{
		YTDLP: tools.Tool{Found: true, Version: "2025.01.01", Latest: "2026.10.01"}}}
	show(s, tt, "/")
	if !tt.HasText("Your yt-dlp is out of date") {
		t.Fatalf("no offer: %q", tt.Texts())
	}
	click(t, s, tt, "not now")
	if got := s.svc.Preferences.Get().SkippedYTDLP; got != "2026.10.01" {
		t.Errorf("put off %q", got)
	}
	if tt.HasText("Your yt-dlp is out of date") {
		t.Error("the offer stays")
	}
}

// TestYTDLPMissing offers yt-dlp for the tracks MixMusic can't find
// itself, without saying nothing plays.
func TestYTDLPMissing(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	s.loads["tools"] = &loaded[tools.Status]{done: true, value: tools.Status{}}
	show(s, tt, "/")
	if !tt.HasText("Some tracks need yt-dlp") || !tt.HasText("install yt-dlp") {
		t.Fatalf("no offer: %q", tt.Texts())
	}
	show(s, tt, "/settings/playback")
	if !tt.HasText("Not found. Some YouTube Music tracks play only with it.") {
		t.Errorf("settings say %q", tt.Texts())
	}
}

// TestLyricsScrolledStay keeps lyrics the user scrolls from following the
// song for a while.
func TestLyricsScrolledStay(t *testing.T) {
	s := newTestShell(t)
	var lines []lyrics.Line
	for i := range 40 {
		lines = append(lines, lyrics.Line{TimeMs: i * 1000, Text: "line " + count(i)})
	}
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "LRCLIB", Lines: lines}}
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	s.showPanel("lyrics")
	tt := tester(t, s)
	r, ok := tt.Find("line 2")
	if !ok {
		t.Fatalf("no lyrics: %q", tt.Texts())
	}
	tt.Scroll(pt(r.X+r.W/2, r.Y+r.H/2), 0, 120)
	tt.Frame()
	if time.Since(s.lyricsView.panel.userAt) > time.Second {
		t.Error("scrolling the lyrics wasn't noticed")
	}
	if now, _ := tt.Find("line 2"); now.Y >= r.Y {
		t.Errorf("the lyrics didn't scroll: line 2 is at %v, was at %v", now.Y, r.Y)
	}
}

// TestPaletteThemes wears a theme from the palette.
func TestPaletteThemes(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type("theme: aurora")
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	drain(s)
	tt.Frame()
	if got := s.svc.Preferences.Get().ActiveTheme(s.lk.systemDark); got != "aurora" {
		t.Errorf("the theme is %q, not aurora", got)
	}
}

func TestPaletteRuns(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !s.paletteOpen.Peek() {
		t.Fatal("Mod+K didn't open the palette")
	}
	tt.Type("stats")
	tt.Frame()
	// Enter searches what was typed; Down reaches the command.
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	drain(s)
	tt.Frame()
	if s.paletteOpen.Peek() || s.router.Path() != "/stats" {
		t.Errorf("the palette is open: %v; the page is %q", s.paletteOpen, s.router.Path())
	}
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type("lua")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	drain(s)
	tt.Frame()
	if got := s.router.Location(); got != searchPath("lua") {
		t.Errorf("Enter in the palette went to %q, not the search", got)
	}
	tt.Key(ui.Alt, ui.Key3)
	tt.Frame()
	if got := s.router.Path(); got != "/library/liked" {
		t.Errorf("Alt+3 went to %q", got)
	}
}

func TestSearchBox(t *testing.T) {
	s := newTestShell(t)
	s.loads["search:daft punk"] = &loaded[app.SearchResponse]{done: true}
	tt := tester(t, s)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Type("daft punk")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := s.router.Location(); got != "/search?q=daft+punk" {
		t.Errorf("searching went to %q", got)
	}
}

// TestSettingsKeep shows the settings without changing them: Spotify
// tracks played inside MixMusic, which the native interface's choices
// don't name, stay so.
func TestSettingsKeep(t *testing.T) {
	s := newTestShell(t)
	st := s.svc.Preferences.Get()
	st.SpotifyPlayback = settings.SpotifyPlaybackHere
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	tt := tester(t, s)
	for _, path := range []string{"/settings/playback", "/settings/appearance", "/settings/desktop", "/settings/about"} {
		s.navigate(path)
		drain(s)
		tt.Frame()
		tt.Advance(time.Second)
	}
	if got := s.svc.Preferences.Get().SpotifyPlayback; got != settings.SpotifyPlaybackHere {
		t.Errorf("showing the settings made Spotify playback %q", got)
	}
	click(t, s, tt, "playback")
	click(t, s, tt, "in mixmusic, from youtube music")
	// Where MixMusic can't play Spotify itself, "here" already plays from
	// YouTube Music, and shows so: the choice is the one that takes effect.
	if got := s.svc.Preferences.Get().SpotifyPlayback; app.EffectiveSpotifyPlayback(got) != settings.SpotifyPlaybackMatch {
		t.Errorf("choosing YouTube Music made Spotify playback %q", got)
	}
}

// TestShortcutLabel writes shortcuts as the system does: as macOS does on
// an iPad too (#898), and as Windows does on Android.
func TestShortcutLabel(t *testing.T) {
	ctrl := map[string]string{"Mod+Shift+ArrowLeft": "Ctrl+Shift+←", "Alt+1": "Alt+1", "Space": "Space", "": ""}
	apple := map[string]string{"Mod+Shift+ArrowLeft": "⌘⇧←", "Alt+1": "⌥1", "Space": "Space", "": ""}
	for goos, want := range map[string]map[string]string{"windows": ctrl, "linux": ctrl, "android": ctrl, "darwin": apple, "ios": apple} {
		for in, w := range want {
			if got := shortcutLabelOn(goos, in); got != w {
				t.Errorf("on %s, shortcutLabel(%q) = %q, not %q", goos, in, got, w)
			}
		}
	}
	want := ctrl
	if runtime.GOOS == "darwin" {
		want = apple
	}
	for in, w := range want {
		if got := shortcutLabel(in); got != w {
			t.Errorf("shortcutLabel(%q) = %q, not %q", in, got, w)
		}
	}
}

func TestShortcutParsing(t *testing.T) {
	for in, ok := range map[string]bool{"Space": true, "Mod+Shift+L": true, "Alt+1": true, "Mod+,": true, "Shift+ArrowRight": true, "": false, "Hyper+K": false, "Mod+NoSuchKey": false} {
		if _, _, got := parseShortcut(in); got != ok {
			t.Errorf("parseShortcut(%q) = %v, want %v", in, got, ok)
		}
	}
	mods, key, _ := parseShortcut("Mod+Shift+L")
	if mods != ui.Cmd|ui.Shift || key != ui.KeyL {
		t.Errorf("Mod+Shift+L is %v %v", mods, key)
	}
}

// TestCrashReport turns down the offer to report a crash, which isn't made
// again.
func TestCrashReport(t *testing.T) {
	s := newTestShellOf(t, func(o *app.Options) { o.LastCrash = filepath.Join(o.LogsDir, "crash-20261021.log") })
	tt := tester(t, s)
	s.offerCrashReport()
	tt.Frame()
	if !tt.HasText("crash-20261021.log") {
		t.Fatalf("the offer doesn't name the report: %q", tt.Texts())
	}
	click(t, s, tt, "cancel")
	if s.asking.Peek() != nil || s.svc.System.LastCrash() != "" {
		t.Errorf("turning the offer down left it: asking %v, crash %q", s.asking.Peek() != nil, s.svc.System.LastCrash())
	}
}

// TestQueueDrag drags an upcoming entry of the queue onto another, which
// takes it in its place.
func TestQueueDrag(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	from, ok := tt.Find(testTracks[4].Title)
	to, ok2 := tt.Find(testTracks[1].Title)
	if !ok || !ok2 {
		t.Fatalf("the queue doesn't list the tracks: %q", tt.Texts())
	}
	tt.Press(pt(from.X+4, from.Y+4), 0)
	for step := float32(1); step <= 8; step++ {
		tt.MoveTo(pt(from.X+4, from.Y+4+(to.Y-from.Y)*step/8))
		tt.Frame()
	}
	tt.Release(pt(to.X+4, to.Y+4))
	redraw(s)
	s.settle(t, func(st player.State) bool { return st.Queue[1].Track.ID == testTracks[4].ID })
	if got := s.p.State().Queue[2].Track.ID; got != testTracks[1].ID {
		t.Errorf("the entry it went before is now %s", got)
	}
}

// TestDayChart tells a day's minutes as the pointer comes on its column,
// and as the arrow keys go from day to day, and shows the days as a table,
// newest first.
func TestDayChart(t *testing.T) {
	s := newTestShell(t)
	for _, tr := range testTracks[:3] {
		if err := s.svc.Collection.RecordPlay(tr); err != nil {
			t.Fatal(err)
		}
	}
	days := s.svc.Collection.Stats(statsRanges[0].days).Daily
	n := len(days)
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, "/stats")
	plot, ok := tt.Find("Minutes listened each day")
	if !ok {
		t.Fatalf("no chart: %q", tt.Texts())
	}
	today := describeDay(days[n-1])
	tt.MoveTo(pt(plot.X+plot.W-4, plot.Y+plot.H/2))
	tt.Frame()
	if !tt.HasText(today) {
		t.Fatalf("the pointer on today's column doesn't tell it: %q", tt.Texts())
	}
	tt.MoveTo(pt(plot.X+plot.W/2, plot.Y-80))
	tt.Frame()
	if tt.HasText(today) {
		t.Error("the tip stays as the pointer leaves the chart")
	}
	tt.Click("Minutes listened each day")
	tt.MoveTo(pt(plot.X+plot.W/2, plot.Y-80))
	tt.Key(0, ui.KeyEnd)
	tt.Key(0, ui.KeyLeft)
	yesterday := describeDay(days[n-2])
	if !tt.HasText(yesterday) || !slices.Contains(tt.Announcements(), yesterday) {
		t.Fatalf("Left after End doesn't tell yesterday %q: %q, read out %q", yesterday, tt.Texts(), tt.Announcements())
	}
	tt.Click("show as a table")
	tt.Advance(time.Second)
	texts := tt.Texts()
	first := slices.Index(texts, dayLabel(days[n-1].Date))
	second := slices.Index(texts, dayLabel(days[n-2].Date))
	if first < 0 || second < first {
		t.Errorf("the table doesn't list the days newest first: %q", texts)
	}
}

// TestShortcutRecorder records a command's shortcut from the keys pressed,
// which the command that had them gives up, removes one with Backspace,
// keeps one with Escape, and puts every command's own back.
func TestShortcutRecorder(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, "/settings/shortcuts")
	tt.Click("change the shortcut of Mute")
	if s.recording.Peek() != "player.mute" || !tt.Focused("stop changing the shortcut of Mute") {
		t.Fatalf("change doesn't record the keys: recording %q", s.recording)
	}
	// The palette's keys name the shortcut, rather than open it.
	tt.Key(ui.Cmd, ui.KeyK)
	if s.paletteOpen.Peek() || s.recording.Peek() != "" || s.set.Shortcuts["player.mute"] != "Mod+K" {
		t.Fatalf("Mod+K while recording: palette %v, recording %q, shortcuts %v", s.paletteOpen, s.recording, s.set.Shortcuts)
	}
	if keys, ok := s.set.Shortcuts["view.palette"]; !ok || keys != "" || !tt.HasText("Command palette has no shortcut now") {
		t.Errorf("the palette keeps its keys: %q, %v", keys, ok)
	}
	tt.Click("change the shortcut of Next track")
	tt.Key(0, ui.KeyBackspace)
	if keys, ok := s.set.Shortcuts["player.next"]; !ok || keys != "" {
		t.Errorf("Backspace leaves the shortcut %q, %v", keys, ok)
	}
	tt.Click("change the shortcut of Volume up")
	tt.Key(0, ui.KeyEscape)
	if keys, ok := s.set.Shortcuts["player.volumeUp"]; ok || s.recording.Peek() != "" {
		t.Errorf("Escape changes the shortcut to %q, or records still: %q", keys, s.recording)
	}
	tt.Click("change the shortcut of Mute")
	tt.Key(0, ui.KeyM)
	if keys, ok := s.set.Shortcuts["player.mute"]; ok {
		t.Errorf("the command's own keys stay the user's: %q", keys)
	}
	tt.Click("reset all")
	if len(s.set.Shortcuts) != 0 || s.shortcutOf(command{id: "view.palette", shortcut: "Mod+K"}) != "Mod+K" {
		t.Errorf("reset all leaves %v", s.set.Shortcuts)
	}
}

// TestShortcutResetTakesKeys resets a command's shortcut to its own keys,
// which the command the user gave them to gives up: rather than leave the
// command with none, its reset gone.
func TestShortcutResetTakesKeys(t *testing.T) {
	s := newTestShell(t)
	s.setPref(func(st *settings.Settings) {
		st.Shortcuts = map[string]string{"player.mute": "Mod+K", "view.palette": "Mod+P"}
	})
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, "/settings/shortcuts")
	click(t, s, tt, "reset the shortcut of Command palette")
	palette := command{id: "view.palette", shortcut: "Mod+K"}
	if keys := s.shortcutOf(palette); keys != "Mod+K" {
		t.Errorf("reset gave the palette %q", keys)
	}
	if keys, ok := s.set.Shortcuts["player.mute"]; !ok || keys != "" || !tt.HasText("Mute has no shortcut now") {
		t.Errorf("Mute keeps %q, %v", keys, ok)
	}
}

// TestShortcutName writes the keys pressed as shortcuts are written.
func TestShortcutName(t *testing.T) {
	for _, c := range []struct {
		mods ui.Modifiers
		key  ui.Key
		want string
	}{
		{0, ui.KeySpace, "Space"},
		{ui.Cmd | ui.Shift, ui.KeyL, "Mod+Shift+L"},
		{ui.Alt, ui.Key1, "Alt+1"},
		{ui.Cmd, ui.KeyComma, "Mod+,"},
		{ui.Shift, ui.KeyRight, "Shift+ArrowRight"},
		{ui.Shift, ui.KeyUnknown, ""},
	} {
		if got := shortcutName(c.mods, c.key); got != c.want {
			t.Errorf("shortcutName(%v, %v) = %q, want %q", c.mods, c.key, got, c.want)
		}
		if c.want != "" && !sameShortcut(shortcutName(c.mods, c.key), c.want) {
			t.Errorf("%q isn't the same as itself", c.want)
		}
	}
	// Mod is Ctrl, or Cmd on macOS.
	written := "Ctrl+K"
	if runtime.GOOS == "darwin" {
		written = "Cmd+K"
	}
	if !sameShortcut("Mod+K", written) || sameShortcut("Mod+K", "Mod+J") {
		t.Errorf("sameShortcut tells Mod+K from %s, or not from Mod+J", written)
	}
}

// TestAboutRelease tells on About that a newer version is out, with what
// it brings and its install or download, or that this is the newest.
func TestAboutRelease(t *testing.T) {
	s := newTestShell(t)
	s.loads["release"] = &loaded[app.Release]{done: true, value: app.Release{Version: "9.9.9", Newer: true, Date: "2026-10-12T09:00:00Z",
		Page:     "https://github.com/fzn0x/mixmusic/releases/tag/v9.9.9",
		Download: "https://github.com/fzn0x/mixmusic/releases/download/v9.9.9/mixmusic-9.9.9-linux-amd64.deb",
		File:     "mixmusic-9.9.9-linux-amd64.deb"}}
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/about")
	u := s.svc.System.Updates()
	act := downloadLabel(u.Kind)
	if u.Enabled {
		act = "install 9.9.9"
	}
	for _, text := range []string{"MixMusic 9.9.9 is out", "Out since Oct 12, 2026.", "what's new", "check again", act, "contribute"} {
		if !tt.HasText(text) {
			t.Errorf("About doesn't show %q: %q", text, tt.Texts())
		}
	}
	if build, _ := buildName(u.Kind); build != "" && !tt.HasText(build) {
		t.Errorf("About doesn't say the copy is a %s", build)
	}
	s.loads["release"] = &loaded[app.Release]{done: true, value: app.Release{Version: "0.4.0"}}
	redraw(s)
	if !tt.HasText("This is the newest version") || tt.HasText("is out") {
		t.Errorf("the newest version shows as %q", tt.Texts())
	}
}

// TestSearchSuggestions suggests the recent searches in the empty box,
// which a click searches, then what was typed and YouTube Music's
// suggestions for it once the typing pauses, which the arrows and Enter
// search.
func TestSearchSuggestions(t *testing.T) {
	s := newTestShell(t)
	s.loads["suggest:"] = &loaded[media.Suggestions]{done: true, value: media.Suggestions{Searches: []string{"boards of canada"}}}
	s.loads["suggest:daft"] = &loaded[media.Suggestions]{done: true, value: media.Suggestions{Searches: []string{"Daft", "daft punk", "daft punk get lucky"}}}
	for _, q := range []string{"daft punk", "boards of canada"} {
		s.loads["search:"+q] = &loaded[app.SearchResponse]{done: true}
	}
	tt := tester(t, s)
	tt.Click("Search")
	if !tt.HasText("boards of canada") {
		t.Fatalf("the empty box doesn't suggest the recent searches: %q", tt.Texts())
	}
	tt.Click("boards of canada")
	if got := s.router.Location(); got != "/search?q=boards+of+canada" {
		t.Errorf("a click on a recent search went to %q", got)
	}
	if _, ok := s.loads["suggest:"]; ok {
		t.Error("the recent searches stay as they were before the search")
	}
	s.searchText().Set("")
	redraw(s)
	tt.Type("daft")
	if tt.HasText("daft punk") {
		t.Error("the box suggests before the typing pauses")
	}
	tt.Advance(time.Second)
	texts := tt.Texts()
	at := slices.Index(texts, "daft")
	if at < 0 || slices.Index(texts, "daft punk") < at || slices.Contains(texts, "Daft") || !slices.Contains(texts, "daft punk get lucky") {
		t.Fatalf("the suggestions of daft are %q", texts)
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	if got := s.router.Location(); got != "/search?q=daft+punk" || s.query != "daft punk" {
		t.Errorf("choosing daft punk went to %q, with %q in the box", got, s.query)
	}
}

// TestSearchAgainOnPhones searches what was typed once the box was
// cleared, as a phone's keyboard types it: composed, then committed by
// its search key (#1035). The keyboard commits and presses Enter in one
// frame, which a Tester can't send, so typedChoice, which the box asks in
// that frame, is tested too: the option a frame of new text chose is
// one of the text before, and what was typed is searched.
func TestSearchAgainOnPhones(t *testing.T) {
	for _, c := range []struct {
		v, query string
		changed  bool
		want     string
	}{
		{"boards of canada", "M2m", true, "M2m"},
		{"daft punk", "daft", false, "daft punk"},
		{"boards of canada", "", true, ""},
	} {
		if got := typedChoice(c.v, c.query, c.changed); got != c.want {
			t.Errorf("typedChoice(%q, %q, %v) = %q, want %q", c.v, c.query, c.changed, got, c.want)
		}
	}
	asDevice(t, "android", 360, 800)
	s := newTestShell(t)
	s.loads["suggest:"] = &loaded[media.Suggestions]{done: true, value: media.Suggestions{Searches: []string{"boards of canada"}}}
	for _, q := range []string{"boards of canada", "M2m"} {
		s.loads["search:"+q] = &loaded[app.SearchResponse]{done: true}
	}
	tt := testerOf(t, s, 360, 800)
	show(s, tt, searchPath("boards of canada"))
	s.searchBox.Focus()
	tt.Frame()
	s.searchText().Set("")
	tt.Frame()
	tt.Compose("M2m", 3)
	if s.query != "" {
		t.Fatalf("the box holds %q while the keyboard composes", s.query)
	}
	tt.Compose("", 0)
	tt.Type("M2m")
	tt.Key(0, ui.KeyEnter)
	if got := s.router.Location(); got != "/search?q=M2m" {
		t.Errorf("searching again went to %q, with %q in the box", got, s.query)
	}
}

// TestNarrowRail folds the rail of a narrow window to its icons, which the
// user unfolds there without changing the settings, until the window
// widens; a wide window's button folds it in the settings.
func TestNarrowRail(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1100, 820)
	if !s.railFolded() || !tt.HasText("Expand the sidebar") {
		t.Fatal("the narrow window's rail isn't folded")
	}
	tt.Click("Expand the sidebar")
	if s.railFolded() || s.svc.Preferences.Get().SidebarCollapsed {
		t.Fatalf("unfolding in a narrow window: folded %v, in the settings %v", s.railFolded(), s.svc.Preferences.Get().SidebarCollapsed)
	}
	if tt.Frame(); !tt.HasText("Collapse the sidebar") {
		t.Error("the unfolded rail still shows folded")
	}
	tt.Resize(1280, 820)
	tt.Resize(1100, 820)
	if !s.railFolded() {
		t.Error("the rail stays unfolded as the window turns narrow again")
	}
	tt.Resize(1280, 820)
	if s.railFolded() {
		t.Fatal("the wide window's rail is folded")
	}
	tt.Click("Collapse the sidebar")
	// As the app tells the window of the settings it saved.
	s.refresh()
	tt.Frame()
	if !s.svc.Preferences.Get().SidebarCollapsed || !s.railFolded() {
		t.Error("folding the wide window's rail doesn't keep it in the settings")
	}
}

// TestKeepAtOnce saves an album at once, telling so once its service did
// and showing it in the library then, puts back what the service refuses,
// and saves from the album's page without loading it again.
func TestKeepAtOnce(t *testing.T) {
	s := newTestShell(t)
	const key = "album:yt:al-1"
	s.loads["youtube:albums"] = &loaded[[]media.Album]{done: true}
	answer := make(chan error)
	kept := false
	s.keep(key, "youtube:albums", "Untrue", "saved", &kept, true, func(context.Context) error { return <-answer })
	if !kept || !s.keeping[key] {
		t.Fatalf("saving waits for the service: kept %v, waiting %v", kept, s.keeping[key])
	}
	answer <- nil
	s.settle(t, func(player.State) bool { return !s.keeping[key] })
	if _, ok := s.loads["youtube:albums"]; !kept || ok || !slices.ContainsFunc(s.notes, func(n player.Notice) bool { return n.Message == "Untrue: saved" }) {
		t.Errorf("once saved: kept %v, the library's albums kept %v, notes %+v", kept, ok, s.notes)
	}
	s.keep(key, "youtube:albums", "Untrue", "saved", &kept, false, func(context.Context) error { return errors.New("the service refused") })
	s.settle(t, func(player.State) bool { return !s.keeping[key] })
	if !kept {
		t.Error("what the service refused stays")
	}

	// The page saves in its own data, which isn't loaded again.
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{YouTube: app.YouTubeAccount{SignedIn: true}}}
	page := &loaded[media.Album]{done: true, value: media.Album{ID: "yt:al-1", PlaylistID: "OLAK5uy", Source: media.SourceYouTube, Title: "Untrue", Tracks: testTracks[4:5]}}
	s.loads[key] = page
	tt := tester(t, s)
	show(s, tt, albumPath("yt:al-1"))
	tt.Click("save")
	// This app isn't signed in to YouTube Music, which refuses.
	s.settle(t, func(player.State) bool { return !s.keeping[key] })
	sawNotes(s)
	refused := slices.ContainsFunc(notesSeen[s], func(n player.Notice) bool { return n.Error })
	if !refused || s.loads[key] != page || page.value.Saved {
		t.Errorf("the refused save stays, or the page loaded again: told %v, saved %v", refused, page.value.Saved)
	}
}

// TestLiveTileTurns turns the live tile's artwork over to what plays next
// now and then while a track plays, and not while it is paused.
func TestLiveTileTurns(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	s.panel.Set("")
	tt := tester(t, s)
	// The card's own texts; the player bar tells what plays next too.
	turned := func() bool {
		texts := tt.Texts()
		return slices.Contains(texts, "up next") && slices.Contains(texts, testTracks[1].Title)
	}
	if turned() {
		t.Fatalf("the tile shows what plays next at once: %q", tt.Texts())
	}
	tt.Advance(liveRest + liveTurn)
	if !turned() {
		t.Fatalf("the tile doesn't turn over to what plays next: %q", tt.Texts())
	}
	tt.Advance(liveRest + liveTurn)
	if turned() {
		t.Error("the tile doesn't turn back to the artwork")
	}
	s.p.Toggle()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	tt.Frame()
	tt.Advance(liveRest + liveTurn)
	if turned() {
		t.Error("the tile turns over while the track is paused")
	}
}

// TestTitleBarStyle gives the main window the system's own title bar, but
// on macOS, whose traffic lights sit over the window.
func TestTitleBarStyle(t *testing.T) {
	for goos, want := range map[string]mygo.TitleBarStyle{"windows": mygo.TitleBarDefault, "linux": mygo.TitleBarDefault, "darwin": mygo.TitleBarHidden} {
		if got := titleBarStyle(goos); got != want {
			t.Errorf("the title bar on %s is %q, want %q", goos, got, want)
		}
	}
}

// TestFitIn brings a window taller or wider than its screen, or above it,
// into the screen's work area, its title bar in reach, and leaves others
// where they are.
func TestFitIn(t *testing.T) {
	laptop := mygo.Rectangle{X: 0, Y: 0, Width: 1366, Height: 728}
	small := mygo.Rectangle{X: 0, Y: 0, Width: 1093, Height: 585}
	wide := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040}
	left := mygo.Rectangle{X: -1920, Y: 0, Width: 1920, Height: 1040}
	for _, c := range []struct {
		name    string
		r, work mygo.Rectangle
		want    mygo.Rectangle
	}{
		{"centered on a laptop", mygo.Rectangle{X: 43, Y: -46, Width: 1280, Height: 820}, laptop, mygo.Rectangle{X: 43, Y: 0, Width: 1280, Height: 728}},
		{"wider and taller", mygo.Rectangle{X: -93, Y: -117, Width: 1280, Height: 820}, small, mygo.Rectangle{X: 0, Y: 0, Width: 1093, Height: 585}},
		{"above a screen on the left", mygo.Rectangle{X: -1800, Y: -20, Width: 1280, Height: 820}, left, mygo.Rectangle{X: -1800, Y: 0, Width: 1280, Height: 820}},
		{"fitting", mygo.Rectangle{X: 320, Y: 110, Width: 1280, Height: 820}, wide, mygo.Rectangle{X: 320, Y: 110, Width: 1280, Height: 820}},
		{"below the bottom, its title bar in reach", mygo.Rectangle{X: 100, Y: 500, Width: 1280, Height: 820}, wide, mygo.Rectangle{X: 100, Y: 500, Width: 1280, Height: 820}},
		{"no display known", mygo.Rectangle{X: 0, Y: -50, Width: 1280, Height: 820}, mygo.Rectangle{}, mygo.Rectangle{X: 0, Y: -50, Width: 1280, Height: 820}},
	} {
		if got := fitIn(c.r, c.work); got != c.want {
			t.Errorf("%s: %+v in %+v went to %+v, want %+v", c.name, c.r, c.work, got, c.want)
		}
	}
}

// TestCrashReportOnPhone words the offer for a phone, whose logs folder
// can't be opened: the report is saved through the system's picker (#1287).
func TestCrashReportOnPhone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShellOf(t, func(o *app.Options) { o.LastCrash = filepath.Join(o.LogsDir, "crash-20261021.log") })
	tt := tester(t, s)
	s.offerCrashReport()
	tt.Frame()
	if !tt.HasText("then asks where to save that file") || tt.HasText("in its logs folder") {
		t.Errorf("the offer on a phone: %q", tt.Texts())
	}
}
