package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// asIPhone has the test show a phone's app, an iPhone's or an Android
// phone's, until it ends.
func asIPhone(t *testing.T, iPhone bool) {
	t.Helper()
	wasPhone, wasWords := onPhone, statesInWords
	t.Cleanup(func() { onPhone, statesInWords = wasPhone, wasWords })
	onPhone, statesInWords = true, iPhone
}

// turns reports whether a turns on and off, as a switch or a check box.
func turns(a ui.AccessInfo) bool { return a.Role == ui.RoleSwitch || a.Role == ui.RoleCheckBox }

// TestIPhoneSwitchesSayTheirState reads each switch and check box of a
// phone's pages: on an iPhone each says On or Off after its name, as it is,
// and on an Android phone none does, as TalkBack says it itself (#1667).
func TestIPhoneSwitchesSayTheirState(t *testing.T) {
	for _, iPhone := range []bool{true, false} {
		asIPhone(t, iPhone)
		s := accessShell(t)
		tt := testerOf(t, s, 390, 900)
		found := map[string]int{}
		for _, p := range append(accessPaths(), welcomePath) {
			show(s, tt, p)
			settle(tt)
			for _, a := range laidOut(tt) {
				if !turns(a) {
					continue
				}
				want := ""
				if iPhone {
					want = locales.VoiceOverOff()
					if a.Checked {
						want = locales.VoiceOverOn()
					}
				}
				if a.Value != want {
					t.Errorf("iPhone %v, %s: %q says %q, not %q", iPhone, p, a.Name, a.Value, want)
				}
				found[a.Value]++
			}
		}
		if iPhone && (found[locales.VoiceOverOn()] == 0 || found[locales.VoiceOverOff()] == 0) {
			t.Errorf("the pages show %d switches on and %d off: the test needs both", found[locales.VoiceOverOn()], found[locales.VoiceOverOff()])
		}
	}
}

// TestIPhoneSwitchFollows turns a switch of Settings off and on again on an
// iPhone, and in another language: VoiceOver hears each as it comes.
func TestIPhoneSwitchFollows(t *testing.T) {
	asIPhone(t, true)
	on := ui.NewSignal(true)
	s := newTestShell(t)
	tt := partTester(t, s, func() { s.switchOf(on, "Autoplay"); s.checkboxOf(on, "Skip intros") }, 400, 300)
	says := func(want string) {
		t.Helper()
		tt.Frame()
		for _, role := range []ui.AccessRole{ui.RoleSwitch, ui.RoleCheckBox} {
			i := 0
			for _, a := range tt.AccessAll() {
				if a.Role == role {
					i++
					if a.Value != want {
						t.Errorf("%q says %q, not %q", a.Name, a.Value, want)
					}
				}
			}
			if i != 1 {
				t.Errorf("%d controls of role %d", i, role)
			}
		}
	}
	says("On")
	click(t, s, tt, "Autoplay")
	says("Off")
	on.Set(true)
	says("On")
	tt.SetLocale("de")
	says("Ein")
}

// TestIPadFolderSaysWhetherOpen closes a folder of the library in an iPad's
// sidebar: its header says Open, then Closed, and nothing on an Android
// tablet, where TalkBack tells it itself (#1667).
func TestIPadFolderSaysWhetherOpen(t *testing.T) {
	for _, iPad := range []bool{true, false} {
		asIPhone(t, iPad)
		s, tt, ids := sideShell(t, "", "Storm", "Rain")
		fileMix(t, s, ids, "Rain", "Weather")
		redraw(s)
		for _, open := range []bool{true, false} {
			want := ""
			switch {
			case iPad && open:
				want = locales.VoiceOverOpen()
			case iPad:
				want = locales.VoiceOverClosed()
			}
			head := locales.FoldersHeader("Weather", 1)
			if a, ok := tt.AccessNamed(head); !ok || a.Value != want || a.Expanded != open {
				t.Errorf("an iPad %v, open %v: the header says %q, not %q (found %v)", iPad, open, a.Value, want, ok)
			}
			click(t, s, tt, head)
		}
	}
}

// TestIPhoneHeadersSayWhetherOpen opens Show as a table on Stats, which an
// iPhone reads as closed, then as open.
func TestIPhoneHeadersSayWhetherOpen(t *testing.T) {
	asIPhone(t, true)
	s, _ := pseudoShell(t)
	tt := testerOf(t, s, 820, 2400)
	show(s, tt, "/stats")
	settle(tt)
	for _, want := range []string{locales.VoiceOverClosed(), locales.VoiceOverOpen()} {
		header, ok := tt.AccessByRole(ui.RoleDisclosure, s.lk.words(locales.StatsShowTable()))
		if !ok || header.Value != want {
			t.Errorf("the header of Stats' table says %q, not %q (found %v)", header.Value, want, ok)
		}
		for _, a := range tt.AccessAll() {
			if a.Role == ui.RoleDisclosure && a.Value == "" {
				t.Errorf("the header %q doesn't say whether it's open", a.Name)
			}
		}
		click(t, s, tt, s.lk.words(locales.StatsShowTable()))
		settle(tt)
	}
}
