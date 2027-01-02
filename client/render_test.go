package main

import (
	"context"
	"errors"
	"image/png"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/builtin"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/browser"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/player/playertest"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/lyrics"
)

func TestMain(m *testing.M) {
	isDark = func() bool { return true }
	systemContrast = func() bool { return false }
	systemTextScale = func() float64 { return 1 }
	setAppearance = func(mygo.ThemeSource) {}
	copyText = func(string) {}
	webViewProblem = func(*shell) string { return "" }
	webViewMissing = func(*shell) string { return "" }
	webForgetsSize = false // true on Linux: TestVideoSize tests both
	// The tests never open settings.json on the desktop.
	openSettings = func(*app.System) error { opened <- "open"; return nil }
	showSettings = func(*app.System) error { opened <- "show"; return nil }
	// The tests show what they give the pages: a request that reaches for
	// the network goes to a closed port, and fails.
	for _, v := range []string{"HTTPS_PROXY", "HTTP_PROXY", "https_proxy", "http_proxy"} {
		os.Setenv(v, "http://127.0.0.1:9")
	}
	os.Unsetenv("NO_PROXY")
	os.Unsetenv("no_proxy")
	// The tests read English, whatever this computer's language.
	os.Setenv("MYGO_LOCALE", "en")
	// MyGo works out the languages on the main thread the first time, which
	// the tests hold: work them out here, before the tests take it.
	mygo.App.PreferredLanguages()
	os.Exit(m.Run())
}

// testPlayer is the app as a player's services, playing nothing: it
// passes over the tracks the app's library dislikes, when it has the app.
type testPlayer struct {
	playertest.Services
	a *app.App
}

// Prepare finds the stream of a track: a live one of the IDs that start
// with "yt:live".
func (testPlayer) Prepare(ctx context.Context, t media.Track) (player.Source, error) {
	src := player.Source{Mode: player.ModeStream, URL: "url:" + t.ID, Track: t, Live: strings.HasPrefix(t.ID, "yt:live")}
	if _, ok := surroundTracks.Load(t.ID); ok {
		src.SurroundURL = src.URL + "/5.1"
	}
	if tracks, ok := dubbedTracks.Load(t.ID); ok {
		src.AudioTracks = tracks.([]player.AudioTrack)
		src.AudioTrack = src.AudioTracks[0].ID
		if want, chosen := player.ChosenAudioTrack(ctx); chosen && want != "" {
			src.URL, src.AudioTrack = src.URL+"."+want, want
		}
	}
	return src, nil
}

// surroundTracks holds the IDs of the tracks testPlayer gives 5.1 surround
// audio.
var surroundTracks sync.Map

// dubbedTracks holds the audio tracks testPlayer gives the videos of
// tracks, by their IDs, the original first: it plays the one chosen for
// the entry, else the original (#663).
var dubbedTracks sync.Map

func (p testPlayer) PrepareStream(ctx context.Context, t media.Track) (player.Source, error) {
	return p.Prepare(ctx, t)
}
func (p testPlayer) Skip(t media.Track) string {
	if p.a != nil && p.a.IsBlockedTrack(t) {
		return player.SkipBlocked
	}
	if p.a != nil && p.a.IsDisliked(t.ID) {
		return player.SkipDisliked
	}
	return ""
}

// testStream is an engine that plays at once, silently: its time moves
// past where it loaded, as the engine's does once a stream sounds, but for
// the IDs that start with "yt:quiet", whose audio never comes.
type testStream struct {
	playertest.Stream
	mu sync.Mutex
	p  *player.Player
}

func (s *testStream) Load(url string, cue audio.Cue) error {
	if cue.Autoplay {
		s.player().Playing(true)
		if !strings.HasPrefix(url, "url:yt:quiet") {
			s.player().Time(cue.Start+time.Millisecond, 0)
		}
	}
	return nil
}
func (s *testStream) player() *player.Player {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.p
}
func (s *testStream) Play() error { s.player().Playing(true); return nil }
func (s *testStream) Pause()      { s.player().Playing(false) }

