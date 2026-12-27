package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/locales"
)

// cacheView holds transient UI state for Settings › Playback › Offline cache.
type cacheView struct {
	moving              bool
	moveDone, moveTotal int64
	customSize          bool
	// progress is how far the move is, 0 to 1, or -1 before it knows how
	// long it is: the bar follows it, without the page made again.
	progress *ui.Signal[float64]
}

// startCacheMove starts a move of the cache, which shows as it goes.
func (s *shell) startCacheMove() {
	s.cache.moving, s.cache.moveDone, s.cache.moveTotal = true, 0, 0
	s.cache.progress = ui.NewSignal(-1.0)
	s.touch()
}

// moved tells how far the move of the cache is.
func (v *cacheView) moved(done, total int64) {
	v.moveDone, v.moveTotal = done, total
	if v.progress != nil && total > 0 {
		v.progress.Set(float64(done) / float64(total))
	}
}

// cacheSizePresets are the preset audio cache limits, in MB: 0 turns it off
// (kept first for keyboard selection) and UnlimitedCache keeps every track.
var cacheSizePresets = []int{0, 512, 1024, 4096, 16384, settings.UnlimitedCache}

func init() {
	addSettings(cacheRows, 20, (*shell).cacheSizeRows)
	addSettings(cacheRows, 30, (*shell).cacheLocationRows)
}

// cacheSizeRows renders the cache limit selector and, when Custom is active,
// a numeric size input allowing any limit between 1 MB and 1 TB.
func (s *shell) cacheSizeRows() {
	isPreset := slices.Contains(cacheSizePresets, s.set.CacheSizeMB)
	customMode := s.cache.customSize || !isPreset

	labels := make([]string, len(cacheSizePresets)+1)
	for i, mb := range cacheSizePresets {
		labels[i] = cacheSizeLabel(mb)
	}
	customLabel := locales.CacheSettingsSizeCustom()
	labels[len(cacheSizePresets)] = customLabel

	current := cacheSizeLabel(s.set.CacheSizeMB)
	if customMode {
		current = customLabel
	}
	chosen := ui.NewSignal(current)
	what := locales.CacheSettingsOff()
	switch {
	case s.set.CacheSizeMB < 0:
		what = locales.CacheSettingsUnlimited()
	case s.set.CacheSizeMB > 0:
		what = locales.CacheSettingsLimit(cacheSizeLabel(s.set.CacheSizeMB))
	}

	s.row(locales.CacheSettingsSize(), what, func() {
		s.selectOf(chosen, labels).Style(s.lk.wideField(160)).Key("cache-size").Label(locales.CacheSettingsSizeLabel()).OnChange(func() {
			if chosen.Peek() == customLabel {
				s.cache.customSize = true
				delete(s.drafts, "cache-custom-size")
				// The custom size's row shows.
				s.touch()
			} else if i := slices.Index(labels[:len(cacheSizePresets)], chosen.Peek()); i >= 0 {
				s.cache.customSize = false
				s.set.CacheSizeMB = cacheSizePresets[i]
				delete(s.drafts, "cache-custom-size")
				s.save()
				s.touch()
			}
		})
	}, "storage disk custom unlimited")

	if !customMode {
		return
	}
	saved := cacheSizeInputText(s.set.CacheSizeMB)
	s.row(locales.CacheSettingsCustomTitle(), locales.CacheSettingsCustomHint(), func() {
		in, _ := s.settingInput("cache-custom-size", saved, func(raw string) {
			mb, ok := parseCacheSizeMB(raw)
			if !ok {
				s.tell(noticeOf(errors.New(locales.CacheSettingsCustomRange())))
				delete(s.drafts, "cache-custom-size")
				return
			}
			s.cache.customSize = !slices.Contains(cacheSizePresets, mb)
			s.set.CacheSizeMB = mb
			delete(s.drafts, "cache-custom-size")
			s.save()
		})
		in.Placeholder(locales.CacheSettingsCustomPlaceholder()).Style(s.lk.wideField(180)).Label(locales.CacheSettingsCustomTitle())
	}, "storage disk custom size mb gb tb")
}

