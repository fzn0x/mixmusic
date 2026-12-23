package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// stateSettings is the shell's state of Settings and the accounts, which the files of that
// area keep: a field here is the shell's (s.field). What the window shows
// that changes is a *ui.Signal, or a value a signal derives.
type stateSettings struct {
	// slideSaves are the saves a slider's changes wait for, by its key
	// (saveSoon).
	slideSaves map[string]func()

	// onBattery is whether the computer ran on battery as refresh last read
	// it.
	onBattery bool
	// fileProblem is the mistake in settings.json as refresh last read it.
	fileProblem string

	// Settings 1: accounts.go ... settings_identify.go.

	// Settings 2: settings_language.go ... youtubeaccounts.go.

	// lyricsFocus is the key of the source of lyrics whose row takes the
	// focus when the list is made again, after Alt+Up or Alt+Down moved it.
	lyricsFocus string
	// moveFocus is the Move up or Move down button that takes the focus
	// once the item it moved shows at its new place (moveButtons).
	moveFocus string

	// youtubeMenuOpened is whether the top bar's menu of YouTube Music
	// accounts shows (youtubeMenu).
	youtubeMenuOpened *ui.Signal[bool]
}

// slideSaveAfter is how long the settings wait, once a slider moved, before
// they save: the save makes the settings page again, which would let go of
// the slider under the user's hand.
const slideSaveAfter = 250 * time.Millisecond

// saveSoon saves the settings when the slider of key has not moved for
// slideSaveAfter. A slider's handler changes s.set, then calls it.
func (s *shell) saveSoon(key string) {
	if cancel := s.slideSaves[key]; cancel != nil {
		cancel()
	}
	if s.ctx == nil {
		s.save()
		return
	}
	if s.slideSaves == nil {
		s.slideSaves = map[string]func(){}
	}
	s.slideSaves[key] = s.ctx.After(slideSaveAfter, func() {
		delete(s.slideSaves, key)
		s.save()
	})
}

// textDraft is the draft of the text field of key, made empty the first
// time: for a form's fields, which the settings keep nowhere (settingInput
// is for a setting's). Its text is a signal that outlives the page made
// again.
func (s *shell) textDraft(key string) *draft {
	d := s.drafts[key]
	if d == nil {
		d = &draft{text: ui.NewSignal("")}
		s.drafts[key] = d
	}
	return d
}

// scrollsAlone is a box around area, a scroller inside a page, as a text
// area: the scrolling over it never pulls the page. The box takes the
// handler, as one of the scroller's own would take the place of its
// scrolling.
func (s *shell) scrollsAlone(area func()) {
	ui.Column().OnScroll(s.scrolledInside).Children(area)
}

// scrolledInside is the scroll handler of the box around a scroller inside
// a page (scrollsAlone): the scrolling over it goes on to the page's
// handler, and never pulls the page (pullrefresh.go).
func (s *shell) scrolledInside(ui.ScrollEvent) bool {
	s.pull.inside = true
	return false
}

// youtubeMenu is whether the top bar's menu of YouTube Music accounts
// shows: the palette's command opens it.
func (s *shell) youtubeMenu() *ui.Signal[bool] {
	if s.youtubeMenuOpened == nil {
		s.youtubeMenuOpened = ui.NewSignal(false)
	}
	return s.youtubeMenuOpened
}
