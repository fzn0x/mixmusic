package main

import (
	"context"
	"errors"
	"slices"
	"time"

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
func (s *shell) installButton(c *ui.Context, key, label string) {
	k := &s.lk
	if s.installing {
		ui.Row(c).Gap(12).Children(func() {
			v := -1.0
			if s.installTotal > 0 {
				v = float64(s.installDone) / float64(s.installTotal)
			}
			ui.Progress(c, v).Width(200)
			ui.Text(c, k.sentence(locales.ToolsInstalling())).FontSize(k.smallSize()).TextColor(k.muted)
		})
		return
	}
	if s.button(c, key, label, true).Clicked() {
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
	}
}

// toolProblems tells, on the home page, that some tracks need yt-dlp, or
// that the user's own is too old. Phones run no yt-dlp (#887).
func (s *shell) toolProblems(c *ui.Context) {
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
	panel := func(title, message string, actions func()) { s.alert(c, title, message, actions).Margin(0, 0, 32) }
	switch {
	case !y.Found && !s.set.Home.SkippedYTDLPMissing:
		panel(locales.ToolsNeedTitle(), locales.ToolsNeedMessage(),
			func() {
				s.installButton(c, "install-ytdlp", locales.ToolSettingsInstall())
				if s.button(c, "not-now-missing", locales.ToolsNotNow(), false).Clicked() {
					s.set.Home.SkippedYTDLPMissing = true
					s.save()
				}
			})
	case outdated(y) && s.set.SkippedYTDLP != y.Latest:
		how := locales.ToolsHowInstalled()
		if y.UpdateCommand != "" {
			how = locales.ToolsHowWithCommand(y.UpdateCommand)
		}
		panel(locales.ToolsOutdatedTitle(), locales.ToolsOutdatedMessage(y.Version, y.Latest, how),
			func() {
				s.installButton(c, "use-ours", locales.ToolSettingsUseOurs())
				if s.button(c, "not-now", locales.ToolsNotNow(), false).Clicked() {
					s.set.SkippedYTDLP = y.Latest
					s.save()
				}
			})
	}
}

func init() { addSettings("playback", 90, (*shell).toolSettings) }

// toolSettings show the tools MixMusic runs, and install yt-dlp. Phones
// have none of them: YouTube's player API alone finds the streams there
// (#887).
func (s *shell) toolSettings(c *ui.Context) {
	if onPhone {
		return
	}
	k := &s.lk
	s.group(c, locales.ToolSettingsGroup(), func() {
		st := s.toolStatus()
		if !st.done {
			// The search of the settings finds the tools once known.
			if !s.find.on() {
				s.loading(c)
			}
			return
		}
		y, js := st.value.YTDLP, st.value.JSRuntime
		desc := locales.ToolSettingsNotFound()
		if y.Found {
			desc = locales.ToolSettingsFound(y.Version, y.Path, yesNo(y.Managed), yesNo(y.Bundled), yesNo(outdated(y)), y.Latest)
		}
		s.row(c, "yt-dlp", desc, func() {
			switch {
			case !y.Found:
				s.installButton(c, "install-ytdlp-settings", locales.ToolSettingsInstall())
			case y.Managed:
				s.installButton(c, "update-ytdlp", locales.ToolSettingsUpdate())
			case outdated(y):
				s.installButton(c, "use-ours-settings", locales.ToolSettingsUseOurs())
			}
		})
		flatpak := s.svc.System.Info().Flatpak
		s.row(c, locales.ToolSettingsJSRuntime(), jsRuntimeHelp(js, flatpak), func() {
			ids := []string{"", "deno", "node", "bun", "quickjs"}
			labels := []string{locales.ToolSettingsFindOne(), "Deno", "Node.js", "Bun", "QuickJS"}
			chosen := s.set.JSRuntime
			if i := slices.Index(ids, s.set.JSRuntime); i >= 0 {
				chosen = labels[i]
			}
			if s.selectOf(c.Key("js-runtime"), &chosen, labels).Width(160).Label(locales.ToolSettingsJSRuntime()).Changed() {
				if i := slices.Index(labels, chosen); i >= 0 {
					s.set.JSRuntime = ids[i]
					s.save()
					// The tools stay shown until the answer comes.
					s.refetch("tools")
				}
			}
		}, "Deno Node.js Bun QuickJS")
		s.row(c, locales.ToolSettingsOwn(), ownYTDLPHelp(flatpak), func() {
			in, _ := s.settingInput(c, "ytdlp-path", s.set.YTDLPPath, func(path string) {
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
		s.row(c, "ffmpeg", ffDesc, func() {
			g := &s.ffmpegGet
			_, _, canGet := ffmpegDownload(s)
			switch {
			case g.busy:
				ui.Text(c, locales.ShareVideoDownloading(g.percent)).FontSize(k.smallSize()).Role(ui.RoleStatus)
			case !f.Found && canGet && s.set.FFmpegPath == "":
				if s.button(c, "ffmpeg-download", locales.ShareVideoDownloadFFmpeg(), false).Clicked() {
					s.getFFmpeg(nil)
				}
			}
			if g.failed != "" && !f.Found {
				ui.Text(c, g.failed).FontSize(k.smallSize()).TextColor(k.danger)
			}
		}, "video", "lyrics", "share")
		s.row(c, locales.ToolSettingsOwnFFmpeg(), "", func() {
			in, _ := s.settingInput(c, "ffmpeg-path", s.set.FFmpegPath, func(path string) {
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
func (s *shell) cacheSettings(c *ui.Context) {
	k := &s.lk
	s.group(c, locales.CacheSettingsGroup(), func() {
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
			s.row(c, locales.CacheSettingsTracks(), line, func() {
				// The list of them, in Library › Downloads (#550).
				if s.button(c, "show-cache", locales.DownloadSettingsShow(), false).Label(locales.CacheSettingsShowLabel()).Disabled(use.Tracks == 0).Clicked() {
					s.showCached()
				}
				if s.button(c, "clear-cache", locales.CacheSettingsClear(), false).Label(locales.CacheSettingsClearTracks()).Disabled(use.Tracks == 0).Clicked() {
					if err := s.svc.System.ClearCache(); err != nil {
						s.notes = append(s.notes, noticeOf(err))
					} else {
						s.notes = append(s.notes, notice(locales.CacheSettingsCleared()))
					}
				}
			})
		}
		covers := s.svc.System.ArtworkUsage()
		s.row(c, locales.CacheSettingsCovers(), locales.CacheSettingsCoversLine(covers.Images, byteSize(covers.Bytes)), func() {
			if s.button(c, "clear-covers", locales.CacheSettingsClear(), false).Label(locales.CacheSettingsClearCovers()).Disabled(covers.Images == 0 || s.clearingCovers).Clicked() {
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
			}
		})
		s.settingsOf(c, cacheRows)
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
