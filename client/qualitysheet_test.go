package main

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/room/roomtest"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// youTubeOpus is the quality of a stream of YouTube Music.
var youTubeOpus = app.AudioQuality{From: app.FromStream, Codec: "Opus", Container: "WebM", Bitrate: 131, SampleRate: 48000, Channels: 2, YouTube: true}

// qualityWindow is a window of the shell, w by h, that plays the track t at the
// quality q.
func qualityWindow(t *testing.T, tr media.Track, q app.AudioQuality, w, h int) (*shell, *ui.Tester) {
	t.Helper()
	s := newTestShell(t)
	s.p.PlayTracks([]media.Track{tr, testTracks[1]}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, w, h)
	playsAt(t, s, q)
	drain(s)
	tt.Frame()
	return s, tt
}

// openQuality opens the sheet as the command palette does.
func openQuality(t *testing.T, s *shell, tt *ui.Tester) {
	t.Helper()
	runCommand(t, s, tt, "view.audioQuality")
	if _, ok := tt.AccessByRole(ui.RoleHeading, locales.AudioQualityTitle()); !ok {
		t.Fatalf("the command opens no sheet: %q", tt.Texts())
	}
}

// chosenRadio is the name of the radio button of the sheet that is chosen.
func chosenRadio(tt *ui.Tester) []string {
	var on []string
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleRadio && a.Checked {
			on = append(on, a.Name)
		}
	}
	return on
}