func testTrack(id, title, artist, album string, source media.Source) media.Track {
	return media.Track{ID: id, Source: source, Title: title, Artists: []media.Ref{{ID: "ar-" + artist, Name: artist}},
		Album: &media.Ref{ID: "al-" + album, Name: album}, DurationMs: 211000}
}

var testTracks = []media.Track{
	testTrack("yt:1", "Midnight City", "M83", "Hurry Up, We're Dreaming", media.SourceYouTube),
	testTrack("spotify:2", "Teardrop", "Massive Attack", "Mezzanine", media.SourceSpotify),
	testTrack("yt:3", "Strobe", "deadmau5", "For Lack of a Better Name", media.SourceYouTube),
	testTrack("yt:4", "Windowlicker", "Aphex Twin", "Windowlicker", media.SourceYouTube),
	testTrack("spotify:5", "Archangel", "Burial", "Untrue", media.SourceSpotify),
	testTrack("yt:6", "Glósóli", "Sigur Rós", "Takk...", media.SourceYouTube),
}

// newTestShell is the main window of an app in a folder of its own, whose
// player plays nothing, and whose pages show what the test gives them.
func newTestShell(t testing.TB) *shell { return newTestShellOf(t, nil) }

// newTestShellOf is newTestShell of an app whose options set changes.
func newTestShellOf(t testing.TB, set func(o *app.Options)) *shell {
	t.Helper()
	return newTestShellWith(t, set, func(a *app.App) player.Services { return testPlayer{a: a} }, player.Saved{})
}

