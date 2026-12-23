//go:build windows && (amd64 || arm64) && !noasio

package main

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// asioShell is a test shell of a computer whose speakers are its only
// device, and whose registry lists the ASIO drivers drivers returns.
func asioShell(t *testing.T, drivers func() []output.ASIODriver) *shell {
	t.Helper()
	s := newTestShellOf(t, func(o *app.Options) {
		o.OutputDevices = func() ([]app.OutputDevice, error) {
			return []app.OutputDevice{{ID: "sp", Name: "Speakers", Default: true}}, nil
		}
		o.ASIODrivers = func() ([]output.ASIODriver, error) { return drivers(), nil }
	})
	st := s.svc.Preferences.Get()
	st.SpotifyPlayback = settings.SpotifyPlaybackMatch
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	return s
}

// settleASIO lets the window list the devices and the ASIO drivers.
func settleASIO(t *testing.T, s *shell, tt *ui.Tester) {
	t.Helper()
	settleOutput(t, s, tt)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		drain(s)
		tt.Frame()
		l, _ := s.loads[asioDriversKey].(*loaded[[]output.ASIODriver])
		if l != nil && l.done && !l.again && l.answers == l.asks {
			drain(s)
			tt.Frame()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the window didn't take the ASIO drivers: %q", tt.Texts())
		}
	}
}

// playingASIO has the settings hear that the player plays as x tells,
// until the test ends.
func playingASIO(t *testing.T, x func(s *shell) app.Exclusive) {
	t.Helper()
	was := asioPlaying
	asioPlaying = x
	t.Cleanup(func() { asioPlaying = was })
}

