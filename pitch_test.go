package main

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestPitchWords writes pitches in semitones, with their sign, and as
// ratios.
func TestPitchWords(t *testing.T) {
	for v, want := range map[float64]string{
		2: "+2 semitones", 1: "+1 semitone", -1: "-1 semitone", -7: "-7 semitones", 2.35: "+2.35 semitones", -0.05: "-0.05 semitones", 0: "0 semitones",
	} {
		if got := pitchWords(v); got != want {
			t.Errorf("%v reads %q, want %q", v, got, want)
		}
	}
	if got := pitchDescription(2); got != "+2 semitones, 1.122×." {
		t.Errorf("+2 reads %q", got)
	}
	if got := pitchDescription(-12); got != "-12 semitones, 0.500×." {
		t.Errorf("-12 reads %q", got)
	}
	if got := pitchDescription(0); got != "Their own pitch." {
		t.Errorf("0 reads %q", got)
	}
}

// TestPitchSliderSteps drags the pitch slider to places between its steps,
// in the settings and in the speed button's menu: the pitch kept and the
// number said are on a step of half a semitone, whatever the place, and
// a pitch off the steps stays as it is until the slider moves it.
func TestPitchSliderSteps(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1000)
	show(s, tt, "/settings/playback")
	if !reveal(tt, "Pitch of songs") {
		t.Fatalf("the pitch's slider isn't in view: %q", tt.Texts())
	}
	pitch := func() float64 { return s.svc.Preferences.Get().Pitch }
	slider := func() ui.AccessInfo {
		a, ok := tt.AccessByRole(ui.RoleSlider, "Pitch of songs")
		if !ok {
			t.Fatalf("no slider of the pitch: %q", tt.Texts())
		}
		return a
	}
	r := slider().Bounds
	for _, f := range []float32{0.1, 0.237, 0.4, 0.61, 0.83, 0.97} {
		tt.ClickAt(pt(r.X+f*r.W, r.Y+r.H/2))
		tt.Advance(slideSaveAfter)
		drain(s)
		tt.Frame()
		got := pitch()
		if n := got / pitchSliderStep; n != math.Round(n) || got < pitchSliderMin || got > pitchSliderMax {
			t.Errorf("at %v of the slider, the pitch kept is %v", f, got)
		}
		if a := slider(); a.Value != pitchWords(got) {
			t.Errorf("the pitch kept is %v, and the slider reads %q, not %q", got, a.Value, pitchWords(got))
		}
	}
	// One kept before the slider's steps, and past its ends, stays.
	for _, v := range []float64{2.35, -24} {
		s.setPref(func(st *settings.Settings) { st.Pitch = v })
		s.save()
		tt.Frame()
		tt.Frame()
		if got := pitch(); got != v {
			t.Errorf("a pitch of %v became %v on its own", v, got)
		}
	}
}

// TestMenuPitches offers the presets, and the pitch set among them, in
// order.
func TestMenuPitches(t *testing.T) {
	for v, want := range map[float64][]float64{
		0:    {-12, -7, -5, 0, 5, 7, 12},
		2:    {-12, -7, -5, 0, 2, 5, 7, 12},
		-24:  {-24, -12, -7, -5, 0, 5, 7, 12},
		11.5: {-12, -7, -5, 0, 5, 7, 11.5, 12},
	} {
		if got := menuPitches(v); !slices.Equal(got, want) {
			t.Errorf("at %v, the menu offers %v", v, got)
		}
	}
	if !slices.Equal(pitchPresets, []float64{-12, -7, -5, 0, 5, 7, 12}) {
		t.Errorf("the presets changed: %v", pitchPresets)
	}
}