// newTestShellWith is newTestShellOf whose player has the services svc
// makes of the app, and the queue saved.
func newTestShellWith(t testing.TB, set func(o *app.Options), svc func(a *app.App) player.Services, saved player.Saved) *shell {
	t.Helper()
	dir := t.TempDir()
	for _, d := range []string{"data", "cache", "logs"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// The tests were written for the words of the Tiles layout, as a user
	// who chose it: the design tests choose the others.
	if err := os.WriteFile(filepath.Join(dir, "data", "settings.json"), []byte(`{"layout": "tiles"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := app.Options{DataDir: filepath.Join(dir, "data"), CacheDir: filepath.Join(dir, "cache"),
		LogsDir: filepath.Join(dir, "logs"), Builtin: builtin.FS, Version: "0.4.0"}
	// The window lists none of the output devices of the computer the tests
	// run on, whose button would come and go with them: a test gives some.
	opts.OutputDevices = func() ([]app.OutputDevice, error) { return nil, nil }
	// Nor its ASIO drivers, on Windows (#928): a test gives some.
	opts.ASIODrivers = func() ([]output.ASIODriver, error) { return nil, nil }
	// Nor its browsers, which a sign-in to YouTube Music opens: a test
	// gives some.
	opts.Browsers = &app.BrowserSignIn{Find: func() []browser.Browser { return nil }}
	// Nor its firewall, which only Windows' settings show: a test gives
	// one.
	opts.Firewall = &app.Firewall{}
	// Nor the shows' pages, which the checks of new episodes read as
	// Library › Podcasts shows: a test gives them.
	opts.ReadShow = func(context.Context, string) (media.Podcast, error) {
		return media.Podcast{}, errors.New("no shows in tests")
	}
	// Nor does the computer's power: it is plugged in until a test puts it
	// on battery (battery_test.go).
	opts.OnBattery = testOnBattery.Load
	if set != nil {
		set(&opts)
	}
	a, err := app.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	// The downloads and the covers' end, and what waits to be saved, such
	// as the index of the downloads and where episodes were left, is saved
	// after the player closed and before the folder goes.
	t.Cleanup(a.Close)
	stream := &testStream{}
	p := player.New(svc(a), stream, playertest.Device{}, saved)
	stream.mu.Lock()
	stream.p = p
	stream.mu.Unlock()
	t.Cleanup(p.Close)
	registerFonts()
	s := newShell(a, p)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true}
	s.loads["tools"] = &loaded[tools.Status]{done: true}
	for _, tr := range testTracks {
		s.loads["related-"+tr.ID] = &loaded[[]media.Shelf]{done: true}
	}
	s.followAll(t)
	return s
}

// settle lets the player take in what the test asked, and the pages what
// they fetched.
func (s *shell) settle(t *testing.T, ok func(player.State) bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; {
		drain(s)
		if ok == nil || ok(s.p.State()) {
			// What follows from it, as a song that loaded, may be on its way to
			// the player still, and what the player told of it to the windows:
			// the next frame shows it all the same.
			for range 3 {
				s.p.Await()
			}
			delete(playGiven, s)
			s.readNow()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the player didn't settle: %+v", s.p.State())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// renderTo draws the window as tt shows it, once what it does settled and
// the artwork it shows came.
func renderTo(t *testing.T, s *shell, tt *ui.Tester, dir, name string) {
	t.Helper()
	drain(s)
	tt.Frame()
	tt.Advance(2 * time.Second)
	artCame(s, tt)
	img := tt.Image()
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// artCame waits, in real time, for the artwork the window asked for to
// come: it loads beside the main thread, which the tester's clock doesn't
// move. A few seconds at most.
func artCame(s *shell, tt *ui.Tester) {
	quiet := 0
	for deadline := time.Now().Add(3 * time.Second); quiet < 2 && time.Now().Before(deadline); {
		drain(s)
		tt.Frame()
		if artLoading(s) {
			quiet = 0
			time.Sleep(5 * time.Millisecond)
		} else {
			quiet++
		}
	}
}

// artLoading tells whether artwork the window asked for is on its way.
func artLoading(s *shell) bool {
	for _, e := range s.art.m {
		if e.loading {
			return true
		}
	}
	return false
}

// renderSized draws the window tt shows at w by h, then gives it back
// its size: a shell drives one window, which a second tester of its view
// would take its context from, and its memos as it went (mount).
func renderSized(t *testing.T, s *shell, tt *ui.Tester, w, h float32, dir, name string) {
	t.Helper()
	tt.Resize(w, h)
	renderTo(t, s, tt, dir, name)
	tt.Resize(1280, 820)
	tt.Frame()
}

// renderMini draws the mini player at w by h, in a shell of its own of the
// app s runs, as the mini player's window has (mini.go).
func renderMini(t *testing.T, s *shell, w, h float32, dir, name string) {
	t.Helper()
	m := newShell(s.a, s.p)
	maps.Copy(m.loads, s.loads)
	x := newTester(t, m, m.miniView, w, h)
	renderTo(t, m, x, dir, name)
	x.Close()
}

// TestRender draws the main window's pages to MIXMUSIC_RENDER, for a look.
func TestRender(t *testing.T) {
	dir := os.Getenv("MIXMUSIC_RENDER")
	if dir == "" {
		t.Skip("MIXMUSIC_RENDER names no folder")
	}
	s := newTestShellOf(t, func(o *app.Options) { o.ProblemWait = -1 })
	album := media.Album{ID: "al-1", Source: media.SourceYouTube, Title: "Hurry Up, We're Dreaming", Artists: []media.Ref{{ID: "ar-m83", Name: "M83"}},
		Year: "2011", Tracks: testTracks}
	var items []media.Item
	for i := range 6 {
		a := album
		a.ID = "al-" + count(i)
		items = append(items, media.Item{Kind: media.ItemAlbum, Album: &a})
	}
	var trackItems []media.Item
	for i := range testTracks {
		trackItems = append(trackItems, media.Item{Kind: media.ItemTrack, Track: &testTracks[i]})
	}
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{
		{Title: "Listen again", Source: media.SourceYouTube, Items: trackItems},
		{Title: "Albums for you", Source: media.SourceYouTube, Items: items},
	}}
	s.loads["album:al-1"] = &loaded[media.Album]{done: true, value: album}
	s.loads["lyrics:spotify:2"] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "LRCLIB", Lines: []lyrics.Line{
		{TimeMs: 0, Text: "Stones remember every tide"}, {TimeMs: 4000, Text: "Sand keeps the shape of it"},
		{TimeMs: 9000, Text: "Quiet as the harbour light"}, {TimeMs: 14000, Text: "Slow wind over the pier"},
		{TimeMs: 19000, Text: "Lifts me, sets me down again"}, {TimeMs: 24000, Text: "Quiet as the harbour light"}}}}

	// Home's jump back in tile offers what played last.
	if err := s.svc.Collection.RecordPlay(testTracks[0]); err != nil {
		t.Fatal(err)
	}
	tt := newTester(t, s, s.view, 1280, 820)
	renderTo(t, s, tt, dir, "home-idle")

	s.p.PlayTracks(testTracks, 1)
	s.settle(t, func(st player.State) bool { return st.Playing })
	renderTo(t, s, tt, dir, "home-playing")

	s.navigate("/album/al-1")
	renderTo(t, s, tt, dir, "album")

	s.navigate("/now-playing")
	s.panel.Set("")
	renderTo(t, s, tt, dir, "now-playing")

	// The pages of what the user did: plays and likes, in the app's library.
	for i, tr := range testTracks {
		for range len(testTracks) - i {
			if err := s.svc.Collection.RecordPlay(tr); err != nil {
				t.Fatal(err)
			}
		}
		if tr.Source == media.SourceYouTube {
			if err := s.svc.Collection.SetLiked(context.Background(), tr, true); err != nil {
				t.Fatal(err)
			}
		}
	}
	s.navigate("/stats")
	renderTo(t, s, tt, dir, "stats")
	s.navigate("/library/liked")
	renderTo(t, s, tt, dir, "library-liked")
	signedOut := s.loads["accounts"]
	youtubeLibraryOf(s, ownPlaylist, savedPlaylist, plainPlaylist)
	s.navigate("/library/youtube")
	renderTo(t, s, tt, dir, "library-youtube")
	s.loads["accounts"] = signedOut
	// A song the user dislikes, muted in the queue and in its own pivot.
	s.setDisliked(testTracks[3], true)
	eventually(t, s, "the dislike", func() bool { return s.a.IsDisliked(testTracks[3].ID) })
	s.navigate("/library/disliked")
	s.panel.Set("queue")
	renderTo(t, s, tt, dir, "library-disliked")
	s.panel.Set("")

	s.loads["search:midnight"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{
		YouTube: media.SearchResults{Tracks: testTracks[:3], Albums: []media.Album{album}, Artists: []media.Artist{{ID: "ar-m83", Name: "M83", Source: media.SourceYouTube}}},
		Spotify: media.SearchResults{Tracks: testTracks[3:]}, SpotifySignedIn: true}}
	s.navigate(searchPath("midnight"))
	renderTo(t, s, tt, dir, "search")

	s.loads["moods"] = &loaded[[]youtube.MoodGroup]{done: true, value: []youtube.MoodGroup{
		{Title: "Moods & moments", Moods: []youtube.Mood{{Title: "Chill", Params: "a"}, {Title: "Commute", Params: "b"}, {Title: "Energy boosters", Params: "c"}, {Title: "Feel good", Params: "d"}, {Title: "Focus", Params: "e"}, {Title: "Party", Params: "f"}}},
		{Title: "Genres", Moods: []youtube.Mood{{Title: "Ambient", Params: "g"}, {Title: "Electronic", Params: "h"}, {Title: "Hip-hop", Params: "i"}}},
	}}
	s.navigate("/explore/moods")
	renderTo(t, s, tt, dir, "explore-moods")

	s.navigate("/settings/playback")
	renderTo(t, s, tt, dir, "settings-playback")
	renderSized(t, s, tt, 1280, 1700, dir, "settings-playback-tall")
	s.navigate("/settings/appearance")
	renderTo(t, s, tt, dir, "settings-appearance")
	s.navigate("/settings/accounts")
	renderTo(t, s, tt, dir, "settings-accounts")
	s.navigate("/settings/plugins")
	renderTo(t, s, tt, dir, "settings-plugins")
	s.navigate("/settings/appearance")
	renderSized(t, s, tt, 1280, 1500, dir, "settings-appearance-tall")
	s.navigate("/settings/desktop")
	renderTo(t, s, tt, dir, "settings-desktop")
	s.main = true // which tells of settings.json in a toast too
	brokenSettings(t, s, "{\n  \"theme\": \"aurora\",\n}")
	renderTo(t, s, tt, dir, "settings-desktop-file-problem")
	// The settings searched: what three sections hold, and nothing.
	s.navigate(settingsPath("playback", "spotify"))
	renderSized(t, s, tt, 1280, 1500, dir, "settings-find")
	s.navigate(settingsPath("", "aurora"))
	renderTo(t, s, tt, dir, "settings-find-theme")
	s.navigate(settingsPath("", "zzzz"))
	renderTo(t, s, tt, dir, "settings-find-none")

	renderMini(t, s, 420, 132, dir, "mini")
	renderMini(t, s, 340, 180, dir, "mini-narrow")
}

// TestRenderThemes draws the home page and the mini player in each
// built-in theme to MIXMUSIC_RENDER, for a look at their effects.
func TestRenderThemes(t *testing.T) {
	dir := os.Getenv("MIXMUSIC_RENDER")
	if dir == "" {
		t.Skip("MIXMUSIC_RENDER names no folder")
	}
	s := newTestShell(t)
	var items []media.Item
	for i := range testTracks {
		items = append(items, media.Item{Kind: media.ItemTrack, Track: &testTracks[i]})
	}
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{{Title: "Listen again", Source: media.SourceYouTube, Items: items}}}
	s.p.PlayTracks(testTracks, 1)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := newTester(t, s, s.view, 1280, 820)
	for _, theme := range []struct {
		id      string
		options map[string]string
	}{{"mix", nil}, {"mix", map[string]string{"texture": "slashes", "white-tiles": "true"}}, {"aurora", nil}, {"sakura", nil}, {"terminal", nil}, {"daylight", nil},
		{"greenroom", nil}, {"glasshouse", nil}, {"glass-dark", nil}, {"anime", nil}, {"mochi", nil}, {"material", nil}, {"material-dark", nil},
		{"walnut", nil}, {"walnut-light", nil}} {
		st := s.svc.Preferences.Get()
		st.FollowSystem, st.Theme = false, theme.id
		st.ThemeOptions = map[string]map[string]string{theme.id: theme.options}
		if _, err := s.svc.Preferences.Set(st); err != nil {
			t.Fatal(err)
		}
		s.refresh()
		name := theme.id
		if theme.options != nil {
			name += "-options"
		}
		s.navigate("/")
		renderTo(t, s, tt, dir, "theme-"+name)
		renderMini(t, s, 420, 132, dir, "theme-"+name+"-mini")
		if theme.id == "aurora" {
			s.navigate("/settings/appearance")
			renderSized(t, s, tt, 1280, 1700, dir, "theme-aurora-settings")
		}
	}
}

// TestRenderColorFiles draws the home page and the mini player of themes
// in the colours of pywal's and matugen's files to MIXMUSIC_RENDER, and the
// appearance settings that read them.
func TestRenderColorFiles(t *testing.T) {
	dir := os.Getenv("MIXMUSIC_RENDER")
	if dir == "" {
		t.Skip("MIXMUSIC_RENDER names no folder")
	}
	s := newTestShell(t)
	var items []media.Item
	for i := range testTracks {
		items = append(items, media.Item{Kind: media.ItemTrack, Track: &testTracks[i]})
	}
	s.loads["home"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{{Title: "Listen again", Source: media.SourceYouTube, Items: items}}}
	s.p.PlayTracks(testTracks, 1)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := newTester(t, s, s.view, 1280, 820)
	for _, c := range []struct{ name, file, theme string }{
		{"pywal", "pywal-3.8.json", "mix"}, {"pywal-light", "pywal-light.json", "daylight"},
		{"pywal-aurora", "pywal-3.8.json", "aurora"}, {"pywal-light-greenroom", "pywal-light.json", "greenroom"},
		{"matugen-mochi", "matugen-4.2.json", "mochi"}, {"matugen-terminal", "matugen-4.2.json", "terminal"},
	} {
		path, err := filepath.Abs(filepath.Join("..", "internal", "colorfile", "testdata", c.file))
		if err != nil {
			t.Fatal(err)
		}
		st := s.svc.Preferences.Get()
		st.FollowSystem, st.Theme, st.DynamicAccent = false, c.theme, false
		st.ColorSource, st.ColorFile = settings.ColorsFile, path
		if _, err := s.svc.Preferences.Set(st); err != nil {
			t.Fatal(err)
		}
		s.refresh()
		s.navigate("/")
		renderTo(t, s, tt, dir, "colors-"+c.name)
		renderMini(t, s, 420, 132, dir, "colors-"+c.name+"-mini")
		if c.name == "pywal" {
			s.navigate("/settings/appearance")
			renderSized(t, s, tt, 1280, 2200, dir, "colors-pywal-settings")
		}
	}
}

// TestRenderDialogs draws the dialogs to MIXMUSIC_RENDER, in a window as
// tall as usual and in one too short for them, at the largest text size,
// and the update offer in the themes whose panels differ.
func TestRenderDialogs(t *testing.T) {
	dir := os.Getenv("MIXMUSIC_RENDER")
	if dir == "" {
		t.Skip("MIXMUSIC_RENDER names no folder")
	}
	shell := func(theme string, scale float64) *shell {
		s := newTestShell(t)
		st := s.svc.Preferences.Get()
		st.FollowSystem, st.Theme, st.FontScale = false, theme, scale
		if _, err := s.svc.Preferences.Set(st); err != nil {
			t.Fatal(err)
		}
		s.refresh()
		return s
	}
	offer := testOffer
	for _, size := range []struct {
		name  string
		w, h  int
		scale float64
	}{{"", 1280, 820, 1}, {"-short", 911, 425, 1.3}, {"-shorter", 640, 360, 1.3}} {
		s := shell("mix", size.scale)
		s.setOffer(&offer)
		renderTo(t, s, testerOf(t, s, size.w, size.h), dir, "dialog-offer"+size.name)

		s = shell("mix", size.scale)
		s.ask("enable Hello", enableMessage, "enable", func() {})
		renderTo(t, s, testerOf(t, s, size.w, size.h), dir, "dialog-question"+size.name)

		s = shell("mix", size.scale)
		s.deleteYouTubePlaylist(ownPlaylist)
		renderTo(t, s, testerOf(t, s, size.w, size.h), dir, "dialog-delete-playlist"+size.name)

		s = shell("mix", size.scale)
		s.promptName("New mix", "Name", "late night drive", "create", func(string) {})
		renderTo(t, s, testerOf(t, s, size.w, size.h), dir, "dialog-prompt"+size.name)

		s = shell("mix", size.scale)
		tt := testerOf(t, s, size.w, size.h)
		s.paletteOpen.Set(true)
		renderTo(t, s, tt, dir, "dialog-palette"+size.name)
	}
	for _, theme := range []string{"aurora", "glasshouse", "mochi"} {
		s := shell(theme, 1)
		s.setOffer(&offer)
		renderTo(t, s, testerOf(t, s, 1280, 820), dir, "dialog-offer-"+theme)
	}
}