// TestQualityBadgeOpensTheSheet has the badge on the now playing page a button
// that names all of the quality, and opens the sheet, which tells the same in
// rows, and goes on with Escape. A new quality isn't read out.
func TestQualityBadgeOpensTheSheet(t *testing.T) {
	s, tt := qualityWindow(t, testTracks[0], youTubeOpus, 1280, 1000)
	show(s, tt, "/now-playing")
	name := locales.QualityBadgeLabel("Opus, 131 kbit/s, 48 kHz, stereo")
	badge, ok := tt.AccessByRole(ui.RoleButton, name)
	if !ok {
		t.Fatalf("no button %q: %q", name, tt.Texts())
	}
	if badge.Bounds.H < 32 {
		t.Errorf("the badge is %v high", badge.Bounds.H)
	}
	clickRole(t, s, tt, ui.RoleButton, name)
	tt.Advance(time.Second)
	for _, want := range []string{locales.TrackInfoFormat(), app.FormatName("Opus", "WebM"), "131 kbit/s", "48 kHz", "Stereo", locales.TrackInfoSource(), "YouTube Music"} {
		if !tt.HasText(want) {
			t.Errorf("the sheet doesn't tell %q: %q", want, tt.Texts())
		}
	}
	tt.Announcements()
	playsAt(t, s, app.AudioQuality{From: app.FromDownload, Codec: "AAC", Container: "MP4", Bitrate: 129, Average: true, SampleRate: 44100, Channels: 2, YouTube: true})
	drain(s)
	tt.Frame()
	if want := locales.TrackInfoDownloaded("YouTube Music"); !tt.HasText(want) || !tt.HasText(locales.QualitySheetKept()) || tt.HasText("48 kHz") {
		t.Errorf("the sheet doesn't follow what plays: %q", tt.Texts())
	}
	if said := tt.Announcements(); len(said) > 0 {
		t.Errorf("a new quality is read out: %q", said)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if s.qualityOpen().Peek() || tt.HasText(locales.TrackInfoFormat()) {
		t.Error("Escape leaves the sheet open")
	}
}

// TestQualityBadgeMovesNothing has the now playing page, and a phone's sheet,
// keep their controls in place as the badge comes.
func TestQualityBadgeMovesNothing(t *testing.T) {
	at := func(tt *ui.Tester, name string) ui.Rect {
		t.Helper()
		for _, a := range tt.AccessAll() {
			if a.Name == name && !a.Offscreen && a.Bounds.W > 0 {
				return a.Bounds
			}
		}
		t.Fatalf("no %q: %q", name, tt.Texts())
		return ui.Rect{}
	}
	check := func(where string, s *shell, tt *ui.Tester, control string) {
		t.Helper()
		playsAt(t, s, app.AudioQuality{})
		drain(s)
		tt.Frame()
		before := at(tt, control)
		playsAt(t, s, youTubeOpus)
		drain(s)
		tt.Frame()
		if !tt.HasText("Opus") {
			t.Fatalf("%s: no badge: %q", where, tt.Texts())
		}
		if after := at(tt, control); after != before {
			t.Errorf("%s: %q goes from %v to %v as the badge comes", where, control, before, after)
		}
	}
	s, tt := qualityWindow(t, testTracks[0], app.AudioQuality{}, 1280, 1000)
	show(s, tt, "/now-playing")
	check("the now playing page", s, tt, locales.LyricsFullScreen())
	s, tt = sheetShell(t)
	check("a phone's sheet", s, tt, locales.LyricsFullScreen())
	clickRole(t, s, tt, ui.RoleButton, locales.QualityBadgeLabel("Opus, 131 kbit/s, 48 kHz, stereo"))
	if tt.Advance(time.Second); !s.qualityOpen().Peek() || !tt.HasText(locales.TrackInfoFormat()) {
		t.Errorf("a tap on a phone's badge opens no sheet: %q", tt.Texts())
	}
}

// TestQualityChoiceSetsTheConnection has a choice of the sheet set the setting of
// the connection in use, which it names: Streaming, or the metered one alone. The
// arrows reach the choices, and one made keeps the focus.
func TestQualityChoiceSetsTheConnection(t *testing.T) {
	saver, normal, high := qualityName(settings.QualitySaver), qualityName(settings.QualityNormal), qualityName(settings.QualityBest)
	for _, metered := range []bool{false, true} {
		s, tt := qualityWindow(t, testTracks[0], youTubeOpus, 1280, 1000)
		s.metered.Set(metered)
		openQuality(t, s, tt)
		title := locales.AudioQualityStreaming()
		if metered {
			title = locales.AudioQualityMetered()
		}
		if _, ok := tt.AccessByRole(ui.RoleRadioGroup, title); !ok {
			t.Fatalf("metered %v: no choices of %q: %q", metered, title, tt.Texts())
		}
		if got := chosenRadio(tt); !slices.Equal(got, []string{high}) {
			t.Fatalf("metered %v: at first, %q is chosen", metered, got)
		}
		waits := locales.QualitySheetHighWaits(audioAsAccountTitle(), locales.AudioAsAccountEvery())
		if !tt.HasText(waits) {
			t.Errorf("metered %v: nothing tells what High waits for: %q", metered, tt.Texts())
		}
		clickRole(t, s, tt, ui.RoleRadio, saver)
		tt.Frame()
		set := s.svc.Preferences.Get()
		if got := map[bool]settings.Quality{false: set.Quality, true: set.OnMetered()}[metered]; got != settings.QualitySaver {
			t.Errorf("metered %v: %s saved %q", metered, saver, got)
		}
		if metered && set.Quality != settings.QualityBest || !metered && set.OnMetered() != "" {
			t.Errorf("metered %v: the other connection's went to %q, %q on metered", metered, set.Quality, set.OnMetered())
		}
		if got := chosenRadio(tt); !slices.Equal(got, []string{saver}) || tt.HasText(waits) {
			t.Errorf("metered %v: after %s, %q is chosen: %q", metered, saver, got, tt.Texts())
		}
		if e, _ := tt.AccessByRole(ui.RoleRadio, saver); !e.Focused {
			t.Errorf("metered %v: the choice made lost the focus", metered)
		}
		tt.Key(0, ui.KeyTab)
		tt.Key(ui.Shift, ui.KeyTab)
		tt.Key(0, ui.KeyDown)
		tt.Key(0, ui.KeySpace)
		drain(s)
		tt.Frame()
		if got := chosenRadio(tt); !slices.Equal(got, []string{normal}) {
			t.Errorf("metered %v: Down and Space chose %q", metered, got)
		}
	}
}

// TestQualitySheetFollowsTheConnection names the setting of the connection as it
// turns metered with the sheet open.
func TestQualitySheetFollowsTheConnection(t *testing.T) {
	s, tt := qualityWindow(t, testTracks[0], youTubeOpus, 1280, 1000)
	openQuality(t, s, tt)
	if tt.HasText(locales.AudioQualityMetered()) {
		t.Fatalf("the sheet names the metered setting: %q", tt.Texts())
	}
	s.metered.Set(true)
	tt.Frame()
	if !tt.HasText(locales.AudioQualityMetered()) {
		t.Errorf("the connection turned metered, and the sheet shows %q", tt.Texts())
	}
}

// TestServerQualityChoiceSetsTheConnection has the choices of a server's song
// set the quality of the connection in use, which they name: the metered one's
// first is Same as Server quality (#1620).
func TestServerQualityChoiceSetsTheConnection(t *testing.T) {
	song := media.Track{ID: "srv:1", Source: media.SourceServer, Title: "Ferry", Artists: []media.Ref{{Name: "Harbour"}}}
	s, tt := qualityWindow(t, song, app.AudioQuality{From: app.FromServer, Codec: "FLAC"}, 1280, 1000)
	openQuality(t, s, tt)
	names := serverQualityLabels()
	for _, c := range []struct {
		metered                 bool
		title, first, choose    string
		quality, meteredQuality int
	}{
		{false, locales.ServerSettingsQuality(), names[0], names[1], 320, 0},
		{true, locales.ServerSettingsQualityMetered(), locales.ServerSettingsQualitySame(), names[3], 320, 128},
	} {
		s.metered.Set(c.metered)
		tt.Frame()
		if _, ok := tt.AccessByRole(ui.RoleRadioGroup, c.title); !ok {
			t.Fatalf("metered %v: no choices of %q: %q", c.metered, c.title, tt.Texts())
		}
		if got := chosenRadio(tt); !slices.Equal(got, []string{c.first}) {
			t.Errorf("metered %v: at first, %q is chosen, not %q", c.metered, got, c.first)
		}
		clickRole(t, s, tt, ui.RoleRadio, c.choose)
		tt.Frame()
		if set := s.svc.Preferences.Get(); set.ServerQuality != c.quality || set.ServerQualityOnMetered != c.meteredQuality {
			t.Errorf("metered %v: %s saved %d, and %d on metered", c.metered, c.choose, set.ServerQuality, set.ServerQualityOnMetered)
		}
		if got := chosenRadio(tt); !slices.Equal(got, []string{c.choose}) {
			t.Errorf("metered %v: after %s, %q is chosen", c.metered, c.choose, got)
		}
	}
}

// TestQualityChoicesOfTheSource offers each source its own choices, or tells why
// it has none.
func TestQualityChoicesOfTheSource(t *testing.T) {
	yt, sp := media.Track{Source: media.SourceYouTube}, media.Track{Source: media.SourceSpotify}
	file, server, radio := media.Track{Source: media.SourceFile}, media.Track{Source: media.SourceServer}, media.Track{Source: media.SourceRadio}
	for _, c := range []struct {
		name    string
		t       media.Track
		q       app.AudioQuality
		spotify bool
		want    string
	}{
		{"a stream", yt, youTubeOpus, false, choicesYouTube},
		{"a song that loads", yt, app.AudioQuality{}, false, choicesYouTube},
		{"a song with a file of the user's", yt, app.AudioQuality{From: app.FromFile, Codec: "FLAC"}, false, choicesFile},
		{"a Spotify track on YouTube Music", sp, youTubeOpus, false, choicesYouTube},
		{"a Spotify track that loads", sp, app.AudioQuality{}, false, choicesYouTube},
		{"Spotify's player", sp, app.AudioQuality{From: app.FromSpotify}, true, choicesSpotify},
		{"Spotify's player as it loads", sp, app.AudioQuality{}, true, choicesSpotify},
		{"a file", file, app.AudioQuality{}, false, choicesFile},
		{"a server's song", server, app.AudioQuality{From: app.FromServer, Codec: "OPUS"}, false, choicesServer},
		{"a server's download", server, app.AudioQuality{From: app.FromDownload, Codec: "FLAC"}, false, choicesServer},
		{"a station", radio, app.AudioQuality{From: app.FromRadio, Codec: "AAC"}, false, choicesOther},
	} {
		if got := choicesOf(c.t, c.q, c.spotify); got != c.want {
			t.Errorf("%s: %s, not %s", c.name, got, c.want)
		}
	}

	own := app.AudioQuality{From: app.FromFile, Codec: "FLAC", Container: "FLAC", SampleRate: 96000, BitDepth: 24, Channels: 2}
	s, tt := qualityWindow(t, testTracks[0], own, 1280, 1000)
	openQuality(t, s, tt)
	if !tt.HasText(locales.QualitySheetFile()) || !tt.HasText("24-bit") || len(chosenRadio(tt)) > 0 || tt.HasText(locales.QualitySheetNext()) || tt.HasText(locales.QualitySheetNow()) {
		t.Errorf("a file of the user's: %q", tt.Texts())
	}
	// With nothing to play, the sheet still opens, with YouTube Music's choices.
	s = newTestShell(t)
	tt = testerOf(t, s, 1280, 1000)
	openQuality(t, s, tt)
	if !tt.HasText(locales.NowPlayingNothing()) || len(chosenRadio(tt)) != 1 {
		t.Errorf("with nothing to play: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, locales.TrackInfoMenuItem()); ok {
		t.Error("with nothing to play, the sheet links to Track info")
	}
}

// TestQualitySheetTellsWhatChanges tells whether a new choice changes the song
// that plays, by where it plays from (#1619).
func TestQualitySheetTellsWhatChanges(t *testing.T) {
	now, next := locales.QualitySheetNow(), locales.QualitySheetNext()
	tells := func(what string, tt *ui.Tester, want string) {
		t.Helper()
		if tt.HasText(now) != (want == now) || tt.HasText(next) != (want == next) {
			t.Errorf("%s: %q", what, tt.Texts())
		}
	}
	cached, downloaded, cast := youTubeOpus, youTubeOpus, youTubeOpus
	cached.From, downloaded.From, cast.Device = app.FromCache, app.FromDownload, "Kitchen"
	server := testTracks[0]
	server.ID, server.Source = "srv:1", media.SourceServer

	s, tt := qualityWindow(t, server, app.AudioQuality{From: app.FromServer, Codec: "OPUS"}, 1280, 1000)
	openQuality(t, s, tt)
	tells("a server's song", tt, next)
	s.p.PlayTracks([]media.Track{testTracks[0]}, 0)
	s.settle(t, func(st player.State) bool {
		cur, _ := st.Current()
		return cur.Track.ID == testTracks[0].ID && st.Playing && !st.Loading
	})
	for _, c := range []struct {
		name string
		q    app.AudioQuality
		want string
	}{{"a stream", youTubeOpus, now}, {"a download", downloaded, next}, {"a cached song", cached, now}, {"on a cast device", cast, next}} {
		playsAt(t, s, c.q)
		drain(s)
		tt.Frame()
		tells(c.name, tt, c.want)
	}

	playsAt(t, s, youTubeOpus)
	st := s.play.Peek()
	st.Live = true
	s.play.Set(st)
	tt.Frame()
	tells("a live stream", tt, next)

	s = newTestShell(t)
	tt = testerOf(t, s, 1280, 1000)
	openQuality(t, s, tt)
	tells("nothing", tt, next)
}

// TestQualitySheetInARoom tells that a choice counts from the next song while
// guests listen, for whom the one that plays would stop.
func TestQualitySheetInARoom(t *testing.T) {
	n := roomtest.New()
	desk, lap := newSongRoomShell(t, n, "Desk"), newSongRoomShell(t, n, "Lap")
	dt, lt := testerOf(t, desk, 1280, 1000), tester(t, lap)
	desk.p.PlayTracks([]media.Track{testTracks[0]}, 0)
	desk.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	if err := desk.a.Rooms().Start(); err != nil {
		t.Fatal(err)
	}
	openQuality(t, desk, dt)
	until(t, desk, dt, "the song that plays, with no guest", func() bool { return dt.HasText(locales.QualitySheetNow()) })
	joinByLink(t, desk, dt, lap, lt)
	untilBoth(t, desk, dt, lap, lt, "the next song, with a guest", func() bool { return dt.HasText(locales.QualitySheetNext()) })
	lap.a.Rooms().Leave()
	untilBoth(t, desk, dt, lap, lt, "the song that plays, the guest gone", func() bool { return dt.HasText(locales.QualitySheetNow()) })
}

// TestQualityFacts tells the numbers of what plays and where it comes from.
func TestQualityFacts(t *testing.T) {
	yt, server := media.Track{Source: media.SourceYouTube}, media.Track{Source: media.SourceServer}
	for _, c := range []struct {
		name string
		t    media.Track
		q    app.AudioQuality
		want string
	}{
		{"a stream", yt, youTubeOpus, "Opus in WebM|131 kbit/s|48 kHz|Stereo|YouTube Music"},
		{"from the cache", media.Track{Source: media.SourceSpotify}, app.AudioQuality{From: app.FromCache, Codec: "Opus", Container: "WebM", YouTube: true}, "Opus in WebM|YouTube Music, from the offline cache"},
		{"a server's smaller copy", server, app.AudioQuality{From: app.FromServer, Codec: "MP3", Bitrate: 128, AtMost: true, Smaller: true}, "MP3|A transcode of at most 128 kbit/s|Music server"},
		{"on a cast device", yt, app.AudioQuality{Device: "Kitchen"}, "Kitchen chooses the quality|YouTube Music"},
		{"Spotify's player", media.Track{Source: media.SourceSpotify}, app.AudioQuality{From: app.FromSpotify}, "Spotify tells MixMusic nothing of its audio|Spotify"},
	} {
		var got []string
		for _, r := range qualityFacts(c.t, c.q) {
			got = append(got, r.value)
		}
		if got := strings.Join(got, "|"); got != c.want {
			t.Errorf("%s: %q, not %q", c.name, got, c.want)
		}
	}
}

// TestOutputLine tells the device, its rate and what changes the sound, and
// Track info's words where MixMusic has the device to itself.
func TestOutputLine(t *testing.T) {
	flac := audio.Format{Codec: "FLAC", SampleRate: 44100, BitDepth: 16, Channels: 2}
	loud := func(l audio.Loaded) audio.Loaded { l.Ready, l.Gain, l.Volume = true, 1, 1; return l }
	for _, c := range []struct {
		name string
		l    audio.Loaded
		set  func(*settings.Settings)
		gone bool
		want string
	}{
		{"as it is", loud(audio.Loaded{Rate: 48000, Format: audio.Format{SampleRate: 48000, Channels: 2}}), nil, false, "System default, shared with other apps"},
		{"no rate told", loud(audio.Loaded{}), nil, false, "System default, shared with other apps"},
		{"converted, on a device chosen", loud(audio.Loaded{Rate: 48000, Format: flac}), func(st *settings.Settings) { st.OutputDevice = settings.OutputDevice{ID: "a", Name: "DAC"} }, false,
			"DAC, shared with other apps, converted to 48 kHz"},
		{"on the default in its place", loud(audio.Loaded{Rate: 48000}), func(st *settings.Settings) { st.OutputDevice = settings.OutputDevice{ID: "a", Name: "DAC"} }, true,
			"System default, shared with other apps"},
		{"the equalizer, and the volume", audio.Loaded{Ready: true, Rate: 48000, Volume: 0.8, Gain: 0.5}, func(st *settings.Settings) { st.Equalizer.Enabled = true }, false,
			"System default, shared with other apps, with MixMusic's effects, volume at 80%"},
		{"evened out", loud(audio.Loaded{Rate: 48000, Trim: -3}), nil, false, "System default, shared with other apps, with MixMusic's effects"},
		{"5.1 on two speakers", loud(audio.Loaded{Rate: 48000, Format: audio.Format{SampleRate: 48000, Channels: 6}, Played: audio.Played{Channels: 2}}), nil, false,
			"System default, shared with other apps, mixed down to stereo"},
	} {
		set := settings.Default()
		if c.set != nil {
			c.set(&set)
		}
		if got := outputLine(app.TrackInfo{Engine: &c.l}, set, player.State{Speed: 1}, c.gone); got != c.want {
			t.Errorf("%s: %q, not %q", c.name, got, c.want)
		}
	}
}

// TestOutputLineEffects names MixMusic's effects while one is on that the engine
// plays, and none while they are off, or Sound effects leaves them alone.
func TestOutputLineEffects(t *testing.T) {
	line := func(set func(*settings.Settings), st player.State) string {
		all := settings.Default()
		if set != nil {
			set(&all)
		}
		return outputLine(app.TrackInfo{Engine: &audio.Loaded{Ready: true, Rate: 48000, Gain: 1, Volume: 1}}, all, st, false)
	}
	const plain = "System default, shared with other apps"
	eq := func(fn func(q *settings.Equalizer)) func(*settings.Settings) {
		return func(st *settings.Settings) { fn(&st.Equalizer) }
	}
	for _, c := range []struct {
		name string
		set  func(*settings.Settings)
		st   player.State
		on   bool
	}{
		{"none", nil, player.State{Speed: 1}, false},
		{"no speed told", nil, player.State{}, false},
		{"equalizer", eq(func(q *settings.Equalizer) { q.Enabled = true }), player.State{}, true},
		{"equalizer, Sound effects off", eq(func(q *settings.Equalizer) { q.Enabled, q.Effects = true, false }), player.State{}, false},
		{"crossfeed", eq(func(q *settings.Equalizer) { q.Crossfeed = 1 }), player.State{}, true},
		{"width", eq(func(q *settings.Equalizer) { q.Width = 0 }), player.State{}, true},
		{"reverb", eq(func(q *settings.Equalizer) { q.Reverb.On = true }), player.State{}, true},
		{"echo", eq(func(q *settings.Equalizer) { q.Echo.On = true }), player.State{}, true},
		{"reverb and echo, Sound effects off", eq(func(q *settings.Equalizer) { q.Reverb.On, q.Echo.On, q.Effects = true, true, false }), player.State{}, false},
		{"balance, Sound effects off", eq(func(q *settings.Equalizer) { q.Balance, q.Effects = 1, false }), player.State{}, true},
		{"mono", eq(func(q *settings.Equalizer) { q.Mono = true }), player.State{}, true},
		{"headphones", eq(func(q *settings.Equalizer) { q.Headphones.ID = "a" }), player.State{}, true},
		{"speed", nil, player.State{Speed: 1.5}, true},
		{"pitch", nil, player.State{Speed: 1, Pitch: 3}, true},
		{"sound mood", nil, player.State{Speed: 1, Mood: settings.MoodNightcore}, true},
	} {
		want := plain
		if c.on {
			want += ", with MixMusic's effects"
		}
		if got := line(c.set, c.st); got != want {
			t.Errorf("%s: %q, not %q", c.name, got, want)
		}
	}

	// Having the device to itself, it says nothing until the output told how.
	set := settings.Default()
	info := app.TrackInfo{Engine: &audio.Loaded{Ready: true, Gain: 1, Volume: 1, Exact: true}, Exclusive: &app.Exclusive{On: true}}
	if got := outputLine(info, set, player.State{}, false); got != "" {
		t.Errorf("before the output told how it plays: %q", got)
	}
}

// TestQualityOutputFollowsTheVolume shows the output of what plays in the sheet,
// and the volume as it changes.
func TestQualityOutputFollowsTheVolume(t *testing.T) {
	was := nowPlays
	t.Cleanup(func() { nowPlays = was })
	nowPlays = func(s *shell) app.TrackInfo {
		v := s.p.State().Volume
		return app.TrackInfo{Engine: &audio.Loaded{Ready: true, Rate: 48000, Volume: v, Gain: v * v}}
	}
	s, tt := qualityWindow(t, testTracks[0], youTubeOpus, 1280, 1000)
	s.p.SetVolume(1)
	s.settle(t, func(st player.State) bool { return st.Volume == 1 })
	openQuality(t, s, tt)
	line := func(change string) string {
		if change != "" {
			change = ", " + change
		}
		return "System default, shared with other apps" + change
	}
	if !tt.HasExactText(line("")) {
		t.Fatalf("no output: %q", tt.Texts())
	}
	s.p.SetVolume(0.5)
	s.settle(t, func(st player.State) bool { return st.Volume == 0.5 })
	drain(s)
	tt.Frame()
	if !tt.HasExactText(line("volume at 50%")) {
		t.Errorf("the volume turned down, the sheet shows %q", tt.Texts())
	}
}

// TestQualitySheetSurround has the switch of 5.1 surround for a song that has
// some alone, which turns the setting.
func TestQualitySheetSurround(t *testing.T) {
	s, tt := qualityWindow(t, testTracks[0], youTubeOpus, 1280, 1000)
	openQuality(t, s, tt)
	if _, ok := tt.AccessByRole(ui.RoleSwitch, locales.SurroundTitle()); ok {
		t.Fatal("a song in stereo has the switch of 5.1")
	}
	st := s.play.Peek()
	src := *st.Source
	src.SurroundURL = "https://example.com/surround"
	st.Source = &src
	s.play.Set(st)
	tt.Frame()
	was := s.svc.Preferences.Get().Surround
	clickRole(t, s, tt, ui.RoleSwitch, locales.SurroundTitle())
	if now := s.svc.Preferences.Get().Surround; now == was {
		t.Errorf("the switch leaves 5.1 at %v", now)
	}
}

// TestQualitySheetLinks closes the sheet for Track info, and for the group of
// Settings › Playback.
func TestQualitySheetLinks(t *testing.T) {
	s, tt := qualityWindow(t, testTracks[0], youTubeOpus, 1280, 1000)
	openQuality(t, s, tt)
	clickRole(t, s, tt, ui.RoleButton, locales.PodcastsSettingsPlayback())
	tt.Advance(time.Second)
	if got := s.router.Path(); got != "/settings/playback" || s.qualityOpen().Peek() {
		t.Errorf("the link goes to %q, the sheet open: %v", got, s.qualityOpen().Peek())
	}
	openQuality(t, s, tt)
	clickRole(t, s, tt, ui.RoleButton, locales.TrackInfoMenuItem())
	if s.qualityOpen().Peek() || s.trackInfoSubject().Peek() != testTracks[0].ID {
		t.Errorf("the link shows the Track info of %q, the sheet open: %v", s.trackInfoSubject().Peek(), s.qualityOpen().Peek())
	}
}

// TestQualitySheetLeavesTheNowSheet shows Settings › Playback from the badge of a
// phone's now playing sheet though that page is there already, under the sheet.
func TestQualitySheetLeavesTheNowSheet(t *testing.T) {
	s, tt := sheetShell(t)
	playsAt(t, s, youTubeOpus)
	s.phone.sheetSig().Set(false)
	s.navigate("/settings/playback")
	settle(tt)
	s.openNowSheet()
	settle(tt)
	openQuality(t, s, tt)
	clickRole(t, s, tt, ui.RoleButton, locales.PodcastsSettingsPlayback())
	settle(tt)
	if s.phone.sheetSig().Peek() || s.router.Path() != "/settings/playback" {
		t.Errorf("the link leaves the now playing sheet open: %v, at %q", s.phone.sheetSig().Peek(), s.router.Path())
	}
}

// TestQualitySheetLeavesTheStage shows Settings › Playback from the sheet opened
// over the full-screen lyrics, which close.
func TestQualitySheetLeavesTheStage(t *testing.T) {
	s, tt := qualityWindow(t, testTracks[0], youTubeOpus, 1280, 1000)
	s.toggleStage()
	drain(s)
	tt.Advance(time.Second)
	if !s.stageOpen().Peek() {
		t.Fatal("no full-screen lyrics")
	}
	openQuality(t, s, tt)
	clickRole(t, s, tt, ui.RoleButton, locales.PodcastsSettingsPlayback())
	tt.Advance(time.Second)
	if s.stageOpen().Peek() || s.router.Path() != "/settings/playback" {
		t.Errorf("the link leaves the full-screen lyrics open: %v, at %q", s.stageOpen().Peek(), s.router.Path())
	}
}

// TestQualitySheetGivesTheFocusBack has the badge the sheet was opened from with
// the focus as Escape closes it, though a choice made the page again.
func TestQualitySheetGivesTheFocusBack(t *testing.T) {
	s, tt := qualityWindow(t, testTracks[0], youTubeOpus, 1280, 1000)
	show(s, tt, "/now-playing")
	badge := locales.QualityBadgeLabel(youTubeOpus.Long())
	for _, choose := range []bool{false, true} {
		focusOn(t, tt, badge)
		tt.Key(0, ui.KeyEnter)
		tt.Advance(time.Second)
		if !s.qualityOpen().Peek() {
			t.Fatal("Enter on the badge opens no sheet")
		}
		if choose {
			was := s.set.Quality
			clickRole(t, s, tt, ui.RoleRadio, qualityName(settings.QualitySaver))
			if s.set.Quality == was {
				t.Fatalf("the choice stays %q", was)
			}
		}
		tt.Key(0, ui.KeyEscape)
		tt.Advance(time.Second)
		drain(s)
		tt.Frame()
		if got := focusedName(tt); s.qualityOpen().Peek() || got != badge {
			t.Errorf("a choice made: %v; closed, the focus is on %q, the sheet open: %v", choose, got, s.qualityOpen().Peek())
		}
	}
}

// TestQualityOfAQueueKept says nothing of the engine opening a song while the
// queue of the last time waits, paused.
func TestQualityOfAQueueKept(t *testing.T) {
	s := newTestShellWith(t, nil, func(a *app.App) player.Services { return testPlayer{a: a} },
		player.Saved{Tracks: []media.Track{testTracks[0], testTracks[1]}})
	tt := testerOf(t, s, 1280, 1000)
	drain(s)
	settle(tt)
	openQuality(t, s, tt)
	if !tt.HasText(testTracks[0].Title) || tt.HasText(locales.TrackInfoEngineOpening()) {
		t.Errorf("a song that waits: %q", tt.Texts())
	}
}

// TestQualityInTheBar has the badge in the player bar once the user shows it in
// the bar's editor, off at first, with one badge, which opens the sheet.
func TestQualityInTheBar(t *testing.T) {
	flac := app.AudioQuality{From: app.FromFile, Codec: "FLAC", Container: "FLAC", SampleRate: 96000, BitDepth: 24, Channels: 2}
	name := locales.QualityBadgeLabel("Lossless, FLAC, 24-bit, 96 kHz")
	for _, layout := range []settings.Layout{settings.LayoutTiles, settings.LayoutGlass} {
		s, tt := arrangedShell(t, layout, 1700, nil)
		playsAt(t, s, flac)
		show(s, tt, "/stats")
		if _, ok := tt.AccessByRole(ui.RoleButton, name); ok {
			t.Fatalf("%s: the bar has the badge at first", layout)
		}
		openArrangeEditor(t, s, tt)
		click(t, s, tt, locales.HomeEditShowTitle(locales.AudioQualityTitle()))
		if kept := barKept(s); !slices.Contains(kept, barQuality) {
			t.Fatalf("%s: settings.json keeps %q", layout, kept)
		}
		show(s, tt, "/stats")
		badge, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok {
			t.Fatalf("%s: shown in the editor, the bar has no badge: %q", layout, tt.Texts())
		}
		queue, _ := tt.AccessNamed(locales.PlayerQueue())
		if badge.Bounds.X+badge.Bounds.W > queue.Bounds.X || badge.Bounds.Y+badge.Bounds.H/2 != queue.Bounds.Y+queue.Bounds.H/2 {
			t.Errorf("%s: the badge is at %v, the queue's button at %v", layout, badge.Bounds, queue.Bounds)
		}
		clickRole(t, s, tt, ui.RoleButton, name)
		if tt.Advance(time.Second); !s.qualityOpen().Peek() {
			t.Errorf("%s: the bar's badge opens no sheet", layout)
		}
	}
}

// TestQualityFitsTheBar shows the badge in the player bar only where it pushes no
// button after it out: in no window too narrow, and in all from some width on.
func TestQualityFitsTheBar(t *testing.T) {
	flac := app.AudioQuality{From: app.FromFile, Codec: "FLAC", Container: "FLAC", SampleRate: 96000, BitDepth: 24, Channels: 2}
	name := locales.QualityBadgeLabel("Lossless, FLAC, 24-bit, 96 kHz")
	for _, layout := range []settings.Layout{settings.LayoutTiles, settings.LayoutGlass} {
		s, tt := arrangedShell(t, layout, 1280, func(st *settings.Settings) { st.PlayerBar = []settings.Arranged{{Key: barQuality}} })
		playsAt(t, s, flac)
		shown := map[float32]bool{}
		for w := float32(620); w <= 1300; w += 20 {
			tt.Resize(w, 900)
			drain(s)
			tt.Advance(100 * time.Millisecond)
			_, shown[w] = tt.AccessByRole(ui.RoleButton, name)
			// Its own width must not depend on whether it shows: it would come
			// and go with each frame.
			for range 3 {
				tt.Advance(16 * time.Millisecond)
				if _, on := tt.AccessByRole(ui.RoleButton, name); on != shown[w] {
					t.Fatalf("%s, %v wide: the badge comes and goes", layout, w)
				}
			}
			for _, label := range []string{locales.EpisodeLyrics(), locales.PlayerQueue(), locales.PlayerMiniPlayer()} {
				if b, ok := tt.AccessNamed(label); !ok || b.Offscreen || b.Bounds != b.UnclippedBounds {
					t.Errorf("%s, %v wide, the badge %v: %q isn't whole: %+v", layout, w, shown[w], label, b.Bounds)
				}
			}
		}
		if shown[620] || !shown[900] || shown[960] || !shown[1080] || !shown[1300] {
			t.Errorf("%s: the badge shows at %v", layout, shown)
		}
	}
}

// TestQualityTakesNoButtonsRoom compares the buttons at the end of the bar with
// the badge and without it, in windows of every width, with devices to choose, the
// comments and a sleep timer: each one is there, where it was, as wide as it was.
func TestQualityTakesNoButtonsRoom(t *testing.T) {
	flac := app.AudioQuality{From: app.FromFile, Codec: "FLAC", Container: "FLAC", SampleRate: 96000, BitDepth: 24, Channels: 2}
	name := locales.QualityBadgeLabel("Lossless, FLAC, 24-bit, 96 kHz")
	type place struct {
		role ui.AccessRole
		x, w int
	}
	for _, layout := range []settings.Layout{settings.LayoutTiles, settings.LayoutGlass, settings.LayoutBlend} {
		for _, timer := range []bool{false, true} {
			bars, badges := map[bool]map[int][]place{}, 0
			for _, on := range []bool{false, true} {
				bars[on] = map[int][]place{}
				s, tt := arrangedShell(t, layout, 960, func(st *settings.Settings) { st.PlayerBar = []settings.Arranged{{Key: barQuality, Hidden: !on}} })
				s.loads[outputDevicesKey] = &loaded[[]app.OutputDevice]{done: true, value: []app.OutputDevice{{ID: "a", Name: "Speakers"}, {ID: "b", Name: "DAC"}}}
				playsAt(t, s, flac)
				if timer {
					s.p.StartSleep(player.SleepTimer{Mode: player.SleepMinutes, N: 20})
					s.settle(t, func(st player.State) bool { return st.Sleep != nil })
				}
				for w := 960; w <= 1960; w += 40 {
					tt.Resize(float32(w), 900)
					drain(s)
					tt.Advance(100 * time.Millisecond)
					lyrics, ok := tt.AccessNamed(locales.EpisodeLyrics())
					if !ok {
						t.Fatalf("%s, %d wide: no lyrics button", layout, w)
					}
					for _, a := range tt.AccessAll() {
						if (a.Role == ui.RoleButton || a.Role == ui.RoleSlider) && a.UnclippedBounds.Y > 800 && a.UnclippedBounds.X >= lyrics.UnclippedBounds.X {
							bars[on][w] = append(bars[on][w], place{a.Role, int(math.Round(float64(a.UnclippedBounds.X))), int(math.Round(float64(a.UnclippedBounds.W)))})
						}
					}
					if _, ok := tt.AccessByRole(ui.RoleButton, name); ok {
						badges++
					}
				}
			}
			if badges < 20 {
				t.Errorf("%s, a timer: %v: the badge shows in %d windows", layout, timer, badges)
			}
			for w := 960; w <= 1960; w += 40 {
				if got, want := bars[true][w], bars[false][w]; !slices.Equal(got, want) {
					t.Errorf("%s, %d wide, a timer: %v: with the badge, the buttons are at %v, without it at %v", layout, w, timer, got, want)
				}
			}
		}
	}
}

// TestQualityKeepsItsRoom moves nothing in the bar between two songs, while the
// next one's quality isn't known yet, and gives the room back once nothing plays.
func TestQualityKeepsItsRoom(t *testing.T) {
	s, tt := arrangedShell(t, settings.LayoutTiles, 1280, func(st *settings.Settings) { st.PlayerBar = []settings.Arranged{{Key: barQuality}} })
	next := func() float32 {
		t.Helper()
		drain(s)
		tt.Advance(100 * time.Millisecond)
		b, ok := tt.AccessNamed(locales.PlayerNext())
		if !ok {
			t.Fatal("no Next")
		}
		return b.Bounds.X
	}
	name := locales.QualityBadgeLabel(youTubeOpus.Long())
	before := next()
	playsAt(t, s, youTubeOpus)
	with := next()
	if _, ok := tt.AccessByRole(ui.RoleButton, name); !ok || with >= before {
		t.Fatalf("the badge shows: %v, Next at %v, before it at %v", ok, with, before)
	}
	playsAt(t, s, app.AudioQuality{})
	if got := next(); got != with {
		t.Errorf("while the next quality isn't known, Next moves from %v to %v", with, got)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, name); ok {
		t.Error("the badge of the last song stays")
	}
	s.play.Set(player.State{Speed: 1, Volume: 1})
	tt.Advance(100 * time.Millisecond)
	if b, ok := tt.AccessNamed(locales.PlayerNext()); !ok || b.Bounds.X != before {
		t.Errorf("with nothing playing, Next is at %v, before any badge it was at %v", b.Bounds.X, before)
	}
}

// TestQualitySheetOfSoloist tells, of a Spotify track Spotify Soloist plays,
// the quality Soloist tells, and where a Spotify app chooses it (#1951).
func TestQualitySheetOfSoloist(t *testing.T) {
	if !app.SoloistRunsHere() {
		t.Skip("Spotify has no Soloist for this computer")
	}
	s, tt := qualityWindow(t, testTracks[1], app.AudioQuality{From: app.FromSpotify, Tier: app.TierLossless, BitDepth: 24}, 1280, 1000)
	st := s.svc.Preferences.Get()
	st.SpotifyOn, st.SpotifyPlayback = true, settings.SpotifyPlaybackSoloist
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	openQuality(t, s, tt)
	until(t, s, tt, "the sheet", func() bool { return tt.HasText(locales.QualitySheetSoloist()) && tt.HasText("Lossless, 24-bit") })
	if tt.HasText(locales.TrackInfoQualitySpotify()) || tt.HasText(locales.QualitySheetConnect()) {
		t.Errorf("the sheet tells of another way: %q", tt.Texts())
	}
}
