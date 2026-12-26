package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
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

// TestIPhoneHeadersSayWhetherOpen opens Show as a table and Show as a list
// on Stats, which an iPhone reads as buttons, closed, then open.
func TestIPhoneHeadersSayWhetherOpen(t *testing.T) {
	asIPhone(t, true)
	s := tasteShell(t, tastePlays())
	tt := testerOf(t, s, 820, 2800)
	showTaste(s, tt)
	tasteMap(t, s, tt)
	for _, name := range []string{s.lk.words(locales.StatsShowTable()), s.lk.words(locales.StatsTasteShowList())} {
		for _, want := range []string{locales.VoiceOverClosed(), locales.VoiceOverOpen()} {
			if header, ok := tt.AccessByRole(ui.RoleButton, name); !ok || header.Value != want {
				t.Errorf("the header %q says %q, not %q (a button: %v)", name, header.Value, want, ok)
			}
			click(t, s, tt, name)
			settle(tt)
		}
	}
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleDisclosure {
			t.Errorf("VoiceOver doesn't hear that the header %q is a button", a.Name)
		}
	}
}

// TestIPhoneDrawnBoxesSayTheirState reads the check boxes the app draws
// itself, that select songs and entries and that tag, which say On or Off on
// an iPhone as the others do.
func TestIPhoneDrawnBoxesSayTheirState(t *testing.T) {
	asIPhone(t, true)
	s := newTestShell(t)
	s.p.PlayTracks(testTracks[:2], 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	queue := s.p.State().Queue
	s.pickIn("songs")
	s.pickSet(testTracks[0], true)
	s.queuePick(queue[1].UID, true)
	tt := partTester(t, s, func() {
		for i := range 2 {
			s.pickBox("songs", i, testTracks[i], testTracks[:2])
			s.queuePickBox(queue[i].UID, queue[i])
		}
		s.checkRow("work", "Work out", "", false, nil, func(bool) {})
		s.checkRow("run", "Run", "", true, nil, func(bool) {})
	}, 390, 600)
	tt.Frame()
	var says []string
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleCheckBox {
			says = append(says, a.Name+", "+a.Value)
		}
	}
	first, second := locales.TrackSelectRow(testTracks[0].Title), locales.TrackSelectRow(testTracks[1].Title)
	if want := []string{first + ", On", first + ", Off", second + ", Off", second + ", On", "Work out, Off", "Run, On"}; !slices.Equal(says, want) {
		t.Errorf("the check boxes say\n%q\nwant\n%q", says, want)
	}
}

// TestSwitchesAreTold has the app make no switch nor check box without
// tellsOn.
func TestSwitchesAreTold(t *testing.T) {
	made := regexp.MustCompile(`(ui|mobile)\.(Switch|Checkbox)(State|Group)?(Base)?\(`)
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			if !made.MatchString(line) {
				continue
			}
			if found++; !strings.Contains(line, "tellsOn(") {
				t.Errorf("%s:%d makes a control whose state VoiceOver doesn't say: use switchOf, checkboxOf or checkboxBase", name, i+1)
			}
		}
	}
	if found != 3 {
		t.Errorf("%d lines make switches and check boxes, want the 3 of the helpers", found)
	}
}
