package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// audioAsAccountOffer offers, once, to play audio as the account, when the
// accounts tell that the YouTube Music account has Premium and Play audio
// as your account is off (#471), and MixMusic uses the first Google
// account of the session, the one yt-dlp can ask as (#643): a dialog says
// what it brings and what it risks, and chooses Every track only when
// asked. It waits while another dialog asks something. Answered either
// way, or closed, it never shows again; the choice stays in Settings ›
// Playback › Audio quality. It isn't offered while the user chose Only
// when YouTube asks to sign in (#644), nor while they chose less than High
// (#1604), which gains nothing from it, nor on phones, which have no such
// choice (#887).
func (s *shell) audioAsAccountOffer() {
	k := &s.lk
	open := ui.NewSignal(false)
	// due is whether the offer is to be made, as the settings, the question
	// asked and the accounts tell: the update's offer, which touch tells of
	// as the user answers it, goes first.
	due := func() bool {
		// It waits as well while a prompt or the palette takes what the user
		// types, whose next Space would answer it, as the accounts may tell of
		// Premium at any time, and between two questions that wait their turn.
		if s.naming.Get() != nil || s.paletteOpen.Get() || s.asking.Get() == nil && len(s.queued) > 0 {
			return false
		}
		set, asking := s.prefs.Get(), s.asking.Get()
		s.viewVer.Get()
		if onPhone || set.AudioAsAccount || set.AudioAsAccountWhenAsked || set.AudioAsAccountOffered || s.offer != nil || asking != nil ||
			set.Quality != settings.QualityBest {
			return false
		}
		yt := s.accounts().YouTube
		return yt.SignedIn && yt.Premium && yt.AuthUser == 0
	}
	ui.Watch(due, func(on, _ bool) {
		if on {
			open.Set(true)
		}
	})
	answer := func(on bool) {
		s.set.AudioAsAccountOffered = true
		if on {
			s.set.AudioAsAccount = true
		}
		s.save()
	}
	// Closed unanswered, it never shows again either.
	ui.Watch(open.Get, func(on, was bool) {
		if !on && was && !s.set.AudioAsAccountOffered {
			answer(false)
		}
	})
	s.dialog(open, dialogOptions{key: "audio-as-account-offer", title: locales.AudioAccount2Title(), width: 480, alert: true,
		message: audioAsAccountOfferText()}, func() {
		ui.Text(audioAsAccountOfferText()).Style(style.FontSize(k.bodySize()))
		ui.Text(locales.AudioAccount2Change()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	}, func() {
		// The offer comes unasked, and takes the focus from where it was:
		// not now has it, so that a Space pressed for the music or typed
		// in a search turns nothing on.
		s.dialogButton("audio-as-account-not-now", locales.AudioAccount2NotNow(), false).AutoFocus().OnClick(func() {
			answer(false)
			s.closeDialog(open)
		})
		s.dialogButton("audio-as-account-on", locales.AudioAccount2TurnOn(), true).OnClick(func() {
			answer(true)
			s.closeDialog(open)
		})
	})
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
