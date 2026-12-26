package main

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
)

// stateSettings is the shell's state of Settings and the accounts, which the files of that
// area keep: a field here is the shell's (s.field). What the window shows
// that changes is a *ui.Signal, or a value a signal derives.
type stateSettings struct {
	// slideSaves are the saves a slider's changes wait for, by its key
	// (saveSoon).
	slideSaves map[string]func()
	// slideHolds is how many sliders the pointer or a finger holds
	// (slideHold): the settings', the remote page's and the mini player's
	// seek line (tellPress), and on a phone or a tablet any other
	// (fingerKeeps). slideDue is whether a save waits for them to be let
	// go, and slideTouch whether the rows wait to be made again (touchFreed).
	slideHolds int
	slideDue   bool
	slideTouch bool
	// slideCap cancels the longest wait of either for a held slider
	// (capSlide).
	slideCap func()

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

// slideHoldMost is the longest a save waits for a held slider that stays
// still to be let go: one that never tells its release, as one whose page
// went from under the pointer, delays the save no longer.
const slideHoldMost = 5 * time.Second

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
	s.slideMoved()
	s.slideSaves[key] = s.ctx.After(slideSaveAfter, func() {
		delete(s.slideSaves, key)
		s.saveSlid()
	})
}

// saveSlid saves what the sliders changed, once none is held: the save
// makes the rows again, which would take a slider held still from under
// the hand, and the drag with it.
func (s *shell) saveSlid() {
	if s.slideHolds > 0 && s.ctx != nil {
		if !s.slideDue {
			s.slideDue = true
			s.capSlide()
		}
		return
	}
	s.slideDue = false
	if s.slideCap != nil {
		s.slideCap()
		s.slideCap = nil
	}
	s.save()
}

// keepSlid keeps in s.set, over the settings refresh just read, what a
// slider changed and that isn't saved yet: old is what s.set was, made of
// was. The slider would go back under a finger that holds it still, and
// what was read be saved as it lifts.
func (s *shell) keepSlid(was, old settings.Settings) {
	if len(s.slideSaves) == 0 && !s.slideDue {
		return
	}
	if kept, err := store.Merge(was, s.set, old.Clean()); err == nil {
		s.set = kept
	}
}

// capSlide has what waits for a held slider, the save or the rows, come
// after slideHoldMost all the same: the release of one may never come.
func (s *shell) capSlide() {
	if s.slideCap != nil {
		s.slideCap()
	}
	s.slideCap = s.ctx.After(slideHoldMost, func() {
		s.slideCap = nil
		if s.slideTouch {
			s.slideTouch = false
			s.touch()
		}
		if s.slideDue {
			s.slideDue = false
			s.save()
		}
	})
}

// slideMoved has what waits for a held slider wait anew: it moved, so it
// is still in the hand, which what waits would take it from.
func (s *shell) slideMoved() {
	if s.slideCap != nil {
		s.capSlide()
	}
}

// slideHold is the OnPress of a slider that saves with saveSoon: while
// the pointer or a finger holds it, the save waits, and comes as it lets
// go, or as the slider goes.
func (s *shell) slideHold() func(down bool) {
	held := false
	letGo := func() {
		if !held {
			return
		}
		held = false
		s.slideHolds = max(s.slideHolds-1, 0)
		if s.slideHolds > 0 {
			return
		}
		if s.slideCap != nil {
			s.slideCap()
			s.slideCap = nil
		}
		if s.slideTouch {
			s.slideTouch = false
			s.touch()
		}
		if s.slideDue {
			s.saveSlid()
		}
	}
	// A slider made again or gone while held tells no release: the save
	// comes after what removed it.
	ui.OnCleanup(func() { s.update(letGo) })
	return func(down bool) {
		switch {
		case down && !held:
			held = true
			s.slideHolds++
		case !down:
			letGo()
		}
	}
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
