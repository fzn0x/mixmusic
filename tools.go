package main

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/locales"
)

// toolsOf reads the status of yt-dlp and the JavaScript runtime; tests
// replace it to avoid probing the host or network.
var toolsOf = func(s *shell, ctx context.Context) tools.Status { return s.svc.System.Tools(ctx) }

// installYTDLP installs the latest yt-dlp; tests replace it.
var installYTDLP = func(s *shell, ctx context.Context, progress func(done, total int64)) (tools.Status, error) {
	return s.a.InstallYTDLP(ctx, progress)
}

// toolStatus is what MixMusic knows of yt-dlp and the JavaScript runtime,
// kept until an install changes it.
func (s *shell) toolStatus() *loaded[tools.Status] {
	return fetch(s, "tools", func(ctx context.Context) (tools.Status, error) { return toolsOf(s, ctx), nil })
}

// outdated tells whether yt-dlp is the user's own, and older than the
// latest release.
func outdated(t tools.Tool) bool { return t.Found && !t.Managed && t.Latest != "" }

// installButton installs the latest yt-dlp, and shows how far it came.
func (s *shell) installButton(key, label string) {
	k := &s.lk
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s.installing {
		ui.Row().Style(style.Gap(12)).Children(func() {
			v := -1.0
			if s.installTotal > 0 {
				v = float64(s.installDone) / float64(s.installTotal)
			}
			ui.ProgressBar(v).Style(style.Width(200))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.sentence(locales.ToolsInstalling())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		})
		return
	}
	// TODO(mygo 1.0): this handler changes s.installing, s.installDone, s.installTotal, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	s.button(key, label, true).OnClick(func() {
		s.installing, s.installDone, s.installTotal = true, 0, 0
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			st, err := installYTDLP(s, ctx, func(done, total int64) {
				s.update(func() { s.installDone, s.installTotal = done, total })
			})
			s.update(func() {
				s.installing = false
				s.forget("tools")
				if err != nil {
					s.notes = append(s.notes, noticeOf(errors.New(locales.ToolsInstallFailed(errorText(err)))))
					return
				}
				changed := false
				if s.set.YTDLPPath != "" {
					// The yt-dlp the user chose would go on running instead.
					s.set.YTDLPPath = ""
					changed = true
				}
				if s.set.Home.SkippedYTDLPMissing {
					s.set.Home.SkippedYTDLPMissing = false
					changed = true
				}
				if changed {
					s.save()
				}
				s.notes = append(s.notes, notice(locales.ToolsReady(st.YTDLP.Version)))
			})
		}()
	})
}

// toolProblems tells, on the home page, that some tracks need yt-dlp, or
// that the user's own is too old. Phones run no yt-dlp (#887).
func (s *shell) toolProblems() {
	if onPhone {
		return
	}
	st := s.toolStatus()
	if !st.done {
		return
	}
	y := st.value.YTDLP
	if y.Found && s.set.Home.SkippedYTDLPMissing {
		s.set.Home.SkippedYTDLPMissing = false
		s.save()
	}
	panel := func(title, message string, actions func()) {
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		s.alert(title, message, actions).Margin(0, 0, 32)
	}
	switch {
	case !y.Found && !s.set.Home.SkippedYTDLPMissing:
		panel(locales.ToolsNeedTitle(), locales.ToolsNeedMessage(),
			func() {
				s.installButton("install-ytdlp", locales.ToolSettingsInstall())
				// TODO(mygo 1.0): this handler changes s.set.Home.SkippedYTDLPMissing, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				s.button("not-now-missing", locales.ToolsNotNow(), false).OnClick(func() {
					s.set.Home.SkippedYTDLPMissing = true
					s.save()
				})
			})
	case outdated(y) && s.set.SkippedYTDLP != y.Latest:
		how := locales.ToolsHowInstalled()
		if y.UpdateCommand != "" {
			how = locales.ToolsHowWithCommand(y.UpdateCommand)
		}
		panel(locales.ToolsOutdatedTitle(), locales.ToolsOutdatedMessage(y.Version, y.Latest, how),
			func() {
				s.installButton("use-ours", locales.ToolSettingsUseOurs())
				// TODO(mygo 1.0): this handler changes s.set.SkippedYTDLP, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				s.button("not-now", locales.ToolsNotNow(), false).OnClick(func() {
					s.set.SkippedYTDLP = y.Latest
					s.save()
				})
			})
	}
}

