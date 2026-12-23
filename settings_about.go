package main

import (
	"context"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// The groups of Settings › About: this copy of MixMusic and its licenses
// here, the updates in desktop.go.

func init() { addSettings("about", 10, (*shell).mixmusicSettings) }

// aboutDescriptionWords say what MixMusic is, and on a computer where its
// data lives: a phone, a tablet or a TV keeps it in a folder no file
// manager shows (#1401). A build under the GPL, version 3, as a whole, as
// for Windows (app.Info.GPL), says so (#928).
func aboutDescriptionWords(dataDir string, gpl bool) string {
	switch {
	case onPhone:
		return locales.AboutDescriptionDevice()
	case gpl:
		return locales.AboutDescriptionGpl(dataDir)
	}
	return locales.AboutDescription(dataDir)
}

// mixmusicSettings tell of this copy of MixMusic, and of a newer one.
func (s *shell) mixmusicSettings() {
	k := &s.lk
	info := s.svc.System.Info()
	u := s.svc.System.Updates()
	s.group("MixMusic", func() {
		version := "MixMusic " + info.Version + " · " + info.Platform + " " + info.Arch
		if build, ok := buildName(u.Kind); ok {
			version += " · " + build
		}
		s.row(locales.AboutVersion(), version, func() {})
		s.releaseRow(u)
		// Its links go under it, as they are many.
		about := aboutDescriptionWords(info.DataDir, info.GPL)
		s.found("MixMusic", about+" source code, contribute, report a problem, a bug, open logs folder, save the log", func() {
			ui.Column().Style(style.Gap(4), style.Padding(14, 0)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("MixMusic").Style(style.FontSize(k.bodySize()))
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(about).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
				ui.Row().Style(style.Gap(8), style.Wrap(true)).Margin(12, 0, 0).Children(func() {
					const repo = "https://github.com/fzn0x/mixmusic"
					s.button("source", locales.AboutSourceCode(), false).OnClick(func() {
						s.openExternal(repo)
					})
					s.button("contribute", locales.AboutContribute(), false).OnClick(func() {
						s.openExternal(repo + "/blob/main/CONTRIBUTING.md")
					})
					s.button("report", locales.AboutReport(), false).OnClick(func() {
						go func() { s.opened(s.svc.System.OpenExternal(s.svc.System.ReportURL(context.Background()))) }()
					})
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					if opensFolders() && s.button("logs", locales.AboutOpenLogs(), false).Clicked() {
						if err := s.svc.System.OpenLogsFolder(); err != nil {
							s.notes = append(s.notes, noticeOf(err))
						}
					}
					// A phone's logs folder can't be opened: the log goes to
					// the system's save picker, to attach to a report (#1418).
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					if !opensFolders() && s.button("save-log", locales.AboutSaveLog(), false).Clicked() {
						s.saveLogCopy(app.LogName)
					}
				})
			})
		})
		// A phone has no On the desktop section, where computers reset
		// the settings (#893).
		if onPhone {
			s.resetRow()
		}
	})
	if onPhone {
		s.resetDialog()
	}
}

func init() { addSettings("about", 30, (*shell).licenseSettings) }

// licenseSettings show the licenses of what MixMusic is made of, and
// Steinberg's ASIO Compatible logo with the ASIO SDK's, in a build that
// has it (asio.go).
func (s *shell) licenseSettings() {
	k := &s.lk
	s.group(locales.AboutLicenses(), func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, n := range append(s.svc.System.Notices(), fontNotices()...) {
			open := s.licenseOpen == i
			// A license's text shows with its row.
			s.found(noticeName(n), "", func() {
				s.row(noticeName(n), "", func() {
					label := locales.AboutShow()
					if open {
						label = locales.AboutHide()
					}
					// TODO(mygo 1.0): this handler changes s.licenseOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					s.button("license-"+count(i), label, false).OnClick(func() {
						if open {
							s.licenseOpen = -1
						} else {
							s.licenseOpen = i
						}
					})
				})
				if n.Name == app.ASIONotice {
					s.asioAbout()
				}
				if open {
					// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(n.Text).Style(style.FontSize(k.captionSize()), style.Font(monospace()), style.TextColor(k.muted), style.Padding(8, 0)).Selectable()
				}
			})
		}
	})
}

// noticeNames say the names of the notices of internal/app, which are
// English there, in the catalogs.
var noticeNames = map[string]func() string{
	"libopus, which decodes Opus audio":                                                          locales.AboutNoticeOpus,
	"SharpJaad, which decodes AAC audio":                                                         locales.AboutNoticeAac,
	"go-mp3, which decodes MP3 audio":                                                            locales.AboutNoticeMp3,
	"jfreymuth/vorbis, which decodes Vorbis audio":                                               locales.AboutNoticeVorbis,
	"Chromium's Web Audio, which shapes the sound":                                               locales.AboutNoticeWebAudio,
	"Steinberg's ASIO® SDK, for playing through ASIO drivers on Windows":                         locales.AboutNoticeAsio,
	"Material Color Utilities, which make the Material themes' colours":                          locales.AboutNoticeMaterialColor,
	"SponsorBlock's data, the parts of videos MixMusic skips":                                    locales.AboutNoticeSponsorBlock,
	"Unihan, whose readings of Chinese characters write Chinese lyrics in pinyin":                locales.AboutNoticeUnihan,
	"pinyin-data and phrase-pinyin-data, the readings of Chinese characters and words in pinyin": locales.AboutNoticePinyin,
	"kagome, which reads the kanji of Japanese lyrics for their romaji":                          locales.AboutNoticeKagome,
	"The IPA dictionary (mecab-ipadic), which romaji downloads the first time it's turned on":    locales.AboutNoticeIpadic,
	"go-smb2, which reads network folders over SMB":                                              locales.AboutNoticeSmb,
	app.DiscordSDKNotice: locales.AboutNoticeDiscord,
}

// noticeName is a notice's name in the language shown, or as it's given.
func noticeName(n app.Notice) string {
	if say, ok := noticeNames[n.Name]; ok {
		return say()
	}
	return n.Name
}
