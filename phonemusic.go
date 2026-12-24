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
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/settings"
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
	if runtime.GOOS == "ios" || phoneFilesApp {
		s.button("phone-music-add", locales.PhoneMusicAddSongs(), primary).OnClick(func() {
			s.addPhoneSongs()
		})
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
				s.tell(noticeOf(err))
			case !ok:
				s.tell(notice(locales.PhoneMusicDenied()))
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
				s.update(func() { s.tell(noticeOf(err)) })
			}
			return
		}
		n, err := s.svc.LocalFiles.AddToPhone(paths)
		s.update(func() {
			if n > 0 {
				s.tell(notice(locales.PhoneMusicAdded(n)))
			}
			if err != nil {
				s.tell(noticeOf(err))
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
	ui.Text(k.words(title)).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
	ui.Text(text).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.MaxWidth(640), style.Margin(0, 0, 24))
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
		s.phoneMusicButtons(true)
		s.button("computer-open", locales.ComputerOpenFiles(), false).OnClick(func() {
			s.openMusicFiles()
		})
	})
	// The folders the user left out, whose songs may be what is missed.
	for _, folder := range s.svc.LocalFiles.PhoneFolders() {
		if !s.leavesOut(folder) {
			continue
		}
		ui.RichText(func() {
			ui.Text(locales.ComputerLeftOutTitle(folder) + " · ")
			s.linkOf(k.sentence(locales.ComputerManage()), "").OnClick(func() {
				s.revealGroup("/settings/playback", computerSettingsGroup())
			})
		}).Key("left-out-"+folder).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Margin(16, 0, 0))
	}
}

// leavesOut reports whether the settings leave folder, a phone's, out of
// the library.
func (s *shell) leavesOut(folder string) bool {
	return slices.ContainsFunc(s.set.LeftOutFolders, func(p string) bool { return settings.SamePath(p, folder) })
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
			if lf.PhoneAllowed() {
				s.button("computer-rescan", locales.ComputerSettingsRescan(), false).Disabled(st.Scanning).
					Label(locales.ComputerSettingsRescanLabel()).OnClick(func() {
					lf.Rescan()
				})
			}
		}, "local", "files", "library", "music", "mp3", "flac", "phone")
		if lf.PhoneAllowed() {
			folders := lf.PhoneFolders()
			for i, folder := range folders {
				s.phoneFolderRow(st, i, folder, len(folders) > 1)
			}
		}
		// A phone's folder holds voice notes and the like too (#645).
		s.leaveOutRows()
		s.ownFilesRow()
	})
}

// phoneFolderRow is the row of folder, the phone's folder i: its tracks,
// and the files it skipped, as a computer's folder tells them, since one
// MixMusic can't play is no track (#1107). Where the phone has more than
// one, choice has a switch leave it out of the library, as Recordings,
// whose calls and voice notes are no music (#1585); one left out keeps its
// switch, to come back.
func (s *shell) phoneFolderRow(st localfiles.Status, i int, folder string, choice bool) {
	out := s.leavesOut(folder)
	choice = choice || out
	words := []string{folder}
	if choice {
		words = append(words, "exclude", "leave out", "scan")
	}
	s.rowWith(folder, func() {
		if out {
			ui.Text(locales.PhoneMusicLeftOut())
			return
		}
		s.folderLine(st, folderStatus(st, folder))
	}, func() {
		if !choice {
			return
		}
		held := ui.NewSignal(!out)
		s.switchOf(held, folder).Key("phone-folder-" + count(i)).OnChange(func() {
			left := slices.DeleteFunc(slices.Clone(s.set.LeftOutFolders), func(p string) bool { return settings.SamePath(p, folder) })
			if !held.Peek() {
				left = append(left, folder)
			}
			s.set.LeftOutFolders = left
			s.save()
			s.touch()
		})
	}, words...)
}