func init() { addSettings("playback", 90, (*shell).toolSettings) }

// toolSettings show the tools MixMusic runs, and install yt-dlp. Phones
// have none of them: YouTube's player API alone finds the streams there
// (#887).
func (s *shell) toolSettings() {
	if onPhone {
		return
	}
	k := &s.lk
	s.group(locales.ToolSettingsGroup(), func() {
		st := s.toolStatus()
		if !st.done {
			// The search of the settings finds the tools once known.
			if !s.find.on() {
				s.loading()
			}
			return
		}
		y, js := st.value.YTDLP, st.value.JSRuntime
		desc := locales.ToolSettingsNotFound()
		if y.Found {
			desc = locales.ToolSettingsFound(y.Version, y.Path, yesNo(y.Managed), yesNo(y.Bundled), yesNo(outdated(y)), y.Latest)
		}
		s.row("yt-dlp", desc, func() {
			switch {
			case !y.Found:
				s.installButton("install-ytdlp-settings", locales.ToolSettingsInstall())
			case y.Managed:
				s.installButton("update-ytdlp", locales.ToolSettingsUpdate())
			case outdated(y):
				s.installButton("use-ours-settings", locales.ToolSettingsUseOurs())
			}
		})
		flatpak := s.svc.System.Info().Flatpak
		s.row(locales.ToolSettingsJSRuntime(), jsRuntimeHelp(js, flatpak), func() {
			ids := []string{"", "deno", "node", "bun", "quickjs"}
			labels := []string{locales.ToolSettingsFindOne(), "Deno", "Node.js", "Bun", "QuickJS"}
			chosen := s.set.JSRuntime
			if i := slices.Index(ids, s.set.JSRuntime); i >= 0 {
				chosen = labels[i]
			}
			// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.selectOf(&chosen, labels).Style(style.Width(160)).Label(locales.ToolSettingsJSRuntime()).Changed() {
				if i := slices.Index(labels, chosen); i >= 0 {
					s.set.JSRuntime = ids[i]
					s.save()
					// The tools stay shown until the answer comes.
					s.refetch("tools")
				}
			}
		}, "Deno Node.js Bun QuickJS")
		s.row(locales.ToolSettingsOwn(), ownYTDLPHelp(flatpak), func() {
			in, _ := s.settingInput("ytdlp-path", s.set.YTDLPPath, func(path string) {
				s.set.YTDLPPath = path
				s.save()
				s.refetch("tools")
			})
			in.Placeholder(locales.ToolSettingsOwnPath()).Width(260).Label(locales.ToolSettingsOwn())
		}, "path to yt-dlp")
		// ffmpeg makes the videos of lyrics (#1378).
		f := st.value.FFmpeg
		ffDesc := locales.ToolSettingsFFmpegNone()
		if f.Found {
			ffDesc = locales.ToolSettingsFFmpegFound(f.Version, f.Path)
		}
		s.row("ffmpeg", ffDesc, func() {
			g := &s.ffmpegGet
			_, _, canGet := ffmpegDownload(s)
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case g.busy:
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.ShareVideoDownloading(g.percent)).Style(style.FontSize(k.smallSize())).Role(ui.RoleStatus)
			case !f.Found && canGet && s.set.FFmpegPath == "":
				s.button("ffmpeg-download", locales.ShareVideoDownloadFFmpeg(), false).OnClick(func() {
					s.getFFmpeg(nil)
				})
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if g.failed != "" && !f.Found {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(g.failed).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
			}
		}, "video", "lyrics", "share")
		s.row(locales.ToolSettingsOwnFFmpeg(), "", func() {
			in, _ := s.settingInput("ffmpeg-path", s.set.FFmpegPath, func(path string) {
				s.set.FFmpegPath = path
				s.save()
				s.refetch("tools")
			})
			in.Placeholder(locales.ToolSettingsOwnFFmpegPath()).Width(260).Label(locales.ToolSettingsOwnFFmpeg())
		}, "path to ffmpeg")
		_ = k
	})
}