// TestASIOSettings lists the ASIO drivers that play after the devices in
// Settings › Playback › Sound, and those that can't, greyed, with why,
// beside Steinberg's logo and trademark; a driver chosen plays alone,
// without Exclusive mode's switch, setting the effects aside, picks its
// pair of outputs while it has two pairs or more, and says why it can't play;
// a search that finds the device's row finds the logo with it (#928).
func TestASIOSettings(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = false
	s := asioShell(t, func() []output.ASIODriver { return testDrivers })
	tt := testerOf(t, s, 1280, 6000)
	show(s, tt, "/settings/playback")
	settleASIO(t, s, tt)
	if _, ok := tt.Find(locales.AsioLogo()); !ok {
		t.Fatalf("no ASIO Compatible logo beside the drivers: %q", tt.Texts())
	}
	for _, want := range []string{locales.AsioNote(), locales.AsioTrademark(), locales.Asio32Bit("Old interface"),
		locales.AsioMissing("Gone driver"), locales.ExclusiveTitle()} {
		if !slices.Contains(tt.Texts(), want) {
			t.Errorf("no %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText(locales.AsioOutputs()) {
		t.Error("a choice of outputs with no driver chosen")
	}

	// The list offers the driver that plays, after the speakers.
	click(t, s, tt, "System default · Speakers")
	offered := "ASIO4ALL v2 · " + locales.AsioDriver()
	if !tt.HasText(offered) || tt.HasText("Old interface · "+locales.AsioDriver()) || tt.HasText("Gone driver · "+locales.AsioDriver()) {
		t.Fatalf("the list doesn't offer the driver that plays alone: %q", tt.Texts())
	}
	click(t, s, tt, offered)
	driver := settings.OutputDevice{ID: testDrivers[0].ID, Name: "ASIO4ALL v2"}
	if got := s.svc.Preferences.Get().OutputDevice; got != driver {
		t.Fatalf("the settings keep %+v, want %+v", got, driver)
	}
	show(s, tt, "/settings/playback")
	if slices.Contains(tt.Texts(), locales.ExclusiveTitle()) || !tt.HasText(locales.AsioAside()) {
		t.Errorf("on the driver, Exclusive mode's switch shows, or the effects aren't set aside: %q", tt.Texts())
	}
	if tt.HasText(locales.AsioOutputs()) {
		t.Error("a choice of outputs before the driver told it has two pairs")
	}

	// A driver of three outputs has one pair: nothing to choose.
	var mu sync.Mutex
	x := app.Exclusive{On: true, Device: driver, Outputs: 3}
	playingASIO(t, func(*shell) app.Exclusive {
		mu.Lock()
		defer mu.Unlock()
		return x
	})
	show(s, tt, "/settings/playback")
	if tt.HasText(locales.AsioOutputs()) {
		t.Error("a choice of outputs of a driver of one pair")
	}

	// A driver of six outputs offers three pairs; the settings keep the
	// one chosen.
	mu.Lock()
	x = app.Exclusive{On: true, Device: driver, Outputs: 6}
	mu.Unlock()
	s.touch()
	show(s, tt, "/settings/playback")
	if !tt.HasText(locales.AsioOutputs()) || !tt.HasText(locales.AsioOutputsDescription("ASIO4ALL v2")) {
		t.Fatalf("no choice of the driver's outputs: %q", tt.Texts())
	}
	click(t, s, tt, locales.AsioPair(1, 2))
	for _, pair := range []string{locales.AsioPair(3, 4), locales.AsioPair(5, 6)} {
		if !tt.HasText(pair) {
			t.Errorf("no %q among the pairs: %q", pair, tt.Texts())
		}
	}
	if tt.HasText(locales.AsioPair(7, 8)) {
		t.Error("a pair the driver hasn't")
	}
	click(t, s, tt, locales.AsioPair(3, 4))
	headphones := driver
	headphones.FirstOutput = 2
	if got := s.svc.Preferences.Get().OutputDevice; got != headphones {
		t.Fatalf("the settings keep %+v, want outputs 3 and 4", got)
	}

	// The driver can't play: Output device says why, and that the
	// system's default plays.
	mu.Lock()
	x = app.Exclusive{On: true, Device: headphones, Told: true, Outputs: 2,
		Mode: output.Mode{Rate: 48000, Channels: 2, Outputs: 2, Shared: &output.ASIOOutputs{First: 2, Outputs: 2}}}
	mu.Unlock()
	s.touch()
	show(s, tt, "/settings/playback")
	why := locales.AsioNoOutputs("ASIO4ALL v2", 3, 4) + " " + locales.AsioFallback()
	if !tt.HasText(why) {
		t.Errorf("no %q: %q", why, tt.Texts())
	}
	// Its outputs stay to choose from, the pair chosen among them.
	if !tt.HasText(locales.AsioOutputs()) {
		t.Error("no choice of outputs, though the pair chosen is past the driver's")
	}

	// A search that finds the device's row shows the logo with it.
	for _, q := range []string{"asio", "output device"} {
		show(s, tt, settingsPath("playback", q))
		if _, ok := tt.Find(locales.AsioLogo()); !ok || !tt.HasText(locales.OutputDevice()) {
			t.Errorf("searching %q: the row without the logo: %q", q, tt.Texts())
		}
	}
}

// TestASIOMenuNamesTheDriver names the ASIO driver chosen in the speaker
// button's menu, which can't show the logo, by its name alone, and offers
// no other driver there, though another plays (#928).
func TestASIOMenuNamesTheDriver(t *testing.T) {
	drivers := append(slices.Clone(testDrivers),
		output.ASIODriver{Device: output.Device{ID: "asio:{00000000-0000-0000-0000-0000000000CD}", Name: "Interface"}})
	s := newTestShellOf(t, func(o *app.Options) {
		o.OutputDevices = func() ([]app.OutputDevice, error) {
			return []app.OutputDevice{{ID: "hp", Name: "Headphones"}, {ID: "sp", Name: "Speakers", Default: true}}, nil
		}
		o.ASIODrivers = func() ([]output.ASIODriver, error) { return drivers, nil }
	})
	st := s.svc.Preferences.Get()
	st.SpotifyPlayback = settings.SpotifyPlaybackMatch
	st.OutputDevice = settings.OutputDevice{ID: testDrivers[0].ID, Name: "ASIO4ALL v2"}
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	tt := tester(t, s)
	settleOutput(t, s, tt)
	// The menu lists the drivers as it first opens.
	if err := tt.Click("Output device: ASIO4ALL v2"); err != nil {
		t.Fatalf("no device button naming the driver: %q", tt.Texts())
	}
	tt.CloseMenu()
	settleASIO(t, s, tt)
	if err := tt.Click("Output device: ASIO4ALL v2"); err != nil {
		t.Fatal(err)
	}
	want := []string{"System default", "Headphones", "Speakers", "ASIO4ALL v2", locales.AsioPanelMenu("ASIO4ALL v2")}
	if got := tt.Menu(); !slices.Equal(got, want) {
		t.Errorf("menu %q, want %q", got, want)
	}
}

// panelShell is a test shell of a computer whose speakers are its only
// device, whose registry lists testDrivers, and whose ASIO driver chosen
// is chosen, with the IDs of the drivers whose own settings it asked to
// show, which tell why they can't as err does, once gate, unless nil,
// closes, as a driver that loads slowly does.
func panelShell(t *testing.T, chosen settings.OutputDevice, err error, gate chan struct{}) (*shell, func() []string) {
	t.Helper()
	var (
		mu    sync.Mutex
		asked []string
	)
	s := newTestShellOf(t, func(o *app.Options) {
		o.OutputDevices = func() ([]app.OutputDevice, error) {
			return []app.OutputDevice{{ID: "sp", Name: "Speakers", Default: true}}, nil
		}
		o.ASIODrivers = func() ([]output.ASIODriver, error) { return testDrivers, nil }
		o.ASIOPanel = func(id string) (<-chan struct{}, error) {
			mu.Lock()
			asked = append(asked, id)
			mu.Unlock()
			if gate != nil {
				<-gate
			}
			return make(chan struct{}), err
		}
	})
	st := s.svc.Preferences.Get()
	st.SpotifyPlayback = settings.SpotifyPlaybackMatch
	st.OutputDevice = chosen
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	return s, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(asked)
	}
}

// TestASIOPanelFromMenu opens the own settings of the ASIO driver chosen
// from the speaker button's menu, after its name, and tells why they
// can't show in a toast; a driver that can't play, or a device, has no
// such item (#928).
func TestASIOPanelFromMenu(t *testing.T) {
	driver := settings.OutputDevice{ID: testDrivers[0].ID, Name: "ASIO4ALL v2"}
	s, asked := panelShell(t, driver, output.ErrASIONoPanel, nil)
	tt := tester(t, s)
	settleOutput(t, s, tt)
	if err := tt.Click("Output device: ASIO4ALL v2"); err != nil {
		t.Fatalf("no device button naming the driver: %q", tt.Texts())
	}
	tt.CloseMenu()
	settleASIO(t, s, tt)
	if err := tt.Click("Output device: ASIO4ALL v2"); err != nil {
		t.Fatal(err)
	}
	item := locales.AsioPanelMenu("ASIO4ALL v2")
	if err := tt.ChooseMenuItem(item); err != nil {
		t.Fatalf("%v: menu %q", err, tt.Menu())
	}
	until(t, s, tt, "why the settings don't show", func() bool { return tt.HasText(locales.AsioPanelNone("ASIO4ALL v2")) })
	if got := asked(); !slices.Equal(got, []string{driver.ID}) {
		t.Errorf("asked %q for their settings, want the driver", got)
	}
	for _, d := range []settings.OutputDevice{{ID: testDrivers[1].ID, Name: "Old interface"}, {ID: "sp", Name: "Speakers"}} {
		if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.OutputDevice = d }); err != nil {
			t.Fatal(err)
		}
		s.refresh()
		settleASIO(t, s, tt)
		if err := tt.Click("Output device: " + d.Name); err != nil {
			t.Fatal(err)
		}
		menu := tt.Menu()
		if slices.Contains(menu, locales.AsioPanelMenu(d.Name)) || slices.Contains(menu, item) {
			t.Errorf("%s chosen, the menu offers a driver's settings: %q", d.Name, menu)
		}
		tt.CloseMenu()
	}
}

