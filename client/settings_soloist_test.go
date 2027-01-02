package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/soloist"
	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/locales"
)

// soloistHere shows Settings › Playback with build as what is here of Soloist,
// which an install changes to made and a removal to none, and the key of the
// app's own.
func soloistHere(t *testing.T, build *soloist.Status, install func(progress func(done, total int64)) error) (*shell, *ui.Tester) {
	t.Helper()
	wasInstall, wasRemove, wasStatus := installSoloist, removeSoloist, soloistStatus
	t.Cleanup(func() { installSoloist, removeSoloist, soloistStatus = wasInstall, wasRemove, wasStatus })
	installSoloist = func(_ *shell, _ context.Context, progress func(done, total int64)) error { return install(progress) }
	s := newTestShell(t)
	removeSoloist = func(s *shell) error {
		s.update(func() { *build = soloist.Status{Supported: true} })
		return nil
	}
	soloistStatus = func(s *shell) app.SoloistStatus {
		// Whatever the computer of the test, whose own may have none.
		st := app.SoloistStatus{Status: *build}
		own := wasStatus(s)
		st.Key, st.KeyHint = own.Key, own.KeyHint
		return st
	}
	s.loads["tools"] = &loaded[tools.Status]{done: true}
	tt := testerOf(t, s, 1280, 16000)
	show(s, tt, "/settings/playback")
	return s, tt
}

// TestSoloistSettings installs Spotify Soloist from the settings, tells how far
// the download came, the version and its last day, and removes it (#1628).
func TestSoloistSettings(t *testing.T) {
	build := soloist.Status{Supported: true}
	came, end, goes := make(chan bool), make(chan error), make(chan bool)
	last := time.Date(2027, 3, 25, 12, 0, 0, 0, time.UTC)
	s, tt := soloistHere(t, &build, func(progress func(done, total int64)) error {
		progress(40, 100)
		came <- true
		return <-end
	})
	got := strings.Join(tt.Texts(), " ")
	if !strings.Contains(got, "MixMusic downloads") || strings.Contains(got, locales.SoloistKey()) {
		t.Fatalf("not installed, the row says %q", got)
	}
	for _, link := range []string{"Spotify Soloist", locales.SoloistTerms()} {
		if _, ok := tt.AccessByRole(ui.RoleLink, link); !ok {
			t.Errorf("no link %q", link)
		}
	}

	click(t, s, tt, locales.SoloistInstall())
	<-came
	until(t, s, tt, "the progress", func() bool { return tt.HasText(locales.DownloadsMarkProgress(40)) })
	if _, ok := tt.AccessByRole(ui.RoleButton, locales.SoloistInstall()); ok {
		t.Error("it can be installed twice")
	}
	end <- errors.New("no space left")
	until(t, s, tt, "the failure", func() bool { return tt.HasText(locales.SoloistFailed("no space left")) })

	click(t, s, tt, locales.SoloistInstall())
	<-came
	s.update(func() { build = soloist.Status{Supported: true, Installed: true, Version: "2.1.1.14", Expires: last} })
	end <- nil
	until(t, s, tt, "the version", func() bool { return tt.HasText(locales.SoloistInstalled("2.1.1.14", dateIn(last.Local(), "yMMMd"))) })
	if tt.HasText(locales.SoloistFailed("no space left")) {
		t.Error("the failure stays")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, locales.SoloistInstall()); ok {
		t.Error("installed, it can be installed")
	}

	// A removal is no download, though nothing is installed before it ends.
	removes := removeSoloist
	removeSoloist = func(s *shell) error {
		err := removes(s)
		goes <- true
		<-goes
		return err
	}
	click(t, s, tt, locales.ComputerSettingsRemove())
	<-goes
	until(t, s, tt, "the build to go", func() bool { return !build.Installed })
	s.touch()
	tt.Frame()
	if b, ok := tt.AccessByRole(ui.RoleButton, locales.SoloistInstall()); !ok || !b.Disabled || tt.HasText(locales.DownloadsMarkProgress(0)) {
		t.Errorf("while it is removed: %+v, %q", b, tt.Texts())
	}
	goes <- true
	until(t, s, tt, "the removal", func() bool {
		b, ok := tt.AccessByRole(ui.RoleButton, locales.SoloistInstall())
		return ok && !b.Disabled
	})
}

