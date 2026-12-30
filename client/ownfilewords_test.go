package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// TestOwnFileDialogNamesTheDevice has the dialog Play my own file… and its
// search say this device on a phone, a tablet or a TV, and this computer on
// a computer (#1401).
func TestOwnFileDialogNamesTheDevice(t *testing.T) {
	for _, phone := range []bool{false, true} {
		name := "computer"
		if phone {
			name = "phone"
		}
		t.Run(name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = phone
			s, _, sp := ownShell(t)
			tt := testerOf(t, s, 1280, 1800)
			s.ownFileSubject().Set(&ownFileView{track: sp, query: ui.NewSignal("zzzqqq"), busy: ui.NewSignal(false), problem: ui.NewSignal("")})
			show(s, tt, "/")
			until(t, s, tt, "the dialog", func() bool { return tt.HasText(deviceWords(locales.OwnFileNoMatch, locales.OwnFileNoMatchDevice)) })
			wantHas := []string{deviceWords(locales.OwnFileAbout, locales.OwnFileAboutDevice), deviceWords(locales.OwnFileNoMatch, locales.OwnFileNoMatchDevice)}
			wantNot := []string{locales.OwnFileAboutDevice(), locales.OwnFileNoMatchDevice()}
			if phone {
				wantNot = []string{locales.OwnFileAbout(), locales.OwnFileNoMatch()}
			}
			for _, w := range wantHas {
				if !tt.HasText(w) {
					t.Errorf("the dialog lacks %q: %q", w, tt.Texts())
				}
			}
			for _, w := range wantNot {
				if tt.HasText(w) {
					t.Errorf("the dialog shows %q: %q", w, tt.Texts())
				}
			}
			if phone && strings.Contains(strings.Join(tt.Texts(), "\n"), "this computer") {
				t.Errorf("a phone's dialog names the computer: %q", tt.Texts())
			}
		})
	}
}

// TestCopiesNoMatchNamesTheDevice has the dialog of a song's copies say no
// other song of this device matches on a phone, as it says this computer
// on a computer (#1401).
func TestCopiesNoMatchNamesTheDevice(t *testing.T) {
	for _, phone := range []bool{false, true} {
		name := "computer"
		if phone {
			name = "phone"
		}
		t.Run(name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = phone
			s, _ := copiesShell(t)
			tt := testerOf(t, s, 1280, 1400)
			show(s, tt, "/library/computer")
			until(t, s, tt, "the songs", func() bool { return tt.HasText("Low Water") })
			choose(t, s, tt, "Low Water", "Link a copy…")
			until(t, s, tt, "the dialog", func() bool { return s.copiesSubject().Peek() != nil && tt.HasText("copies of Low Water") })
			s.copiesSubject().Peek().query.Set("zzzqqq")
			want, other := locales.CopiesNoMatch(), locales.CopiesNoMatchDevice()
			if phone {
				want, other = other, want
			}
			until(t, s, tt, "the search", func() bool { return tt.HasText(want) })
			if tt.HasText(other) {
				t.Errorf("the dialog shows %q: %q", other, tt.Texts())
			}
		})
	}
}

// TestOwnFilesRowNamesTheDevice has the row Use my own files when a stream
// fails say this device on a phone, and this computer on a computer (#1401).
func TestOwnFilesRowNamesTheDevice(t *testing.T) {
	for _, phone := range []bool{false, true} {
		name := "computer"
		if phone {
			name = "phone"
		}
		t.Run(name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = phone
			s := newTestShell(t)
			tt := testerOf(t, s, 1280, 3600)
			show(s, tt, "/settings/playback")
			want, other := locales.OwnFilesDesc(), locales.OwnFilesDescDevice()
			if phone {
				want, other = other, want
			}
			if !tt.HasText(want) || tt.HasText(other) {
				t.Errorf("the row wants %q, not %q: %q", want, other, tt.Texts())
			}
		})
	}
}

// TestOwnFileSearchBoxNamesTheDevice has the empty search of the dialog
// Play my own file… say a song of this device on a phone, and of this
// computer on a computer (#1401).
func TestOwnFileSearchBoxNamesTheDevice(t *testing.T) {
	for _, phone := range []bool{false, true} {
		name := "computer"
		if phone {
			name = "phone"
		}
		t.Run(name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = phone
			s, _, sp := ownShell(t)
			tt := testerOf(t, s, 1280, 1800)
			s.ownFileSubject().Set(&ownFileView{track: sp, query: ui.NewSignal(""), busy: ui.NewSignal(false), problem: ui.NewSignal("")})
			show(s, tt, "/")
			label, place := locales.CopiesFindLabel(), s.lk.sentence(locales.CopiesFindPlaceholder())
			if phone {
				label, place = locales.CopiesFindLabelDevice(), s.lk.sentence(locales.CopiesFindPlaceholderDevice())
			}
			until(t, s, tt, "the box", func() bool { _, ok := tt.AccessNamed(label); return ok })
			if info, _ := tt.AccessNamed(label); info.Placeholder != place {
				t.Errorf("the box's placeholder is %q, want %q", info.Placeholder, place)
			}
		})
	}
}
