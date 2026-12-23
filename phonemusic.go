package main

// The music on a phone or a tablet (#902): its one folder, which the user
// doesn't choose (internal/app/phonemusic.go). Library › On this device
// shows its songs, or, while it has none, how they come there: Android
// asks first to let MixMusic read them, and on iPhone and iPad the user
// adds them in the Files app, or with Add songs, which copies them in.
// Settings › Playback shows the folder, with the same ways.

import (
	"context"
	"runtime"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/locales"
)

// onThisDevice names the music the library reads from files: on this
// computer, or on a phone or a tablet, on this device.
func onThisDevice() string {
	if onPhone {
		return locales.LibraryOnThisDevice()
	}
	return locales.LibraryOnThisComputer()
}

// phoneMusicText says where the phone's songs come from: Android's Music
// folder, once the user lets MixMusic read it, or MixMusic's folder in the
// Files app.
func (s *shell) phoneMusicText() string {
	switch {
	case !s.svc.LocalFiles.PhoneAllowed():
		return locales.PhoneMusicAllowText()
	case runtime.GOOS == "ios" || phoneFilesApp:
		return locales.PhoneMusicFilesText()
	}
	return locales.PhoneMusicAndroidText()
}

// phoneFilesApp has the tests show iOS's ways on any system.
var phoneFilesApp = false

// phoneMusicButtons are the ways the phone's songs come: Allow, while
// Android hasn't let MixMusic read them, and on iPhone and iPad Add songs.
func (s *shell) phoneMusicButtons(primary bool) {
	if !s.svc.LocalFiles.PhoneAllowed() {
		s.button("phone-music-allow", locales.PhoneMusicAllow(), primary).OnClick(func() {
			s.allowPhoneMusic()
		})
		return
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if (runtime.GOOS == "ios" || phoneFilesApp) && s.button("phone-music-add", locales.PhoneMusicAddSongs(), primary).Clicked() {
		s.addPhoneSongs()
	}
}

// allowPhoneMusic asks Android to let MixMusic read the phone's songs, and
// says what to do where it doesn't.
func (s *shell) allowPhoneMusic() {
	go func() {
		ok, err := s.svc.LocalFiles.AllowPhone(context.Background())
		s.update(func() {
			switch {
			case err != nil:
				s.notes = append(s.notes, noticeOf(err))
			case !ok:
				s.notes = append(s.notes, notice(locales.PhoneMusicDenied()))
			}
		})
	}()
}

// addPhoneSongs asks for songs, as the system's picker gives them, and
// copies them into the phone's folder.
func (s *shell) addPhoneSongs() {
	go func() {
		paths, err := s.svc.LocalFiles.ChooseFiles(s.win)
		if err != nil || len(paths) == 0 {
			if err != nil {
				s.update(func() { s.notes = append(s.notes, noticeOf(err)) })
			}
			return
		}
		n, err := s.svc.LocalFiles.AddToPhone(paths)
		s.update(func() {
			if n > 0 {
				s.notes = append(s.notes, notice(locales.PhoneMusicAdded(n)))
			}
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
			}
		})
	}()
}

// phoneMusicEmpty is Library › On this device while it holds no song: how
// they come there, or the scan under way.
func (s *shell) phoneMusicEmpty(st localfiles.Status) {
	k := &s.lk
	title, text := locales.PhoneMusicEmptyTitle(), s.phoneMusicText()
	if st.Scanning {
		title, text = locales.ComputerScanningTitle(), scanLine(st)
	}
	// TODO(mygo 1.0): .FontSize(k.bigSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(k.words(title)).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
	// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Text(text).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.MaxWidth(640)).Margin(0, 0, 24)
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
		s.phoneMusicButtons(true)
		s.button("computer-open", locales.ComputerOpenFiles(), false).OnClick(func() {
			s.openMusicFiles()
		})
	})
}

// phoneMusicSettings is Settings › Playback › Music on this device: the
// phone's folder, with how many tracks it holds and how many files
// MixMusic skipped, and its ways.
func (s *shell) phoneMusicSettings() {
	lf := s.svc.LocalFiles
	st := lf.Status()
	s.group(computerSettingsGroup(), func() {
		about := s.phoneMusicText()
		if st.Scanning {
			about = scanLine(st)
		}
		s.row(locales.ComputerSettingsFolders(), about, func() {
			s.phoneMusicButtons(false)
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if lf.PhoneAllowed() && s.button("computer-rescan", locales.ComputerSettingsRescan(), false).Disabled(st.Scanning).
				Label(locales.ComputerSettingsRescanLabel()).Clicked() {
				lf.Rescan()
			}
		}, "local", "files", "library", "music", "mp3", "flac", "phone")
		if lf.PhoneAllowed() {
			// The files it skipped too, as a computer's folder tells
			// them: one MixMusic can't play is no track (#1107).
			for _, folder := range lf.PhoneFolders() {
				s.rowWith(folder, func() { s.folderLine(st, folderStatus(st, folder)) }, func() {}, folder)
			}
		}
		// A phone's folder holds voice notes and the like too (#645).
		s.leaveOutRows()
		s.ownFilesRow()
	})
}