// TestASIOPanelInSettings opens the own settings of the ASIO driver chosen
// from Settings › Playback › Sound, beside the logo, in a row of its own,
// which a search for the driver's settings finds with the logo, and the
// window doesn't wait for the driver; a driver that can't play, or a
// device, has no such row (#928).
func TestASIOPanelInSettings(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = false
	driver := settings.OutputDevice{ID: testDrivers[0].ID, Name: "ASIO4ALL v2"}
	gate := make(chan struct{})
	defer close(gate)
	s, asked := panelShell(t, driver, nil, gate)
	tt := testerOf(t, s, 1280, 6000)
	show(s, tt, "/settings/playback")
	settleASIO(t, s, tt)
	if !tt.HasText(locales.AsioPanel()) || !tt.HasText(locales.AsioPanelDescription("ASIO4ALL v2")) {
		t.Fatalf("no row of the driver's settings: %q", tt.Texts())
	}
	if _, ok := tt.Find(locales.AsioLogo()); !ok {
		t.Errorf("the driver's settings without the logo: %q", tt.Texts())
	}
	click(t, s, tt, locales.AsioPanelOpen())
	// The window draws on while the driver hasn't shown them.
	until(t, s, tt, "the driver's settings asked for", func() bool { return len(asked()) == 1 })
	show(s, tt, "/settings/about")
	if tt.HasText(locales.AsioPanel()) {
		t.Errorf("the window stays on the driver's settings: %q", tt.Texts())
	}
	if got := asked(); got[0] != driver.ID {
		t.Errorf("asked %q for their settings, want the driver", got)
	}
	show(s, tt, settingsPath("playback", "control panel"))
	if _, ok := tt.Find(locales.AsioLogo()); !ok || !tt.HasText(locales.AsioPanel()) {
		t.Errorf("searching the control panel: %q", tt.Texts())
	}
	for _, d := range []settings.OutputDevice{{ID: testDrivers[1].ID, Name: "Old interface"}, {ID: "sp", Name: "Speakers"}} {
		if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.OutputDevice = d }); err != nil {
			t.Fatal(err)
		}
		s.refresh()
		show(s, tt, "/settings/playback")
		settleASIO(t, s, tt)
		if tt.HasText(locales.AsioPanel()) {
			t.Errorf("%s chosen, Settings offers the driver's settings", d.Name)
		}
	}
}

