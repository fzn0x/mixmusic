package main

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestAudioAsAccountRow chooses when to play audio as your account from
// Settings › Playback › Audio quality, under Streaming: Off at first, Only when
// YouTube asks to sign in, saved as audioAsAccountWhenAsked, and Every
// track, saved as audioAsAccount, as before (#644). Its words tell what
// the choices risk, and ask to sign in to YouTube Music first while
// signed out. A search for "premium" or "sign in" finds it.
func TestAudioAsAccountRow(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3200)
	show(s, tt, "/settings/playback")
	signedOut := audioAsAccountDescription() + " Sign in to YouTube Music in accounts first."
	if !tt.HasText(signedOut) {
		t.Errorf("signed out, the row doesn't say what it risks and asks to sign in: %q", tt.Texts())
	}
	var above float32
	for _, text := range []string{locales.AudioQualityStreaming(), audioAsAccountTitle(), "Crossfade"} {
		r, ok := tt.Find(text)
		if !ok || r.Y <= above {
			t.Fatalf("Settings › Playback shows %q out of place, at %v: %q", text, r, tt.Texts())
		}
		above = r.Y
	}
	if set := s.svc.Preferences.Get(); set.AudioAsAccount || set.AudioAsAccountWhenAsked || chosenAudioAsAccount(tt) != locales.AudioAsAccountOff() {
		t.Fatalf("not off at first: %q, every track %v, when asked %v", chosenAudioAsAccount(tt), set.AudioAsAccount, set.AudioAsAccountWhenAsked)
	}
	for i := 0; i < 200 && !tt.Focused(audioAsAccountTitle()); i++ {
		tt.Key(0, ui.KeyTab)
	}
	if !tt.Focused(audioAsAccountTitle()) {
		t.Fatalf("Tab doesn't reach the choice: %q", tt.Texts())
	}
	for _, c := range []struct {
		choice           string
		every, whenAsked bool
	}{
		{locales.AudioAsAccountWhenAsked(), false, true},
		{locales.AudioAsAccountEvery(), true, false},
		{locales.AudioAsAccountOff(), false, false},
	} {
		clickRole(t, s, tt, ui.RolePopUpButton, audioAsAccountTitle())
		click(t, s, tt, c.choice)
		drain(s)
		tt.Frame()
		if set := s.svc.Preferences.Get(); set.AudioAsAccount != c.every || set.AudioAsAccountWhenAsked != c.whenAsked {
			t.Errorf("%s saved audioAsAccount %v, audioAsAccountWhenAsked %v", c.choice, set.AudioAsAccount, set.AudioAsAccountWhenAsked)
		}
		if got := chosenAudioAsAccount(tt); got != c.choice {
			t.Errorf("%s shows %q as chosen", c.choice, got)
		}
	}
	// The settings of before, whose switch was on, choose Every track.
	s.setPref(func(st *settings.Settings) { st.AudioAsAccount = true })
	s.save()
	redraw(s)
	if got := chosenAudioAsAccount(tt); got != locales.AudioAsAccountEvery() {
		t.Errorf("audioAsAccount on shows %q as chosen", got)
	}

	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{YouTube: app.YouTubeAccount{SignedIn: true}}}
	redraw(s)
	if !tt.HasText(audioAsAccountDescription()) || tt.HasText(signedOut) {
		t.Errorf("signed in, the row asks to sign in: %q", tt.Texts())
	}
	for _, q := range []string{"premium", "bitrate", "as your account", "sign in"} {
		show(s, tt, settingsPath("", q))
		if !tt.HasText(audioAsAccountTitle()) {
			t.Errorf("searching %q doesn't find the row: %q", q, tt.Texts())
		}
	}
}

// chosenAudioAsAccount is the choice Play audio as your account shows.
func chosenAudioAsAccount(tt *ui.Tester) string {
	e, _ := tt.AccessByRole(ui.RolePopUpButton, audioAsAccountTitle())
	return e.Value
}

// premiumShell is a test shell whose accounts tell that the YouTube Music
// account has Premium, when premium is set.
func premiumShell(t *testing.T, premium bool) *shell {
	s := newTestShell(t)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{YouTube: app.YouTubeAccount{SignedIn: true, Premium: premium}}}
	return s
}