func cacheSizeInputText(mb int) string {
	if mb <= 0 {
		return ""
	}
	if mb%1024 == 0 {
		return fmt.Sprintf("%d GB", mb/1024)
	}
	return fmt.Sprintf("%d MB", mb)
}

// parseCacheSizeMB parses a user-entered cache size such as "2500",
// "2500 MB", "2.5 GB", or "1 TB" into whole megabytes within [1, MaxCacheSizeMB].
func parseCacheSizeMB(raw string) (int, bool) {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		return 0, false
	}
	var mult float64 = 1
	for _, u := range []struct {
		suffix string
		factor float64
	}{
		{"tib", 1024 * 1024},
		{"tb", 1024 * 1024},
		{"t", 1024 * 1024},
		{"gib", 1024},
		{"gb", 1024},
		{"g", 1024},
		{"mib", 1},
		{"mb", 1},
		{"m", 1},
	} {
		if num, ok := strings.CutSuffix(s, u.suffix); ok {
			s = strings.TrimSpace(num)
			mult = u.factor
			break
		}
	}
	s = strings.ReplaceAll(s, ",", ".")
	val, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) || val <= 0 {
		return 0, false
	}
	mb := math.Round(val * mult)
	if mb < 1 || mb > float64(settings.MaxCacheSizeMB) {
		return 0, false
	}
	return int(mb), true
}

