package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// audioAsAccountOffer offers, once, to play audio as the account, when the
// accounts tell that the YouTube Music account has Premium and Play audio
// as your account is off (#471), and MixMusic uses the first Google
// account of the session, the one yt-dlp can ask as (#643): a dialog says
// what it brings and what it risks, and chooses Every track only when
// asked. It waits while another dialog asks something. Answered either
// way, or closed, it never shows again; the choice stays in Settings ›
// Playback › Sound. It isn't offered while the user chose Only when
// YouTube asks to sign in (#644), nor on phones, which have no such choice
// (#887).
func (s *shell) audioAsAccountOffer() {
	if onPhone || s.set.AudioAsAccount || s.set.AudioAsAccountWhenAsked || s.set.AudioAsAccountOffered || s.offer != nil || s.asking != nil {
		return
	}
	if yt := s.accounts().YouTube; !yt.SignedIn || !yt.Premium || yt.AuthUser != 0 {
		return
	}
	k := &s.lk
	answer := func(on bool) {
		s.set.AudioAsAccountOffered = true
		if on {
			s.set.AudioAsAccount = true
		}
		s.save()
	}
	open := true
	s.dialog(&open, dialogOptions{key: "audio-as-account-offer", title: locales.AudioAccount2Title(), width: 480, alert: true,
		message: audioAsAccountOfferText()}, func() {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(audioAsAccountOfferText()).Style(style.FontSize(k.bodySize()))
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.AudioAccount2Change()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	}, func() {
		// The offer comes unasked, and takes the focus from where it was:
		// not now has it, so that a Space pressed for the music or typed
		// in a search turns nothing on.
		s.dialogButton("audio-as-account-not-now", locales.AudioAccount2NotNow(), false).AutoFocus().OnClick(func() {
			answer(false)
		})
		s.dialogButton("audio-as-account-on", locales.AudioAccount2TurnOn(), true).OnClick(func() {
			answer(true)
		})
	})
	if !open && !s.set.AudioAsAccountOffered {
		answer(false)
	}
}

// audioAsAccountOfferText tells what playing audio as the account brings,
// and what it risks.
func audioAsAccountOfferText() string { return locales.AudioAccount2Offer() }

// playAsAccount plays the track of the failure id again, as the user's
// YouTube Music account, once: the toast of a track YouTube asks to sign
// in to play offers it while Play audio as your account is off (#644).
// The track plays from its entry in the queue, which the player may have
// moved on from, as one the user chose; one the queue no longer holds
// asks as the account as it next plays.
func (s *shell) playAsAccount(id int) {
	f, ok := s.p.FailureOf(id)
	if !ok {
		return
	}
	s.svc.Player.AsAccountOnce(f.Track)
	s.p.PlayEntry(f.UID)
}
