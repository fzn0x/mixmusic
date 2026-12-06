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
func (s *shell) phoneMusicButtons(c *ui.Context, primary bool) {
	if !s.svc.LocalFiles.PhoneAllowed() {
		if s.button(c, "phone-music-allow", locales.PhoneMusicAllow(), primary).Clicked() {
			s.allowPhoneMusic()
		}
		return
	}
	if (runtime.GOOS == "ios" || phoneFilesApp) && s.button(c, "phone-music-add", locales.PhoneMusicAddSongs(), primary).Clicked() {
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
func (s *shell) phoneMusicEmpty(c *ui.Context, st localfiles.Status) {
	k := &s.lk
	title, text := locales.PhoneMusicEmptyTitle(), s.phoneMusicText()
	if st.Scanning {
		title, text = locales.ComputerScanningTitle(), scanLine(st)
	}
	ui.Text(c, k.words(title)).FontSize(k.bigSize()).FontWeight(k.displayWeight()).Font(k.display).TextColor(k.accent)
	ui.Text(c, text).FontSize(k.subtitleSize()).FontWeight(k.leadWeight()).MaxWidth(640).Margin(0, 0, 24)
	ui.Row(c).Gap(8).Wrap().Children(func() {
		s.phoneMusicButtons(c, true)
		if s.button(c, "computer-open", locales.ComputerOpenFiles(), false).Clicked() {
			s.openMusicFiles()
		}
	})
}

// phoneMusicSettings is Settings › Playback › Music on this device: the
// phone's folder, with how many tracks it holds, and its ways.
func (s *shell) phoneMusicSettings(c *ui.Context) {
	k := &s.lk
	lf := s.svc.LocalFiles
	st := lf.Status()
	s.group(c, locales.PhoneMusicSettingsGroup(), func() {
		about := s.phoneMusicText()
		if st.Scanning {
			about = scanLine(st)
		}
		s.row(c, locales.ComputerSettingsFolders(), about, func() {
			s.phoneMusicButtons(c, false)
			if lf.PhoneAllowed() && s.button(c, "computer-rescan", locales.ComputerSettingsRescan(), false).Disabled(st.Scanning).
				Label(locales.ComputerSettingsRescanLabel()).Clicked() {
				lf.Rescan()
			}
		}, "local", "files", "library", "music", "mp3", "flac", "phone")
		if folder := lf.PhoneFolder(); folder != "" && lf.PhoneAllowed() {
			f := folderStatus(st, folder)
			s.rowWith(c, folder, func() {
				switch {
				case f.Problem != "":
					ui.Text(c, locales.ComputerSettingsProblem(folderProblem(f.Problem))).TextColor(k.danger)
				default:
					ui.Text(c, locales.ComputerSettingsTracks(f.Tracks))
				}
			}, func() {}, folder)
		}
		// A phone's folder holds voice notes and the like too (#645).
		s.leaveOutRows(c)
	})
}