// TestPitchSettings sets the pitch of songs a semitone up and down, with
// the slider and its arrows, and puts back their own with normal; Keep
// the pitch turns off, and the speed of songs says their pitch moves with
// it; a sound mood dims both.
func TestPitchSettings(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3200)
	show(s, tt, "/settings/playback")
	for _, want := range []string{"Pitch", "Their own pitch.", "Keep the pitch", "Pitch changes songs alone: podcasts keep their own pitch, as do the tracks Spotify's players and cast devices play."} {
		if !tt.HasText(want) {
			t.Errorf("the settings don't say %q", want)
		}
	}
	pitch := func() float64 { return s.svc.Preferences.Get().Pitch }
	click(t, s, tt, "Pitch up")
	if got := pitch(); got != 1 || !tt.HasText("+1 semitone, 1.059×.") {
		t.Errorf("a semitone up keeps %v, and says %q", got, tt.Texts())
	}
	click(t, s, tt, "Pitch down")
	click(t, s, tt, "Pitch down")
	if got := pitch(); got != -1 {
		t.Errorf("a semitone down twice keeps %v", got)
	}
	click(t, s, tt, "normal")
	if got := pitch(); got != 0 || !tt.HasText("Their own pitch.") {
		t.Errorf("normal keeps %v", got)
	}
	// The middle of the slider is 0; its arrows move it half a semitone.
	r, ok := tt.Find("Pitch of songs")
	if !ok {
		t.Fatalf("no slider of the pitch: %q", tt.Texts())
	}
	tt.ClickAt(pt(r.X+r.W*3/4, r.Y+r.H/2))
	tt.Advance(slideSaveAfter)
	drain(s)
	tt.Frame()
	if got := pitch(); math.Abs(got-6) > 0.6 {
		t.Errorf("three quarters along the slider keeps %v", got)
	}
	was := pitch()
	tt.Key(0, ui.KeyRight)
	tt.Advance(slideSaveAfter)
	drain(s)
	tt.Frame()
	if got := pitch(); got != was+pitchSliderStep {
		t.Errorf("→ moves %v to %v", was, got)
	}
	tt.Key(0, ui.KeyLeft)
	tt.Key(0, ui.KeyLeft)
	tt.Advance(slideSaveAfter)
	drain(s)
	tt.Frame()
	if got := pitch(); got != was-pitchSliderStep {
		t.Errorf("← twice moves %v to %v", was, got)
	}

	s.setPref(func(st *settings.Settings) { st.SongSpeed = 1.5 })
	s.save()
	tt.Frame()
	// Keep the pitch is far down the page, under what each setting added
	// above it.
	if !reveal(tt, "Keep the pitch") {
		t.Fatalf("Keep the pitch isn't in view: %q", tt.Texts())
	}
	clickSwitch(t, s, tt, "Keep the pitch")
	if s.svc.Preferences.Get().KeepPitch || !tt.HasText("1.5×, their pitch moving with it.") {
		t.Errorf("off, Keep the pitch keeps %v, and the speed says %q", s.svc.Preferences.Get().KeepPitch, tt.Texts())
	}
	s.setMood(settings.MoodSlowed)
	tt.Frame()
	if n := textCount(tt, "While Slowed + reverb plays, it sets the pitch."); n != 2 {
		t.Errorf("in Slowed, %d rows say the mood sets the pitch: %q", n, tt.Texts())
	}
	if a, ok := tt.AccessByRole(ui.RoleSwitch, "Keep the pitch"); !ok || !a.Disabled {
		t.Errorf("in Slowed, Keep the pitch is %+v", a)
	}
	if a, ok := tt.AccessByRole(ui.RoleSlider, "Pitch of songs"); !ok || !a.Disabled {
		t.Errorf("in Slowed, the pitch's slider is %+v", a)
	}
}

// TestPitchFound finds the pitch of songs by the words of a pitch.
func TestPitchFound(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3200)
	for _, q := range []string{"pitch", "key", "transpose", "semitone"} {
		show(s, tt, settingsPath("playback", q))
		if _, ok := tt.Find("Pitch of songs"); !ok {
			t.Errorf("searching %q doesn't find the pitch of songs: %q", q, tt.Texts())
		}
	}
}