// jsRuntimeHelp describes yt-dlp's JavaScript runtime, js, or tells how to
// get one. A Flatpak's sandbox has Node.js of its own, and sees no other:
// one chosen in settings brought over from another copy isn't there.
func jsRuntimeHelp(js tools.Tool, flatpak bool) string {
	switch {
	case js.Found:
		return locales.ToolSettingsJSRuntimeFound(js.Name, js.Version)
	case flatpak:
		return locales.ToolSettingsJSRuntimeFlatpak(locales.ToolSettingsFindOne())
	}
	return locales.ToolSettingsJSRuntimeNone()
}

// yesNo is the word of a flag, for the messages that take one.
func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// ownYTDLPHelp describes the setting of a yt-dlp of the user's own, which
// a Flatpak finds only in its own folders.
func ownYTDLPHelp(flatpak bool) string {
	if flatpak {
		return locales.ToolSettingsOwnFlatpak()
	}
	return locales.ToolSettingsOwnHelp()
}

func init() { addSettings("playback", 70, (*shell).cacheSettings) }

// cacheRows are the rows of Settings › Playback › Offline cache that
// register from their features' files, after the covers kept.
const cacheRows = "playback › Offline cache"

// cacheSettings show what the offline cache holds, and bound it.
func (s *shell) cacheSettings() {
	k := &s.lk
	s.group(locales.CacheSettingsGroup(), func() {
		// The cache's folder is read for what it holds in every frame the
		// row shows: the search of the settings finds the row by what it
		// always says, without reading it.
		kept := locales.CacheSettingsKept()
		if s.findable(locales.CacheSettingsTracks(), kept) {
			use := s.svc.System.CacheUsage()
			line := locales.CacheSettingsTracksLine(use.Tracks, byteSize(use.Bytes))
			if s.set.CacheWithDownloads {
				line = locales.CacheSettingsTracksMergedLine(use.Tracks, byteSize(use.Bytes))
			}
			s.row(locales.CacheSettingsTracks(), line, func() {
				// The list of them, in Library › Downloads (#550).
				s.button("show-cache", locales.DownloadSettingsShow(), false).Label(locales.CacheSettingsShowLabel()).Disabled(use.Tracks == 0).OnClick(func() {
					s.showCached()
				})
				// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				s.button("clear-cache", locales.CacheSettingsClear(), false).Label(locales.CacheSettingsClearTracks()).Disabled(use.Tracks == 0).OnClick(func() {
					if err := s.svc.System.ClearCache(); err != nil {
						s.notes = append(s.notes, noticeOf(err))
					} else {
						s.notes = append(s.notes, notice(locales.CacheSettingsCleared()))
					}
				})
			})
		}
		covers := s.svc.System.ArtworkUsage()
		s.row(locales.CacheSettingsCovers(), locales.CacheSettingsCoversLine(covers.Images, byteSize(covers.Bytes)), func() {
			// TODO(mygo 1.0): this handler changes s.clearingCovers, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			s.button("clear-covers", locales.CacheSettingsClear(), false).Label(locales.CacheSettingsClearCovers()).Disabled(covers.Images == 0 || s.clearingCovers).OnClick(func() {
				// Thousands of files may go: beside the main thread.
				s.clearingCovers = true
				go func() {
					err := s.svc.System.ClearArtwork()
					s.update(func() {
						s.clearingCovers = false
						if err != nil {
							s.notes = append(s.notes, noticeOf(err))
						} else {
							s.notes = append(s.notes, notice(locales.CacheSettingsCoversCleared()))
						}
					})
				}()
			})
		})
		s.settingsOf(cacheRows)
	})
	_ = k
}

// cacheSizeLabel names a size of the cache.
func cacheSizeLabel(mb int) string {
	switch {
	case mb < 0:
		return locales.CacheSettingsSizeUnlimited()
	case mb == 0:
		return locales.CacheSettingsSizeOff()
	case mb%1024 == 0:
		return locales.CacheSizeGB(mb / 1024)
	}
	return locales.CacheSizeMB(mb)
}