// cacheLocationRows renders the cache folder row and the Merge with
// downloads toggle in Settings › Playback › Offline cache.
func (s *shell) cacheLocationRows() {
	k := &s.lk
	folder, def := s.svc.System.CacheFolder(), s.svc.System.DefaultCacheFolder()
	problem := s.svc.System.CacheProblem()
	// The cache folder of a phone, a tablet or a TV is MixMusic's own,
	// where no file manager goes: its path says nothing, so only a problem
	// or a move shows (#1401).
	if !opensFolders() && problem == "" && !s.cache.moving {
		s.cacheMerge()
		return
	}
	s.rowWith(locales.CacheSettingsFolder(), func() {
		if opensFolders() {
			ui.Text(folder)
		}
		switch {
		case problem == "":
		case opensFolders():
			ui.Text(locales.CacheSettingsProblem(problem))
		default:
			// Without the path before it, the problem is a sentence.
			ui.Text(problem)
		}
	}, func() {
		if s.cache.moving {
			// The bar follows the move's progress without making the page
			// again as it comes.
			ui.ProgressBar(s.cache.progress).Style(style.Width(160)).Label(locales.CacheSettingsMoving())
			ui.Text(k.sentence(locales.CacheSettingsMovingNow())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			return
		}
		// As the downloads' folder, on a phone (#893).
		if !opensFolders() {
			return
		}
		s.button("cache-folder-open", locales.CacheSettingsOpen(), false).Label(locales.CacheSettingsOpenLabel()).OnClick(func() {
			s.openCacheFolder()
		})
		if !s.set.CacheWithDownloads {
			s.button("cache-folder-change", locales.CacheSettingsChange(), false).Label(locales.CacheSettingsChangeLabel()).Disabled(s.movingDownloads).OnClick(func() {
				s.chooseCacheFolder()
			})
			if !samePath(folder, def) && !s.movingDownloads {
				s.link("cache-folder-default", locales.CacheSettingsUseDefault(), func() { s.askMoveCache(def) })
			}
		}
	}, folder, problem)
	s.cacheMerge()
}

// cacheMerge renders the Merge with downloads toggle.
func (s *shell) cacheMerge() {
	merged := ui.NewSignal(s.set.CacheWithDownloads)
	s.row(locales.CacheMergeDownloads(), locales.CacheMergeDownloadsDesc(), func() {
		s.switchOf(merged, locales.CacheMergeDownloads()).Key("cache-merge-downloads").Disabled(s.cache.moving || s.movingDownloads).OnChange(func() {
			s.askSetCacheMerged(merged.Peek())
		})
	}, "downloads merge folder")
}

func (s *shell) openCacheFolder() {
	go func() {
		if err := s.svc.System.OpenCacheFolder(); err != nil {
			s.update(func() { s.tell(noticeOf(err)) })
		}
	}()
}

func (s *shell) chooseCacheFolder() {
	go func() {
		dir, err := s.svc.System.ChooseCacheFolder(s.win)
		s.update(func() {
			switch {
			case err != nil:
				s.tell(noticeOf(err))
			case dir != "":
				s.askMoveCache(dir)
			}
		})
	}()
}

func (s *shell) askMoveCache(dir string) {
	use := s.svc.System.CacheUsage()
	if use.Tracks == 0 {
		s.moveCache(dir)
		return
	}
	s.ask(locales.CacheMoveTitle(), locales.CacheMoveQuestion(use.Tracks, byteSize(use.Bytes), dir),
		locales.CacheMove(), func() { s.moveCache(dir) })
}

func (s *shell) moveCache(dir string) {
	s.startCacheMove()
	go func() {
		res, err := s.svc.System.MoveCache(context.Background(), dir, func(done, total int64) {
			s.update(func() { s.cache.moved(done, total) })
		})
		s.update(func() {
			s.cache.moving = false
			s.touch()
			if err != nil {
				s.tell(noticeOf(errors.New(locales.CacheMoveFailed(cacheMoveError(err)))))
				return
			}
			s.set.CacheFolder = res.Folder
			s.set.CacheWithDownloads = res.Merged
			s.save()
			msg := locales.CacheMovedTo(s.svc.System.CacheFolder())
			if res.Merged {
				msg = locales.CacheMergedTo(s.svc.System.CacheFolder())
			}
			s.tell(notice(msg))
		})
	}()
}

func (s *shell) askSetCacheMerged(merged bool) {
	use := s.svc.System.CacheUsage()
	if use.Tracks == 0 {
		s.setCacheMerged(merged)
		return
	}
	question := ""
	if merged {
		target := filepath.Join(s.svc.Downloads.Folder(), "audio")
		question = locales.CacheMergeQuestion(use.Tracks, byteSize(use.Bytes), target)
	} else {
		target := s.svc.System.UnmergeCacheTarget()
		question = locales.CacheUnmergeQuestion(use.Tracks, byteSize(use.Bytes), target)
	}
	s.ask(locales.CacheMoveTitle(), question, locales.CacheMove(), func() { s.setCacheMerged(merged) })
}

func (s *shell) setCacheMerged(merged bool) {
	s.startCacheMove()
	go func() {
		res, err := s.svc.System.SetCacheMerged(context.Background(), merged, func(done, total int64) {
			s.update(func() { s.cache.moved(done, total) })
		})
		s.update(func() {
			s.cache.moving = false
			s.touch()
			if err != nil {
				s.tell(noticeOf(errors.New(locales.CacheMoveFailed(cacheMoveError(err)))))
				return
			}
			s.set.CacheFolder = res.Folder
			s.set.CacheWithDownloads = res.Merged
			s.save()
			if res.Merged {
				s.tell(notice(locales.CacheMergedTo(s.svc.System.CacheFolder())))
			} else {
				s.tell(notice(locales.CacheUnmergedTo(s.svc.System.CacheFolder())))
			}
		})
	}()
}

func cacheMoveError(err error) string {
	var write *stream.CacheWriteError
	switch {
	case errors.Is(err, app.ErrCardWent):
		// Before the write error an eject leaves as it lands.
		return locales.CacheMoveCardWent()
	case errors.Is(err, stream.ErrCacheMoving):
		return locales.CacheMoveMovingAlready()
	case errors.Is(err, stream.ErrCacheSameFolder):
		return locales.CacheMoveSameFolder()
	case errors.Is(err, stream.ErrCacheIntoTheirs):
		return locales.CacheMoveIntoTheirs()
	case errors.Is(err, stream.ErrCacheConflict):
		return locales.CacheMoveConflict()
	case errors.As(err, &write):
		return locales.CacheMoveCantWrite(write.Folder, errorText(write.Err))
	}
	return errorText(err)
}