// TestPitchCommands moves the pitch of songs a semitone from the command
// palette, puts their own back, and tells it; none has keys of its own.
func TestPitchCommands(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	run := func(title string, want float64, says string) {
		t.Helper()
		tt.Key(ui.Cmd, ui.KeyK)
		tt.Frame()
		tt.Type(title)
		tt.Frame()
		click(t, s, tt, title)
		if got := s.svc.Preferences.Get().Pitch; got != want {
			t.Errorf("%s keeps the pitch %v, want %v", title, got, want)
		}
		if !tt.HasText(says) {
			t.Errorf("%s doesn't tell %q: %q", title, says, tt.Texts())
		}
		tt.Advance(time.Minute)
		tt.Frame()
	}
	run("Pitch up", 1, "Songs play at +1 semitone")
	run("Pitch up", 2, "Songs play at +2 semitones")
	run("Normal pitch", 0, "Songs play at their own pitch")
	run("Pitch down", -1, "Songs play at -1 semitone")
	// Not past the ends.
	s.setPref(func(st *settings.Settings) { st.Pitch = settings.MinPitch })
	run("Pitch down", -24, "Songs play at -24 semitones")
	for _, cmd := range s.commands() {
		if (cmd.id == "player.pitchUp" || cmd.id == "player.pitchDown" || cmd.id == "player.normalPitch") && cmd.shortcut != "" {
			t.Errorf("%s has the keys %s", cmd.id, cmd.shortcut)
		}
	}
	// A sound mood tells it sets the pitch.
	s.setPref(func(st *settings.Settings) { st.Pitch = 0 })
	s.setMood(settings.MoodNightcore)
	s.changePitch(3)
	if n := s.notes[len(s.notes)-1]; n.Message != "Songs play at +3 semitones - Nightcore sets the pitch" {
		t.Errorf("told %q", n.Message)
	}
}

// TestPitchMenu sets the pitch of the song that plays from the presets of
// the speed button's menu, which the player bar tells after the artists.
func TestPitchMenu(t *testing.T) {
	s := playing(t)
	tt := tester(t, s)
	openSpeedMenu(t, s, tt, 1, "speed of songs")
	if !showsExactly(tt, "pitch of songs") {
		t.Fatalf("the speed's menu doesn't show the pitch: %q", tt.Texts())
	}
	click(t, s, tt, "+7 semitones")
	if got := s.svc.Preferences.Get().Pitch; got != 7 {
		t.Errorf("+7 keeps %v", got)
	}
	click(t, s, tt, "Pitch down")
	if got := s.svc.Preferences.Get().Pitch; got != 6 {
		t.Errorf("a semitone down keeps %v", got)
	}
	s.p.SettingsChanged(s.svc.Preferences.Get())
	s.settle(t, func(st player.State) bool { return st.Pitch == 6 })
	tt.Frame()
	if !tt.HasText("M83 · +6 semitones") {
		t.Errorf("at +6, the player bar shows %q", tt.Texts())
	}
}

// TestPitchMenuDrag drags the pitch's slider of the speed button's menu with
// a finger on a phone: the number beside it follows the finger, where it
// changed once the finger lifted (#1750).
func TestPitchMenuDrag(t *testing.T) {
	asDevice(t, "android", 393, 873)
	s := playing(t)
	tt := testerOf(t, s, 393, 873)
	s.openNowSheet()
	tt.Frame()
	tt.Advance(time.Second)
	openSpeedMenu(t, s, tt, 1, "speed of songs")
	slider := func() ui.AccessInfo {
		a, ok := tt.AccessByRole(ui.RoleSlider, "Pitch of songs")
		if !ok {
			t.Fatalf("no slider of the pitch: %q", tt.Texts())
		}
		return a
	}
	r := slider().Bounds
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.FingerDown(pt(x, y))
	for i := range 5 {
		tt.FingerMove(pt(x+float32(i+1)*7, y+float32(i)*3))
		tt.Advance(50 * time.Millisecond)
		now := s.set.Pitch
		if now <= 0 {
			t.Fatalf("move %d of the finger leaves the pitch at %v", i, now)
		}
		// The presets show whole numbers of their own.
		want := 1
		if slices.Contains(pitchPresets, now) {
			want = 2
		}
		if got := textCount(tt, pitchNumber(now)); got != want {
			t.Errorf("at %v, the menu shows %d of %q, want %d: %q", now, got, pitchNumber(now), want, tt.Texts())
		}
		if got := slider().Value; got != pitchWords(now) {
			t.Errorf("at %v, the slider reads %q", now, got)
		}
	}
	// The settings read again lose what isn't saved yet: so does the number.
	s.refresh()
	tt.Frame()
	if got := slider().Value; got != pitchWords(s.set.Pitch) {
		t.Errorf("at %v again, the slider reads %q", s.set.Pitch, got)
	}
	tt.FingerMove(pt(x+30, y+12))
	tt.Advance(50 * time.Millisecond)
	held := s.set.Pitch
	tt.FingerUp(pt(x+30, y+12))
	settle(tt)
	drain(s)
	if got := s.svc.Preferences.Get().Pitch; got != held {
		t.Errorf("let go at %v, %v is saved", held, got)
	}
}