// TestAudioAsAccountOffer offers once, as the accounts tell the account has
// Premium, to play audio as the account: the offer says what it risks, and
// turns the switch on only when asked. Not now, Escape, or a Space pressed
// for the music answer it too, leaving the switch off; it never shows
// again.
func TestAudioAsAccountOffer(t *testing.T) {
	for _, answer := range []string{"turn on", "not now", "escape", "space"} {
		s := premiumShell(t, true)
		tt := tester(t, s)
		tt.Frame()
		if !tt.HasText(audioAsAccountOfferText()) || !tt.HasText("play audio as your account") {
			t.Fatalf("%s: no offer: %q", answer, tt.Texts())
		}
		if !strings.Contains(locales.AudioAccount2Change(), locales.AudioQualityTitle()) || !tt.HasText(locales.AudioAccount2Change()) {
			t.Errorf("%s: the offer doesn't tell the choice is in Audio quality: %q", answer, tt.Texts())
		}
		if !tt.Focused("not now") {
			t.Errorf("%s: not now hasn't the focus", answer)
		}
		switch answer {
		case "escape":
			tt.Key(0, ui.KeyEscape)
		case "space":
			tt.Key(0, ui.KeySpace)
		default:
			click(t, s, tt, answer)
		}
		drain(s)
		tt.Frame()
		set := s.svc.Preferences.Get()
		if set.AudioAsAccount != (answer == "turn on") || !set.AudioAsAccountOffered {
			t.Errorf("%s: audioAsAccount %v, offered %v", answer, set.AudioAsAccount, set.AudioAsAccountOffered)
		}
		tt.Frame()
		if tt.HasText(audioAsAccountOfferText()) {
			t.Errorf("%s: the offer shows again", answer)
		}
		// Turned off afterwards, it's not offered again.
		s.setPref(func(st *settings.Settings) { st.AudioAsAccount = false })
		s.save()
		tt.Frame()
		if tt.HasText(audioAsAccountOfferText()) {
			t.Errorf("%s: the offer shows again once the switch is off", answer)
		}
	}
}

// TestAudioAsAccountNotOffered offers nothing of an account without
// Premium, nor while the choice is Every track already, or Only when
// YouTube asks to sign in, nor while the user chose less than High, which
// gains nothing from it (#1604), and waits while another dialog asks
// something.
func TestAudioAsAccountNotOffered(t *testing.T) {
	s := premiumShell(t, false)
	tt := tester(t, s)
	tt.Frame()
	if tt.HasText(audioAsAccountOfferText()) {
		t.Error("offered without Premium")
	}

	s = premiumShell(t, true)
	s.setPref(func(st *settings.Settings) { st.AudioAsAccount = true })
	s.save()
	tt = tester(t, s)
	tt.Frame()
	if tt.HasText(audioAsAccountOfferText()) {
		t.Error("offered while on")
	}

	// The user chose to ask as the account when YouTube asks to sign in.
	s = premiumShell(t, true)
	s.setPref(func(st *settings.Settings) { st.AudioAsAccountWhenAsked = true })
	s.save()
	tt = tester(t, s)
	tt.Frame()
	if tt.HasText(audioAsAccountOfferText()) {
		t.Error("offered while asking only when YouTube asks to sign in")
	}

	// The user chose Normal; choosing High brings the offer.
	s = premiumShell(t, true)
	s.setPref(func(st *settings.Settings) { st.Quality = settings.QualityNormal })
	s.save()
	tt = tester(t, s)
	tt.Frame()
	if tt.HasText(audioAsAccountOfferText()) {
		t.Error("offered in Normal")
	}
	s.setPref(func(st *settings.Settings) { st.Quality = settings.QualityBest })
	s.save()
	redraw(s)
	if !tt.HasText(audioAsAccountOfferText()) {
		t.Error("not offered as High is chosen")
	}

	s = premiumShell(t, true)
	asked := false
	s.ask("another question", "Something else first.", "ok", func() { asked = true })
	tt = tester(t, s)
	tt.Frame()
	if tt.HasText(audioAsAccountOfferText()) || !tt.HasText("Something else first.") {
		t.Fatalf("the offer didn't wait for the other question: %q", tt.Texts())
	}
	click(t, s, tt, "ok")
	tt.Frame()
	if !asked || !tt.HasText(audioAsAccountOfferText()) {
		t.Errorf("the offer didn't come after the other question, answered %v: %q", asked, tt.Texts())
	}
}

// TestAudioAsAccountOfNotTheFirstAccount makes no offer while MixMusic uses
// another Google account of the session than its first, which yt-dlp can't
// be told to ask as, though it has Premium, and says so in the switch's
// row, which says nothing of it for the first account (#643).
func TestAudioAsAccountOfNotTheFirstAccount(t *testing.T) {
	s := premiumShell(t, true)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{
		YouTube: app.YouTubeAccount{SignedIn: true, Premium: true, AuthUser: 1}}}
	tt := tester(t, s)
	redraw(s)
	if tt.HasText(audioAsAccountOfferText()) {
		t.Error("offered for another Google account than the first")
	}
	show(s, tt, settingsPath("", "as your account"))
	if !tt.HasText(audioAsAccountDescription() + " " + locales.AudioAsAccountNotFirst()) {
		t.Errorf("the row doesn't say the first account is asked: %q", tt.Texts())
	}

	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{YouTube: app.YouTubeAccount{SignedIn: true}}}
	redraw(s)
	if !tt.HasText(audioAsAccountDescription()) || tt.HasText(locales.AudioAsAccountNotFirst()) {
		t.Errorf("the first account's row: %q", tt.Texts())
	}
}

// failingFirst is the test player, whose tracks' streams aren't found the
// first time they're asked for, for err, and are found after.
type failingFirst struct {
	testPlayer
	err   error
	tries *atomic.Int32
}