// TestASIOTrackInfo names ASIO and the driver in Track info of the track
// that plays through it, beside Steinberg's logo, which a track of
// Exclusive mode's device shows none of (#928).
func TestASIOTrackInfo(t *testing.T) {
	driver := settings.OutputDevice{ID: testDrivers[0].ID, Name: "ASIO4ALL v2"}
	opened := app.TrackInfo{Plays: app.PlaysEngine,
		Engine: &audio.Loaded{URL: "url:" + testTracks[0].ID, Ready: true, Gain: 1,
			Format: audio.Format{Container: "FLAC", Codec: "FLAC", SampleRate: 96000, BitDepth: 24, Channels: 2}},
		Exclusive: &app.Exclusive{On: true, Device: driver, Told: true,
			Mode: output.Mode{Exclusive: true, Bits: 24, Rate: 96000, Channels: 2, Outputs: 2}}}
	for _, asio := range []bool{true, false} {
		info := opened
		if !asio {
			x := *opened.Exclusive
			x.Device = settings.OutputDevice{ID: "dac", Name: "USB DAC"}
			info.Exclusive = &x
		}
		withTrackInfo(t, info)
		s := newTestShell(t)
		s.p.PlayTracks(testTracks, 0)
		s.settle(t, func(st player.State) bool { return st.Playing && st.Source != nil })
		tt := testerOf(t, s, 1280, 1400)
		s.showTrackInfo(testTracks[0])
		format := locales.TrackInfoListAnd("96 kHz", locales.TrackInfoBitDepth(24))
		want := locales.AsioTrackInfo("ASIO4ALL v2", format, locales.TrackInfoBitPerfect())
		if !asio {
			want = locales.TrackInfoOutputAlone("USB DAC", format, locales.TrackInfoBitPerfect())
		}
		until(t, s, tt, "the output's row", func() bool { return tt.HasText(want) })
		if _, logo := tt.Find(locales.AsioLogo()); logo != asio {
			t.Errorf("through ASIO %v: the logo shows %v: %q", asio, logo, tt.Texts())
		}
	}
}