// TestSoloistKey keeps the listener's key, tells only its end, refuses what
// can't be one, and forgets it (#1628).
func TestSoloistKey(t *testing.T) {
	build := soloist.Status{Supported: true, Installed: true, Version: "2.1.1.14", Expires: time.Now().Add(time.Hour)}
	s, tt := soloistHere(t, &build, nil)
	if _, ok := tt.AccessByRole(ui.RoleLink, locales.AccountSettingsSpotifyDashboard()); !ok {
		t.Fatalf("no link to the dashboard: %q", tt.Texts())
	}
	kept := func() app.SoloistStatus { return s.a.SoloistStatus() }
	s.textDraft(soloistKeyField).text.Set("two words")
	tt.Frame()
	// Song recognition's button comes first.
	press := func(key string) {
		t.Helper()
		in, ok := tt.Find(locales.SoloistKey())
		if !ok {
			t.Fatalf("no field of the key: %q", tt.Texts())
		}
		for _, b := range tt.AccessAll() {
			if b.Role == ui.RoleButton && b.Name == key && b.Bounds.Y+b.Bounds.H > in.Y {
				tt.ClickAt(pt(b.Bounds.X+b.Bounds.W/2, b.Bounds.Y+b.Bounds.H/2))
				drain(s)
				tt.Frame()
				return
			}
		}
		t.Fatalf("no button %q", key)
	}
	press(locales.IdentifySettingsSave())
	if !tt.HasText(locales.SoloistKeyBad()) || s.textDraft(soloistKeyField).text.Peek() == "" {
		t.Errorf("two words are a key: %q", tt.Texts())
	}
	s.textDraft(soloistKeyField).text.Set(" 0123456789abcdef \n")
	tt.Frame()
	press(locales.IdentifySettingsSave())
	supported := kept().Supported
	if st := kept(); supported && (!st.Key || st.KeyHint != "cdef") {
		t.Fatalf("kept %+v", st)
	}
	if s.textDraft(soloistKeyField).text.Peek() != "" {
		t.Error("the key stayed in its field")
	}
	if !supported {
		t.Skip("Spotify has no build for this computer")
	}
	if !tt.HasText(locales.SoloistKeyKept("cdef", secretWhere())) || strings.Contains(strings.Join(tt.Texts(), " "), "0123") {
		t.Errorf("the key's row: %q", tt.Texts())
	}
	press(locales.ComputerSettingsRemove())
	until(t, s, tt, "the key to go", func() bool {
		_, ok := tt.AccessByRole(ui.RoleLink, locales.AccountSettingsSpotifyDashboard())
		return ok && !kept().Key
	})
}

// TestSoloistExpired offers the newest build once the one here is past its days,
// as after a while without MixMusic, and tells how far its download came
// (#1628).
func TestSoloistExpired(t *testing.T) {
	last := time.Date(2026, 3, 25, 12, 0, 0, 0, time.UTC)
	build := soloist.Status{Supported: true, Installed: true, Version: "2.1.1.14", Expires: last, Expired: true}
	end := make(chan error)
	s, tt := soloistHere(t, &build, func(progress func(done, total int64)) error {
		progress(40, 100)
		return <-end
	})
	if !tt.HasText(locales.SoloistExpired("2.1.1.14", dateIn(last.Local(), "yMMMd"))) {
		t.Errorf("the row: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, locales.SoloistInstall()); !ok {
		t.Error("the newest can't be installed")
	}
	click(t, s, tt, locales.SoloistInstall())
	until(t, s, tt, "the progress", func() bool { return tt.HasText(locales.DownloadsMarkProgress(40)) })
	s.update(func() { build.Expired = false })
	end <- nil
	until(t, s, tt, "the new build", func() bool { return !tt.HasText(locales.DownloadsMarkProgress(40)) })
}

// TestSoloistUnread tells why what is kept of Soloist can't be read, and lets
// it be installed anew, and why its key can't be (#1628).
func TestSoloistUnread(t *testing.T) {
	build := soloist.Status{Supported: true}
	s, tt := soloistHere(t, &build, nil)
	was := soloistStatus
	soloistStatus = func(s *shell) app.SoloistStatus {
		st := was(s)
		if !st.Installed {
			st.Err = errors.New("the folder is locked")
		}
		st.Key, st.KeyErr = false, errors.New("the keyring is locked")
		return st
	}
	s.touch()
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, locales.SoloistInstall()); !ok || !tt.HasText("the folder is locked") {
		t.Errorf("the row: %q", tt.Texts())
	}
	build = soloist.Status{Supported: true, Installed: true, Version: "2.1.1.14", Expires: time.Now().Add(time.Hour)}
	s.touch()
	tt.Frame()
	if _, ok := tt.Find(locales.SoloistKey()); !ok || !tt.HasText("the keyring is locked") {
		t.Errorf("the key's row: %q", tt.Texts())
	}
}

// TestSoloistNoBuild says that Spotify has none for a phone, the one tool its
// settings tell of, nor for some computers (#1628).
func TestSoloistNoBuild(t *testing.T) {
	for _, phone := range []bool{false, true} {
		if phone {
			asDevice(t, "android", 412, 915)
		}
		build := soloist.Status{}
		_, tt := soloistHere(t, &build, nil)
		if !tt.HasText(locales.SoloistNoBuild()) {
			t.Errorf("phone %v: the row: %q", phone, tt.Texts())
		}
		if _, ok := tt.AccessByRole(ui.RoleButton, locales.SoloistInstall()); ok || phone == tt.HasText("ffmpeg") {
			t.Errorf("phone %v: %q", phone, tt.Texts())
		}
	}
}

