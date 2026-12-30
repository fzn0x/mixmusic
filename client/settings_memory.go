package main

// Settings › About › Memory use (#384): Record memory use, which is off at
// each start, and while it's on, Save a heap profile. internal/app's
// memory.go keeps them in the logs folder.

import (
	"github.com/fzn0x/mixmusic/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() { addSettings("about", 15, (*shell).memorySettings) }

// memorySettings record how MixMusic uses its memory, for a report of a
// problem: Settings › About › Memory use.
func (s *shell) memorySettings() {
	sys := s.svc.System
	s.group(locales.MemoryUse(), func() {
		on := ui.NewSignal(sys.RecordingMemory())
		s.row(locales.MemoryRecordTitle(), deviceWords(locales.MemoryRecordAbout, locales.MemoryRecordAboutDevice), func() {
			s.switchOf(on, locales.MemoryRecordTitle()).Key("record-memory").OnChange(func() {
				if err := sys.RecordMemory(on.Peek()); err != nil {
					s.tell(noticeOf(err))
				}
				// The rows under it follow what is recorded.
				s.touch()
			})
		}, "memory ram heap profile leak usage report problem")
		if !sys.RecordingMemory() {
			// Recording stops at the next start, or by the switch, but a
			// report still asks a phone for the memory.log it left, which
			// its folder keeps out of reach (#1418).
			if !opensFolders() {
				s.row(locales.MemorySaveLogTitle(), locales.MemorySaveLogAbout(), func() {
					s.button("memory-save-left-log", locales.MemorySaveLog(), false).OnClick(func() {
						s.saveLogCopy("memory.log")
					})
				}, "memory log save report")
			}
			return
		}
		s.row(locales.MemoryHeapTitle(), deviceWords(locales.MemoryHeapAbout, locales.MemoryHeapAboutDevice), func() {
			// The second goes under the first where a phone has no room beside
			// it, and beside the row's text in a pane as narrow as a small
			// tablet's, which would leave the text none.
			size := ui.Current().Size()
			under := func() bool { return s.paneWidth() < 760 && size.Get().Width >= phoneWidth }
			ui.Row().Style(style.Gap(8), style.Wrap(true), style.When(under, style.Direction(style.Vertical), style.Align(style.End))).Children(func() {
				s.button("heap-profile", locales.MemorySaveHeap(), false).OnClick(func() {
					s.saveHeapProfile()
				})
				if opensFolders() {
					s.button("memory-logs", locales.MemoryOpenLogs(), false).OnClick(func() {
						if err := sys.OpenLogsFolder(); err != nil {
							s.tell(noticeOf(err))
						}
					})
				}
				// A phone's logs folder can't be opened: the log goes to the
				// system's save picker instead (#1287).
				if !opensFolders() {
					s.button("memory-save-log", locales.MemorySaveLog(), false).OnClick(func() {
						s.saveLogCopy("memory.log")
					})
				}
			})
		}, "memory heap profile pprof")
	})
}

// saveHeapProfile saves a profile of the Go heap in the logs folder,
// beside the main thread, and tells its name in a toast. On a phone it then
// hands the profile to the system's save picker, as the folder is out of
// reach (#1287).
func (s *shell) saveHeapProfile() {
	go func() {
		name, err := s.svc.System.SaveHeapProfile()
		if err == nil && !opensFolders() {
			_, err = s.svc.System.SaveLogCopy(name)
			name = ""
		}
		s.update(func() {
			if err != nil {
				s.tell(noticeOf(err))
				return
			}
			if name != "" {
				s.tell(notice(locales.MemorySaved(name)))
			}
		})
	}()
}

// saveLogCopy hands a file of the logs folder to the system's save picker,
// beside the main thread. A toast tells only a failure: the picker is the
// answer to a save.
func (s *shell) saveLogCopy(name string) {
	go func() {
		_, err := s.svc.System.SaveLogCopy(name)
		s.update(func() {
			if err != nil {
				s.tell(noticeOf(err))
			}
		})
	}()
}