func (p failingFirst) Prepare(ctx context.Context, t media.Track) (player.Source, error) {
	if p.tries.Add(1) == 1 {
		return player.Source{}, p.err
	}
	return p.testPlayer.Prepare(ctx, t)
}

// TestFailureToastPlaysAsAccount offers Play as your account in the toast
// of a track the user's account may play once, as one YouTube asks to
// sign in to play while Play audio as your account is off (#644), in
// place of the settings, which its words still name: the action plays the
// track again, from its entry in the queue, after the player moved on.
func TestFailureToastPlaysAsAccount(t *testing.T) {
	var tries atomic.Int32
	signIn := errors.New("YouTube plays this track only to signed-in viewers")
	s := newTestShellWith(t, nil, func(a *app.App) player.Services {
		return failingFirst{testPlayer{a: a}, signIn, &tries}
	}, player.Saved{})
	tt := testerOf(t, s, 1280, 820)
	show(s, tt, "/")
	s.p.PlayTracks([]media.Track{brokenTrack, {ID: "yt:next", Source: media.SourceYouTube, Title: "Next Song", DurationMs: 200000}}, 0)
	s.settle(t, func(st player.State) bool { return len(s.p.Failures()) == 1 })
	f := s.p.Failures()[0]
	n := player.Notice{Message: "Couldn't play Broken Song: YouTube plays this track only to signed-in viewers",
		Error: true, Failure: f.ID, Settings: true, AsAccount: true}
	s.tell(n)
	tt.Frame()
	if !tt.HasText(n.Message) || !tt.HasText(locales.ShellToastAsAccount()) {
		t.Errorf("the toast shows %q", tt.Texts())
	}
	toast := s.failureToastOf(n)
	if toast.Action != locales.ShellToastAsAccount() || toast.Type != "error" {
		t.Fatalf("the toast %+v", toast)
	}
	s.settle(t, func(st player.State) bool { return st.Index == 1 })
	toast.OnAction()
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return ok && cur.Track.ID == brokenTrack.ID && st.Playing && st.Error == ""
	})
	if got := s.router.Path(); got != "/" {
		t.Errorf("the action opened %q", got)
	}
}

// TestAudioAsAccountChosenFirst doesn't offer what the user turns off in the
// settings, before any offer was answered.
func TestAudioAsAccountChosenFirst(t *testing.T) {
	for _, first := range []string{locales.AudioAsAccountEvery(), locales.AudioAsAccountWhenAsked()} {
		s := premiumShell(t, true)
		s.setPref(func(st *settings.Settings) {
			st.AudioAsAccount, st.AudioAsAccountWhenAsked = first == locales.AudioAsAccountEvery(), first != locales.AudioAsAccountEvery()
		})
		s.save()
		tt := testerOf(t, s, 1280, 6000)
		show(s, tt, settingsPath("playback", ""))
		click(t, s, tt, first)
		click(t, s, tt, locales.AudioAsAccountOff())
		drain(s)
		tt.Frame()
		if set := s.svc.Preferences.Get(); set.AudioAsAccount || set.AudioAsAccountWhenAsked {
			t.Fatalf("%s: Off isn't chosen", first)
		}
		if tt.HasText(audioAsAccountOfferText()) {
			t.Errorf("%s: turned off, it's offered", first)
		}
	}
}

// TestAudioAsAccountOfferWaits has the offer wait while the user types in a
// prompt or the palette, whose next Space would answer it, and until the
// last question that waits its turn is answered.
func TestAudioAsAccountOfferWaits(t *testing.T) {
	for _, c := range []struct {
		what       string
		open, done func(s *shell)
	}{
		{"a prompt", func(s *shell) { s.promptName("a name", "Name", "", "ok", func(string) {}) }, func(s *shell) { s.naming.Set(nil) }},
		{"the palette", func(s *shell) { s.paletteOpen.Set(true) }, func(s *shell) { s.paletteOpen.Set(false) }},
	} {
		s := premiumShell(t, false)
		tt := tester(t, s)
		c.open(s)
		tt.Frame()
		s.loads["accounts"].(*loaded[app.AccountsStatus]).value.YouTube.Premium = true
		s.touch()
		drain(s)
		tt.Frame()
		if tt.HasText(audioAsAccountOfferText()) {
			t.Errorf("%s: the offer comes over it", c.what)
		}
		c.done(s)
		drain(s)
		tt.Frame()
		if !tt.HasText(audioAsAccountOfferText()) {
			t.Errorf("%s: no offer once it's closed", c.what)
		}
	}

	s := premiumShell(t, true)
	s.ask("first question", "The first.", "first ok", func() {})
	s.queued = append(s.queued, &question{title: "second question", message: "The second.", ok: "second ok", run: func() {}})
	tt := tester(t, s)
	tt.Frame()
	click(t, s, tt, "first ok")
	tt.Frame()
	if tt.HasText(audioAsAccountOfferText()) || !tt.HasText("The second.") {
		t.Errorf("the offer comes over the second question: %q", tt.Texts())
	}
	click(t, s, tt, "second ok")
	tt.Frame()
	if !tt.HasText(audioAsAccountOfferText()) {
		t.Error("no offer after the last question")
	}
}