// TestSoloistSpotifyChoice offers Spotify tracks through Spotify Soloist
// where it runs, saves the choice, and tells, until Soloist is installed
// with its key, that they play from YouTube Music (#1629).
func TestSoloistSpotifyChoice(t *testing.T) {
	if !app.SoloistRunsHere() {
		t.Skip("Spotify has no Soloist for this system")
	}
	build := soloist.Status{Supported: true}
	s, tt := soloistHere(t, &build, func(func(done, total int64)) error { return nil })
	s.setPref(func(st *settings.Settings) { st.SpotifyOn, st.SpotifyPlayback = true, settings.SpotifyPlaybackMatch })
	show(s, tt, "/settings/playback")
	through := s.lk.words(locales.PlaybackThroughSoloist())
	if !tt.HasText(locales.PlaybackThroughSoloistDesc()) || tt.HasText(locales.PlaybackSoloistSetUp()) {
		t.Fatalf("Settings › Playback: %q", tt.Texts())
	}
	clickRole(t, s, tt, ui.RoleRadio, through)
	until(t, s, tt, "the choice saved", func() bool {
		return s.svc.Preferences.Get().SpotifyPlayback == settings.SpotifyPlaybackSoloist
	})
	until(t, s, tt, "the hint to set it up", func() bool { return tt.HasText(locales.PlaybackSoloistSetUp()) })
	s.update(func() {
		build = soloist.Status{Supported: true, Installed: true, Version: "2.1.1.14", Expires: time.Now().Add(80 * 24 * time.Hour)}
	})
	s.touch()
	tt.Frame()
	if key := soloistStatus(s).Key; tt.HasText(locales.PlaybackSoloistSetUp()) == key {
		t.Errorf("installed, with a key %v: %q", key, tt.Texts())
	}
}

// TestSoloistPairing tells the steps that sign Soloist in from a Spotify app,
// waits for the app as the listener connects, and stops as they cancel. Once
// the app signed it in, the row tells so, without the steps.
func TestSoloistPairing(t *testing.T) {
	build := soloist.Status{Supported: true, Installed: true, Version: "2.1.1.14", Expires: time.Now().Add(80 * 24 * time.Hour)}
	s, tt := soloistHere(t, &build, nil)
	status := soloistStatus
	soloistStatus = func(s *shell) app.SoloistStatus {
		st := status(s)
		st.Key, st.KeyHint = true, "cdef"
		return st
	}
	answers := make(chan error)
	was := pairSoloist
	t.Cleanup(func() { pairSoloist = was })
	pairSoloist = func(_ *shell, ctx context.Context) error {
		select {
		case err := <-answers:
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	s.touch()
	tt.Frame()
	for _, step := range []string{locales.SoloistPairIntro(), locales.SoloistPairOpen(), locales.SoloistPairDevices(), locales.SoloistPairChoose()} {
		if !tt.HasText(step) {
			t.Fatalf("no step %q: %q", step, tt.Texts())
		}
	}
	if tt.HasText(locales.SoloistSignedIn()) {
		t.Error("signed in before an app chose it")
	}
	clickRole(t, s, tt, ui.RoleButton, locales.SoloistConnect())
	until(t, s, tt, "the wait", func() bool { return tt.HasText(locales.SoloistPairing()) })
	if _, ok := tt.AccessByRole(ui.RoleStatus, locales.SoloistPairing()); !ok {
		t.Error("the wait isn't told to screen readers")
	}
	// The second press of a double click cancels nothing, however slow the
	// computer of the test is; a press after it does.
	twice := soloistPairTwice
	t.Cleanup(func() { soloistPairTwice = twice })
	soloistPairTwice = time.Hour
	clickRole(t, s, tt, ui.RoleButton, locales.SoloistPairCancel())
	if !tt.HasText(locales.SoloistPairing()) {
		t.Error("a double click cancelled the wait")
	}
	soloistPairTwice = 0
	clickRole(t, s, tt, ui.RoleButton, locales.SoloistPairCancel())
	until(t, s, tt, "the cancel", func() bool {
		_, ok := tt.AccessByRole(ui.RoleButton, locales.SoloistConnect())
		return ok && !tt.HasText(locales.SoloistPairing())
	})

	clickRole(t, s, tt, ui.RoleButton, locales.SoloistConnect())
	until(t, s, tt, "the wait", func() bool { return tt.HasText(locales.SoloistPairing()) })
	answers <- errors.New("Spotify Soloist didn't start on this computer")
	until(t, s, tt, "the failure", func() bool { return tt.HasText("Spotify Soloist didn't start on this computer") })

	clickRole(t, s, tt, ui.RoleButton, locales.SoloistConnect())
	until(t, s, tt, "the wait", func() bool { return tt.HasText(locales.SoloistPairing()) })
	s.update(func() { build.SignedIn = true })
	answers <- nil
	until(t, s, tt, "signed in", func() bool { return tt.HasText(locales.SoloistSignedIn()) })
	if tt.HasText(locales.SoloistPairOpen()) || tt.HasText("Spotify Soloist didn't start on this computer") {
		t.Errorf("signed in, the row says %q", tt.Texts())
	}
}