// TestPitchMenuLive opens the speed button's menu of a live stream, which
// takes a pitch: its speed is dimmed, its pitch not.
func TestPitchMenuLive(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks([]media.Track{liveRadio}, 0)
	s.settle(t, func(st player.State) bool { return st.Live && st.Playing })
	tt := tester(t, s)
	click(t, s, tt, "Speed: this live stream plays at its own speed")
	if a, ok := tt.AccessByRole(ui.RoleSlider, "Speed of songs"); !ok || !a.Disabled {
		t.Errorf("a live stream's speed slider is %+v", a)
	}
	if a, ok := tt.AccessByRole(ui.RoleSlider, "Pitch of songs"); !ok || a.Disabled {
		t.Errorf("a live stream's pitch slider is %+v", a)
	}
	click(t, s, tt, "-5 semitones")
	if got := s.svc.Preferences.Get().Pitch; got != -5 {
		t.Errorf("-5 keeps %v", got)
	}
}

// TestPitchMenuOfEpisode dims the pitch in the speed button's menu while
// an episode plays, which keeps its own, and in the mini player's menu.
func TestPitchMenuOfEpisode(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks([]media.Track{testShow.Episodes[0], testTracks[0]}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	openSpeedMenu(t, s, tt, 1, "speed of podcasts")
	if a, ok := tt.AccessByRole(ui.RoleSlider, "Pitch of songs"); !ok || !a.Disabled {
		t.Errorf("an episode's pitch slider is %+v", a)
	}
	mini := newTester(t, s, s.miniView, 420, 132)
	mini.Frame()
	if err := mini.RightClick(s.st.Queue[s.st.Index].Track.Title); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(mini.Menu(), "Pitch: podcasts play as they are") {
		t.Errorf("an episode's mini menu holds %q", mini.Menu())
	}
}

// TestMiniPitchMenu sets the pitch of songs from the mini player's menu:
// of the presets, and of the pitch set when it's none of them.
func TestMiniPitchMenu(t *testing.T) {
	s := playing(t)
	tt := newTester(t, s, s.miniView, 420, 132)
	tt.Frame()
	choose := func(path ...string) {
		t.Helper()
		if err := tt.RightClick(s.st.Queue[s.st.Index].Track.Title); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(path...); err != nil {
			t.Fatalf("%v: the menu holds %q", err, tt.Menu())
		}
		drain(s)
		tt.Frame()
	}
	choose("Pitch of songs", "+5 semitones")
	if got := s.svc.Preferences.Get().Pitch; got != 5 {
		t.Errorf("+5 keeps %v", got)
	}
	s.setPitch(2.5)
	drain(s)
	tt.Frame()
	choose("Pitch of songs", "+2.5 semitones")
	choose("Pitch of songs", "-12 semitones")
	if got := s.svc.Preferences.Get().Pitch; got != -12 {
		t.Errorf("-12 keeps %v", got)
	}
}

// TestPlayerBarPitchFollows tells in the player bar that a song's pitch
// moves with its speed, with Keep the pitch off.
func TestPlayerBarPitchFollows(t *testing.T) {
	s := playing(t)
	tt := tester(t, s)
	st := settings.Default()
	st.SongSpeed, st.KeepPitch = 1.5, false
	s.p.SettingsChanged(st)
	s.settle(t, func(st player.State) bool { return st.Speed == 1.5 && st.PitchFollows })
	tt.Frame()
	if !tt.HasText("M83 · 1.5× with its pitch") {
		t.Errorf("at 1.5× with its pitch, the player bar shows %q", tt.Texts())
	}
}