// TestASIOLogoOnlyWithDrivers shows nothing of ASIO in Settings ›
// Playback on a computer whose registry lists no ASIO driver, and none is
// chosen: the logo shows where ASIO is set up, and nowhere else (#928).
func TestASIOLogoOnlyWithDrivers(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = false
	s := asioShell(t, func() []output.ASIODriver { return nil })
	tt := testerOf(t, s, 1280, 6000)
	show(s, tt, "/settings/playback")
	settleASIO(t, s, tt)
	for _, hidden := range []string{locales.AsioLogo(), locales.AsioNote(), locales.AsioTrademark(), locales.AsioOutputs()} {
		if slices.Contains(tt.Texts(), hidden) {
			t.Errorf("no ASIO driver, yet Settings shows %q", hidden)
		}
	}
	if !slices.Contains(tt.Texts(), locales.ExclusiveTitle()) {
		t.Errorf("no Exclusive mode: %q", tt.Texts())
	}
}

// TestASIOSettingsX64Only lists drivers built for x64 apps only, as
// MixMusic for Arm finds them: Settings shows the logo, the note and why
// each can't play, and Output device offers none (#928).
func TestASIOSettingsX64Only(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = false
	drivers := []output.ASIODriver{
		{Device: output.Device{ID: "asio:{00000000-0000-0000-0000-000000008664}", Name: "FlexASIO"}, Unavailable: output.ErrASIOX64},
		{Device: output.Device{ID: "asio:{00000000-0000-0000-0000-000000000864}", Name: "Old card"}, Unavailable: output.ErrASIOX64},
	}
	s := asioShell(t, func() []output.ASIODriver { return drivers })
	tt := testerOf(t, s, 1280, 6000)
	show(s, tt, "/settings/playback")
	settleASIO(t, s, tt)
	if _, ok := tt.Find(locales.AsioLogo()); !ok {
		t.Fatalf("no ASIO Compatible logo beside the drivers: %q", tt.Texts())
	}
	for _, want := range []string{locales.AsioNote(), locales.AsioTrademark(), locales.AsioX64("FlexASIO"), locales.AsioX64("Old card")} {
		if !slices.Contains(tt.Texts(), want) {
			t.Errorf("no %q: %q", want, tt.Texts())
		}
	}
	click(t, s, tt, "System default · Speakers")
	for _, d := range drivers {
		if tt.HasText(d.Name + " · " + locales.AsioDriver()) {
			t.Errorf("the list offers %s, which can't play: %q", d.Name, tt.Texts())
		}
	}
}

// TestASIOAsideInSearch searches the settings for a part an ASIO driver
// chosen sets aside: it shows faded with why, in words that don't name
// ASIO, which shows only beside Steinberg's logo (#928).
func TestASIOAsideInSearch(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = false
	s := asioShell(t, func() []output.ASIODriver { return testDrivers })
	st := s.svc.Preferences.Get()
	st.OutputDevice = settings.OutputDevice{ID: testDrivers[0].ID, Name: "ASIO4ALL v2"}
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	tt := testerOf(t, s, 1280, 6000)
	show(s, tt, settingsPath("playback", "crossfade"))
	settleASIO(t, s, tt)
	if !slices.Contains(tt.Texts(), locales.AsioAside()) {
		t.Fatalf("the crossfade isn't set aside with why: %q", tt.Texts())
	}
	if _, logo := tt.Find(locales.AsioLogo()); !logo {
		for _, text := range tt.Texts() {
			// The driver's own name, as the player bar's button tells it,
			// is the driver's.
			if strings.Contains(strings.ReplaceAll(text, "ASIO4ALL", ""), "ASIO") {
				t.Errorf("%q names ASIO without the logo", text)
			}
		}
	}
}
